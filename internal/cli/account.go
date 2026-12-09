package cli

import (
	"github.com/saurlax/hidevlab-cli/internal/api"
	"github.com/spf13/cobra"
)

func (o *options) account() *cobra.Command {
	g := group("account", "Inspect identity, permissions and NPU card hours")
	g.AddCommand(o.get("whoami", "Show the current account", api.UserInfo), o.get("permission", "Show development access", web+"hasPermission"), o.get("usage", "Show time usage", web+"getUserUsedTime"), o.get("linked", "List linked accounts", "/hidevlabservice/account/linkedAccounts"))
	var scene string
	quota := o.command("quota", "Show NPU card-hour balance", 0, 0, func(*cobra.Command, []string) (api.Request, error) {
		if scene != "normal" && scene != "beta" {
			return api.Request{}, invalid("--scene must be normal or beta")
		}
		return endpoint("GET", web+"get-npu-card-hours?experienceScene="+scene, nil), nil
	})
	quota.Flags().StringVar(&scene, "scene", "normal", "Experience scene (normal or beta)")
	g.AddCommand(quota)
	return g
}
