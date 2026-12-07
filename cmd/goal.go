package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/zewolfe/griot/internal/config"
	"github.com/zewolfe/griot/internal/profile"
	"github.com/zewolfe/griot/internal/skillgraph"
	"github.com/zewolfe/griot/internal/store"
)

func newGoalCmd(cfg *config.Config, skills string) *cobra.Command {
	goal := &cobra.Command{
		Use:   "goal",
		Short: "Set what you want to learn",
	}
	goal.AddCommand(&cobra.Command{
		Use:     "set stack <skill>",
		Short:   "Set your goal to a skill from the skill graph",
		Long:    "Set your goal to a skill from skills.json, matched ignoring case.\nA new goal clears the saved gap analysis and path. Only stack goals exist so far.",
		Example: "  griot goal set stack Golang\n  griot goal set stack Microsoft Power BI",
		Args:    cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if args[0] != "stack" {
				return fmt.Errorf("goal kind %q: only stack goals exist so far", args[0])
			}
			g, err := skillgraph.Parse([]byte(skills))
			if err != nil {
				return err
			}
			name := strings.Join(args[1:], " ")
			skill, ok := g.Find(name)
			if !ok {
				return fmt.Errorf("%q is not in the skill graph (skills.json)", name)
			}
			ctx := cmd.Context()
			st := store.NewFile(cfg.StateFile)
			state, err := st.Load(ctx)
			if err != nil {
				return err
			}
			state.Goal, state.Gaps, state.Path = &profile.Goal{SkillID: skill.ID}, nil, nil
			if err := st.Save(ctx, state); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Goal set: learn %s.\n", skill.Name)
			return nil
		},
	})
	return goal
}
