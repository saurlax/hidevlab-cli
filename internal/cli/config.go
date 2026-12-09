package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/saurlax/hidevlab-cli/internal/api"
	"github.com/saurlax/hidevlab-cli/internal/config"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func (o *options) storage() config.Store {
	if o.path != "" {
		return config.File(o.path)
	}
	return o.store
}

func (o *options) resolve(key string) (string, string, error) {
	flag, env := o.cookie, "HIDEVLAB_COOKIE"
	if key == config.CSRF {
		flag, env = o.csrf, "HIDEVLAB_CSRF_TOKEN"
	}
	if flag != "" {
		return flag, "flag", nil
	}
	if v := os.Getenv(env); v != "" {
		return v, env, nil
	}
	source := "keyring"
	if o.path != "" {
		source = "file"
	}
	v, err := o.storage().Get(key)
	return v, source, err
}

func readSecret(cmd *cobra.Command, prompt string) (string, error) {
	in := cmd.InOrStdin()
	var b []byte
	var err error
	if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		fmt.Fprintf(cmd.ErrOrStderr(), "Enter %s: ", prompt)
		b, err = term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(cmd.ErrOrStderr())
	} else {
		b, err = io.ReadAll(io.LimitReader(in, 65537))
	}
	if err != nil {
		return "", err
	}
	v := strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
	if len(b) > 65536 || strings.TrimSpace(v) == "" || strings.ContainsAny(v, "\r\n\x00") {
		return "", invalid("enter one non-empty credential line")
	}
	return v, nil
}

func (o *options) configCmd() *cobra.Command {
	g := group("config", "Manage local session credentials")
	g.PersistentPreRunE = func(*cobra.Command, []string) error {
		if o.dry {
			return invalid("--dry-run applies to API commands")
		}
		return nil
	}
	g.AddCommand(&cobra.Command{
		Use:     "set-cookie",
		Aliases: []string{"set-session"},
		Short:   "Save HiDevLab sessionId (or full Cookie header) from hidden input or stdin",
		Args:    arguments(0, 0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			v, err := readSecret(cmd, "HiDevLab sessionId (or full Cookie header)")
			if err != nil {
				return err
			}
			return o.storage().Set(config.Cookie, api.NormalizeCookie(v))
		},
	})
	g.AddCommand(&cobra.Command{
		Use:   "set-csrf-token",
		Short: "Save csrf-token from hidden input or stdin",
		Args:  arguments(0, 0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			v, err := readSecret(cmd, config.CSRF)
			if err != nil {
				return err
			}
			return o.storage().Set(config.CSRF, strings.TrimSpace(v))
		},
	})
	g.AddCommand(&cobra.Command{Use: "clear-csrf-token", Short: "Clear the saved CSRF token", Args: arguments(0, 0), RunE: func(*cobra.Command, []string) error { return o.storage().Set(config.CSRF, "") }})
	g.AddCommand(&cobra.Command{Use: "status", Short: "Show credential sources and availability", Args: arguments(0, 0), RunE: func(cmd *cobra.Command, _ []string) error {
		type status struct {
			Source     string `json:"source"`
			Configured bool   `json:"configured"`
		}
		states := map[string]status{}
		for _, key := range []string{config.Cookie, config.CSRF} {
			v, source, err := o.resolve(key)
			if err != nil {
				return err
			}
			states[key] = status{source, v != ""}
		}
		out := cmd.OutOrStdout()
		if o.json {
			return json.NewEncoder(out).Encode(states)
		}
		for _, key := range []string{config.Cookie, config.CSRF} {
			s := states[key]
			if _, err := fmt.Fprintf(out, "%s  %s  configured=%t\n", key, s.Source, s.Configured); err != nil {
				return err
			}
		}
		return nil
	}})
	return g
}
