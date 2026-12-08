// Package cmd defines griot's commands. It is the only place adapters are built.
package cmd

import (
	"github.com/spf13/cobra"

	"github.com/zewolfe/griot/internal/config"
)

// NewRoot builds the griot command tree from the skills.json taxonomy.
// Subcommands get the config loaded once before they run.
func NewRoot(skills string) *cobra.Command {
	var (
		path string
		cfg  config.Config
	)
	root := &cobra.Command{
		Use:          "griot",
		Short:        "Learn a new stack in short daily sessions",
		SilenceUsage: true,
		PersistentPreRunE: func(*cobra.Command, []string) error {
			var err error
			cfg, err = config.Load(path)
			return err
		},
	}
	root.PersistentFlags().StringVar(&path, "config", "", "config file (default <user config dir>/griot/config.yaml)")
	root.AddCommand(newConfigCmd(&cfg), newProfileCmd(&cfg), newGoalCmd(&cfg, skills), newGapCmd(&cfg, skills), newPathCmd(&cfg, skills), newProgressCmd(&cfg, skills), newMarkCmd(&cfg, skills, true), newMarkCmd(&cfg, skills, false), newTodayCmd(&cfg, skills), newReviewedCmd(&cfg, skills))
	return root
}
