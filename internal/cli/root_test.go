package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/saurlax/hidevlab-cli/internal/config"
)

type fakeStore map[string]string

func (s fakeStore) Get(k string) (string, error) {
	if s == nil {
		return "", errors.New("unexpected keyring read")
	}
	return s[k], nil
}

func (s fakeStore) Set(k, v string) error { s[k] = v; return nil }

func run(t *testing.T, s config.Store, input string, args ...string) (string, error) {
	t.Helper()
	c := newRoot("test", s)
	c.SetIn(strings.NewReader(input))
	var out bytes.Buffer
	c.SetOut(&out)
	c.SetErr(&out)
	c.SetArgs(args)
	err := c.ExecuteContext(t.Context())
	return out.String(), err
}

func TestCommandsOffline(t *testing.T) {
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	defer s.Close()
	for _, tc := range []struct{ cmd, method, path, body string }{
		{"account whoami", "GET", "hwaccount/getUserInfo", "null"},
		{"account permission", "GET", "webIde/hasPermission", "null"},
		{"account quota --scene beta", "GET", "webIde/get-npu-card-hours?experienceScene=beta", "null"},
		{"account usage", "GET", "webIde/getUserUsedTime", "null"},
		{"account linked", "GET", "account/linkedAccounts", "null"},
		{"catalog devices", "GET", "webIde/listDeviceType", "null"},
		{"catalog defaults", "GET", "webIde/loadDefaultData", "null"},
		{"catalog images --model-type 910C", "GET", "webIde/listImage?modelType=910C", "null"},
		{"catalog flavors --image-id a/b --model-type 910C", "GET", "webIde/listFlavor?computeType=2&imageId=a%2Fb&modelType=910C", "null"},
		{"catalog validate-image --url a&b", "GET", "webIde/validateCustomImageUrl?url=a%26b", "null"},
		{"env create --name training --model-type 910C --flavor f --image img --store-size 5", "POST", "multipleIde/createEnv", `{"computeType":2,"envType":"multiple","ideDevs":[{"computeType":"2","devEnvName":"training","image":"img","customImageUrl":"","flavor":"f","modelType":"910C","storeSize":5}]}`},
		{"env status a", "GET", "webIde/getStatus/a", "null"},
		{"env status a b", "POST", "multipleIde/batchQueryStatus", `{"devEnvIds":["a","b"]}`},
		{"env check a", "POST", "webIde/checkStatus/a", "null"},
		{"env start a", "POST", "webIde/connect/a", "null"},
		{"env start a b", "POST", "multipleIde/batchConnect", `{"devEnvIds":["a","b"]}`},
		{"env stop a", "POST", "webIde/stop/a", "null"},
		{"env stop a b", "POST", "multipleIde/batchStop", `{"devEnvIds":["a","b"]}`},
		{"env delete a --yes", "POST", "webIde/delete/a", "null"},
		{"env delete a b --yes", "POST", "multipleIde/batchDelete", `{"devEnvIds":["a","b"]}`},
		{"env list", "GET", "webIde/listDevEnv", "null"},
		{"env idle", "GET", "webIde/listLongTermIdleEnv", "null"},
		{"env spec-generations a", "GET", "multipleIde/a/spec/switchable-generations", "null"},
		{"env switch-spec a --flavor f", "PUT", "multipleIde/a/spec", `{"newFlavor":"f"}`},
		{"env resource a", "GET", "webIde/resourceInfo/a", "null"},
		{"env cann-version a", "GET", "cann/queryVersion/a", "null"},
		{"env cann-upgrade a --version v --force", "POST", "cann/upgrade", `{"devEnvId":"a","version":"v","isForce":1}`},
	} {
		t.Run(tc.cmd, func(t *testing.T) {
			args := append(strings.Fields(tc.cmd), "--dry-run", "--base-url", s.URL)
			out, err := run(t, fakeStore(nil), "", args...)
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			var body any
			if json.Unmarshal([]byte(out), &got) != nil || json.Unmarshal([]byte(tc.body), &body) != nil {
				t.Fatal(out)
			}
			want := map[string]any{"method": tc.method, "url": s.URL + "/hidevlabservice/" + tc.path, "body": body}
			if !reflect.DeepEqual(got, want) {
				t.Fatal(out, want)
			}
		})
	}
	out, err := run(t, fakeStore(nil), "", "env", "start", "id", "--cookie", "private-cookie", "--csrf-token", "private-token", "--dry-run", "--base-url", s.URL)
	if err != nil || strings.Contains(out, "private-") || calls.Load() != 0 {
		t.Fatal("preview leaked or sent a request", err)
	}
}

func TestSSHAndRawOutput(t *testing.T) {
	var passwords atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case web + "querySshConnection/id":
			fmt.Fprint(w, `{"code":200,"data":"ssh -p 2222 alice@node.example","extra":123}`)
		case web + "querySshPassword/id":
			passwords.Add(1)
			fmt.Fprint(w, `{"code":200,"data":"example-password"}`)
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer s.Close()
	for _, tc := range []struct {
		flags []string
		want  string
	}{{nil, "ssh -p 2222"},
		{[]string{"--json"}, `"extra":123`},
		{[]string{"--ssh-config", "--host-alias", "training"}, "Host training\n  HostName node.example\n  User alice\n  Port 2222\n"},
		{[]string{"--show-password"}, "example-password"}} {
		out, err := run(t, fakeStore{}, "", append([]string{"env", "ssh", "id", "--cookie", "test", "--csrf-token", "test", "--base-url", s.URL}, tc.flags...)...)
		if err != nil || !strings.Contains(out, tc.want) {
			t.Fatal(out, err)
		}
		if tc.want != "example-password" && (passwords.Load() != 0 || strings.Contains(out, "example-password")) {
			t.Fatal("unrequested password")
		}
	}
	if passwords.Load() != 1 {
		t.Fatal(passwords.Load())
	}
}

func TestUsageExit(t *testing.T) {
	for _, args := range [][]string{{"env", "delete", "id"},
		{"env", "delete", "a", "b"},
		{"env", "status"},
		{"env", "ssh", "id", "--ssh-config", "--host-alias", "bad\nHost *"},
		{"env", "create"},
		{"env", "cann-upgrade", "a"},
		{"account", "quota", "--scene", "other"},
		{"env", "start", "--bad-flag"}} {
		var out, stderr bytes.Buffer
		code := Execute(t.Context(), args, strings.NewReader(""), &out, &stderr, "dev")
		if code != 2 || !strings.Contains(out.String(), "Usage:") {
			t.Fatal(args, code, out.String(), stderr.String())
		}
	}
}

func TestCredentials(t *testing.T) {
	t.Setenv("HIDEVLAB_COOKIE", "")
	t.Setenv("HIDEVLAB_CSRF_TOKEN", "")
	s := fakeStore{}
	for _, tc := range []struct{ cmd, input string }{{"set-cookie", "secret-cookie\r\n"},
		{"set-csrf-token", "secret-token\n"},
		{"status", ""},
		{"clear-csrf-token", ""}} {
		out, err := run(t, s, tc.input, "config", tc.cmd)
		if err != nil || strings.Contains(out, "secret-") {
			t.Fatal(tc.cmd, err)
		}
	}
	if s[config.Cookie] != "sessionId=secret-cookie" || s[config.CSRF] != "" {
		t.Fatal("incorrect stored credentials")
	}
	t.Setenv("HIDEVLAB_COOKIE", "env-cookie")
	o := options{store: s}
	v, src, err := o.resolve(config.Cookie)
	if err != nil || v != "env-cookie" || src != "HIDEVLAB_COOKIE" {
		t.Fatal(src, err)
	}
	o.cookie = "flag-cookie"
	v, src, err = o.resolve(config.Cookie)
	if err != nil || v != "flag-cookie" || src != "flag" {
		t.Fatal(src, err)
	}
}
