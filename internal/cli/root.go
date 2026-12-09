package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/saurlax/hidevlab-cli/internal/api"
	"github.com/saurlax/hidevlab-cli/internal/config"
	"github.com/spf13/cobra"
)

const web = "/hidevlabservice/webIde/"
const multi = "/hidevlabservice/multipleIde/"

type options struct {
	store                    config.Store
	cookie, csrf, base, path string
	timeout                  time.Duration
	json, dry                bool
}

type usageError struct{ error }

func invalid(s string) error { return usageError{errors.New(s)} }

func Execute(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer, version string) int {
	root := New(version)
	root.SetArgs(args)
	root.SetIn(in)
	root.SetOut(out)
	root.SetErr(errOut)
	cmd, err := root.ExecuteContextC(ctx)
	if err == nil {
		return 0
	}
	fmt.Fprintln(errOut, "Error:", err)
	var u usageError
	if errors.As(err, &u) || strings.HasPrefix(err.Error(), "unknown command") {
		cmd.Help()
		return 2
	}
	return 1
}

func group(name, desc string) *cobra.Command {
	return &cobra.Command{Use: name, Short: desc, Args: arguments(0, 0), RunE: func(c *cobra.Command, _ []string) error { return c.Help() }}
}

func New(version string) *cobra.Command { return newRoot(version, config.SystemStore{}) }

func newRoot(version string, store config.Store) *cobra.Command {
	o := &options{store: store}
	root := group("hidevlab", "Manage HiDevLab NPU development environments")
	root.Version = version
	root.SilenceErrors = true
	root.SilenceUsage = true
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageError{err} })
	f := root.PersistentFlags()
	f.StringVar(&o.cookie, "cookie", "", "HiDevLab sessionId or Cookie header override")
	f.StringVar(&o.csrf, "csrf-token", "", "CSRF token override")
	f.StringVar(&o.path, "config", "", "Explicit plaintext credential file")
	f.StringVar(&o.base, "base-url", api.BaseURL, "Gateway base URL")
	f.DurationVar(&o.timeout, "timeout", 30*time.Second, "Per-request timeout")
	f.BoolVar(&o.json, "json", false, "Print the complete API envelope")
	f.BoolVar(&o.dry, "dry-run", false, "Preview requests offline")
	root.AddCommand(o.configCmd(), o.account(), o.catalog(), o.env())
	root.InitDefaultCompletionCmd()
	completion, _, _ := root.Find([]string{"completion"})
	completion.Args = arguments(0, 0)
	return root
}

func arguments(min, max int) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		if len(args) < min || max >= 0 && len(args) > max {
			return invalid("incorrect number of arguments")
		}
		for _, v := range args {
			if strings.TrimSpace(v) == "" || v == "." || v == ".." {
				return invalid("invalid empty or relative identifier")
			}
		}
		return nil
	}
}

type plan func(*cobra.Command, []string) (api.Request, error)

func (o *options) command(use, desc string, min, max int, build plan) *cobra.Command {
	return &cobra.Command{Use: use, Short: desc, Args: arguments(min, max), RunE: func(cmd *cobra.Command, args []string) error {
		r, err := build(cmd, args)
		if err != nil {
			return err
		}
		return o.run(cmd, []api.Request{r}, nil)
	}}
}

func endpoint(method, path string, body any) api.Request {
	return api.Request{Method: method, Path: path, Body: body}
}

func (o *options) get(use, desc, path string) *cobra.Command {
	return o.command(use, desc, 0, 0, func(*cobra.Command, []string) (api.Request, error) { return endpoint("GET", path, nil), nil })
}

func (o *options) run(cmd *cobra.Command, requests []api.Request, format func([]*api.Response) error) error {
	if err := api.ValidateBase(o.base); err != nil {
		return usageError{err}
	}
	if o.timeout <= 0 {
		return invalid("--timeout must be positive")
	}
	out := cmd.OutOrStdout()
	if o.dry {
		var previews []any
		for _, r := range requests {
			previews = append(previews, map[string]any{"method": r.Method, "url": strings.TrimRight(o.base, "/") + r.Path, "body": r.Body})
		}
		if len(previews) == 1 {
			return json.NewEncoder(out).Encode(previews[0])
		}
		return json.NewEncoder(out).Encode(previews)
	}
	cookie, _, err := o.resolve(config.Cookie)
	if err != nil {
		return err
	}
	if cookie == "" {
		return errors.New("save a HiDevLab sessionId with hidevlab config set-cookie")
	}
	token, source, err := o.resolve(config.CSRF)
	if err != nil {
		return err
	}
	var save func(string)
	if source == "file" || source == "keyring" {
		save = func(v string) {
			if err := o.storage().Set(config.CSRF, v); err != nil {
				fmt.Fprintln(cmd.ErrOrStderr(), "Warning: could not save the refreshed CSRF token:", err)
			}
		}
	}
	client, err := api.New(o.base, cookie, token, o.timeout, save)
	if err != nil {
		return err
	}
	var results []*api.Response
	for _, r := range requests {
		resp, err := client.Call(cmd.Context(), r)
		if err != nil {
			return err
		}
		results = append(results, resp)
	}
	if format != nil {
		return format(results)
	}
	return o.render(out, results[0])
}

func (o *options) render(out io.Writer, res *api.Response) error {
	if o.json {
		return json.NewEncoder(out).Encode(res.Raw)
	}
	var data any
	if len(res.Data) > 0 {
		dec := json.NewDecoder(bytes.NewReader(res.Data))
		dec.UseNumber()
		if err := dec.Decode(&data); err != nil {
			return err
		}
	}
	switch v := data.(type) {
	case nil:
		_, err := fmt.Fprintln(out, "OK")
		return err
	case []any:
		if len(v) > 0 {
			if _, ok := v[0].(map[string]any); ok {
				return table(out, v)
			}
		}
	case string:
		_, err := fmt.Fprintln(out, v)
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(data)
}

func table(out io.Writer, rows []any) error {
	keys := map[string]bool{}
	for _, row := range rows {
		obj, ok := row.(map[string]any)
		if !ok {
			return json.NewEncoder(out).Encode(rows)
		}
		for k := range obj {
			keys[k] = true
		}
	}
	cols := make([]string, 0, len(keys))
	for k := range keys {
		cols = append(cols, k)
	}
	sort.Strings(cols)
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, strings.Join(cols, "\t"))
	for _, row := range rows {
		cells := make([]string, len(cols))
		for i, k := range cols {
			v := row.(map[string]any)[k]
			if s, ok := v.(string); ok {
				cells[i] = s
			} else if v != nil {
				b, _ := json.Marshal(v)
				cells[i] = string(b)
			}
		}
		fmt.Fprintln(w, strings.Join(cells, "\t"))
	}
	return w.Flush()
}
