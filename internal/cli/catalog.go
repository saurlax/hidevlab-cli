package cli

import (
	"net/url"
	"strings"

	"github.com/saurlax/hidevlab-cli/internal/api"
	"github.com/spf13/cobra"
)

func (o *options) catalog() *cobra.Command {
	g := group("catalog", "Look up devices, images and compute flavors")
	g.AddCommand(o.get("defaults", "Show environment defaults", web+"loadDefaultData"), o.get("devices", "List device types", web+"listDeviceType"))
	for _, item := range []struct{ name, path string }{{"images", "listImage"}, {"flavors", "listFlavor"}, {"validate-image", "validateCustomImageUrl"}} {
		var model, image, address string
		c := o.command(item.name, "Query "+item.path, 0, 0, func(*cobra.Command, []string) (api.Request, error) {
			q := url.Values{}
			if item.name == "validate-image" {
				if strings.TrimSpace(address) == "" {
					return api.Request{}, invalid("--url is required")
				}
				q.Set("url", address)
			} else {
				if strings.TrimSpace(model) == "" {
					return api.Request{}, invalid("--model-type is required")
				}
				q.Set("modelType", model)
				if item.name == "flavors" {
					q.Set("computeType", "2")
					if image != "" {
						q.Set("imageId", image)
					}
				}
			}
			return endpoint("GET", web+item.path+"?"+q.Encode(), nil), nil
		})
		if item.name == "validate-image" {
			c.Flags().StringVar(&address, "url", "", "Custom image URL (required)")
		} else {
			c.Flags().StringVar(&model, "model-type", "", "Device model (required)")
		}
		if item.name == "flavors" {
			c.Flags().StringVar(&image, "image-id", "", "Filter by image ID")
		}
		g.AddCommand(c)
	}
	return g
}
