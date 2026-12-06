package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/zewolfe/griot/internal/config"
)

func newConfigCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:   "config",
		Short: "Show the effective settings",
		Long:  "Show the effective settings from defaults, the config file and GRIOT_* env vars.\nThe API key is read only from " + config.APIKeyEnv + " and is never shown.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			key := "not set (offline coach)"
			if cfg.APIKey != "" {
				key = "set"
			}
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "model:      %s\ntimeout:    %s\nstate_file: %s\napi_key:    %s\n",
				cfg.Model, cfg.Timeout, cfg.StateFile, key)
			return err
		},
	}
}
