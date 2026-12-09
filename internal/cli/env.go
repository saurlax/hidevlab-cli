package cli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/saurlax/hidevlab-cli/internal/api"
	"github.com/spf13/cobra"
)

func (o *options) env() *cobra.Command {
	g := group("env", "Manage development environments")
	g.AddCommand(o.get("list", "List environments", web+"listDevEnv"), o.get("idle", "List long-term idle environments", web+"listLongTermIdleEnv"), o.create(), o.ssh())
	for _, s := range []struct{ use, desc, method, path string }{
		{"check", "Inspect connection status and WebIDE URL", "POST", web + "checkStatus/%s"},
		{"resource", "Show environment resources", "GET", web + "resourceInfo/%s"},
		{"cann-version", "List CANN versions", "GET", "/hidevlabservice/cann/queryVersion/%s"},
		{"spec-generations", "Show switchable device generations", "GET", multi + "%s/spec/switchable-generations"}} {
		g.AddCommand(o.command(s.use+" ID", s.desc, 1, 1, func(_ *cobra.Command, a []string) (api.Request, error) {
			return endpoint(s.method, fmt.Sprintf(s.path, url.PathEscape(a[0])), nil), nil
		}))
	}
	for _, s := range []struct{ name, desc, method, single, batch string }{
		{"status", "Show environment status", "GET", "getStatus", "batchQueryStatus"},
		{"start", "Start environments and report queue status", "POST", "connect", "batchConnect"},
		{"stop", "Stop environments", "POST", "stop", "batchStop"},
		{"delete", "Permanently delete environments", "POST", "delete", "batchDelete"}} {
		var yes bool
		cmd := o.command(s.name+" ID [ID...]", s.desc, 1, -1, func(_ *cobra.Command, a []string) (api.Request, error) {
			if s.name == "delete" && !yes {
				return api.Request{}, invalid("permanent deletion requires --yes")
			}
			if len(a) == 1 {
				return endpoint(s.method, web+s.single+"/"+url.PathEscape(a[0]), nil), nil
			}
			return endpoint("POST", multi+s.batch, map[string]any{"devEnvIds": a}), nil
		})
		if s.name == "delete" {
			cmd.Flags().BoolVar(&yes, "yes", false, "Confirm permanent deletion")
		}
		g.AddCommand(cmd)
	}
	var flavor, version string
	var force bool
	spec := o.command("switch-spec ID", "Select a flavor for the next boot", 1, 1, func(_ *cobra.Command, a []string) (api.Request, error) {
		if strings.TrimSpace(flavor) == "" {
			return api.Request{}, invalid("--flavor is required")
		}
		return endpoint("PUT", multi+url.PathEscape(a[0])+"/spec", map[string]string{"newFlavor": flavor}), nil
	})
	spec.Flags().StringVar(&flavor, "flavor", "", "New compute flavor (required)")
	upgrade := o.command("cann-upgrade ID", "Upgrade the CANN version", 1, 1, func(_ *cobra.Command, a []string) (api.Request, error) {
		if strings.TrimSpace(version) == "" {
			return api.Request{}, invalid("--version is required")
		}
		n := 0
		if force {
			n = 1
		}
		return endpoint("POST", "/hidevlabservice/cann/upgrade", map[string]any{"devEnvId": a[0], "version": version, "isForce": n}), nil
	})
	upgrade.Flags().StringVar(&version, "version", "", "Target CANN version (required)")
	upgrade.Flags().BoolVar(&force, "force", false, "Force upgrade")
	g.AddCommand(spec, upgrade)
	return g
}

func (o *options) create() *cobra.Command {
	var name, model, flavor, image, custom string
	var size int
	c := o.command("create", "Create an NPU development environment", 0, 0, func(*cobra.Command, []string) (api.Request, error) {
		if strings.TrimSpace(name) == "" || strings.TrimSpace(model) == "" || strings.TrimSpace(flavor) == "" {
			return api.Request{}, invalid("--name, --model-type and --flavor are required")
		}
		if (strings.TrimSpace(image) == "") == (strings.TrimSpace(custom) == "") {
			return api.Request{}, invalid("choose one of --image and --custom-image")
		}
		if size < 0 {
			return api.Request{}, invalid("--store-size must be nonnegative")
		}
		dev := map[string]any{"computeType": "2", "modelType": model, "image": image, "customImageUrl": custom, "devEnvName": name, "flavor": flavor, "storeSize": size}
		return endpoint("POST", multi+"createEnv", map[string]any{"computeType": 2, "envType": "multiple", "ideDevs": []any{dev}}), nil
	})
	f := c.Flags()
	f.StringVar(&name, "name", "", "Environment name")
	f.StringVar(&model, "model-type", "", "Device model")
	f.StringVar(&flavor, "flavor", "", "Compute flavor")
	f.StringVar(&image, "image", "", "Catalog image ID")
	f.StringVar(&custom, "custom-image", "", "Custom image URL")
	f.IntVar(&size, "store-size", 0, "Requested storage size")
	return c
}

var sshPattern = regexp.MustCompile(`^ssh +\-p +([0-9]+) +([A-Za-z0-9_.-]+)@([A-Za-z0-9.:-]+)$`)
var aliasPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

func (o *options) ssh() *cobra.Command {
	var password, stanza bool
	var alias string
	c := &cobra.Command{Use: "ssh ID", Short: "Show SSH connection details", Args: arguments(1, 1), RunE: func(cmd *cobra.Command, a []string) error {
		if stanza && (password || o.json) {
			return invalid("--ssh-config produces a stanza; select one output format")
		}
		if cmd.Flags().Changed("host-alias") && !stanza {
			return invalid("--host-alias requires --ssh-config")
		}
		host := alias
		if host == "" {
			host = a[0]
		}
		if stanza && !aliasPattern.MatchString(host) {
			return invalid("supply a single SSH host name with --host-alias")
		}
		id := url.PathEscape(a[0])
		requests := []api.Request{endpoint("GET", web+"querySshConnection/"+id, nil)}
		if password {
			requests = append(requests, endpoint("GET", web+"querySshPassword/"+id, nil))
		}
		return o.run(cmd, requests, func(rs []*api.Response) error {
			out := cmd.OutOrStdout()
			if stanza {
				var command string
				if err := json.Unmarshal(rs[0].Data, &command); err != nil {
					return fmt.Errorf("invalid SSH command")
				}
				m := sshPattern.FindStringSubmatch(command)
				if m == nil {
					return fmt.Errorf("unexpected SSH command format")
				}
				port, err := strconv.Atoi(m[1])
				if err != nil || port < 1 || port > 65535 {
					return fmt.Errorf("invalid SSH port")
				}
				_, err = fmt.Fprintf(out, "Host %s\n  HostName %s\n  User %s\n  Port %d\n", host, m[3], m[2], port)
				return err
			}
			if o.json && password {
				return json.NewEncoder(out).Encode(map[string]json.RawMessage{"connection": rs[0].Raw, "password": rs[1].Raw})
			}
			for _, res := range rs {
				if err := o.render(out, res); err != nil {
					return err
				}
			}
			return nil
		})
	}}
	c.Flags().BoolVar(&password, "show-password", false, "Retrieve and display the SSH password")
	c.Flags().BoolVar(&stanza, "ssh-config", false, "Print an OpenSSH configuration stanza")
	c.Flags().StringVar(&alias, "host-alias", "", "SSH config host name (defaults to ID)")
	return c
}
