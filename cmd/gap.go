package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/zewolfe/griot/internal/config"
	"github.com/zewolfe/griot/internal/gap"
	"github.com/zewolfe/griot/internal/profile"
	"github.com/zewolfe/griot/internal/skillgraph"
	"github.com/zewolfe/griot/internal/store"
)

func newGapCmd(cfg *config.Config, skills string) *cobra.Command {
	return &cobra.Command{
		Use:   "gap",
		Short: "Find the skills you are missing for your goal",
		Long: fmt.Sprintf(`Find the skills you are missing for your goal, starting from the skill graph, and save them.
Each gap has a priority (1 = address first), a weight from %d to %d (how much the goal depends
on it) and the model's confidence. Below %.1f confidence griot asks you about the gap once,
then analyses again with your answers. Without the model, the gaps are your goal and its
ancestors in the skill graph, minus skills you rated 3 or higher. A new analysis clears
the saved path.`, gap.MinWeight, gap.MaxWeight, gap.ConfidenceThreshold),
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, out := cmd.Context(), cmd.OutOrStdout()
			g, err := skillgraph.Parse([]byte(skills))
			if err != nil {
				return err
			}
			st := store.NewFile(cfg.StateFile)
			state, err := st.Load(ctx)
			if err != nil {
				return err
			}
			if state.Profile == nil {
				return errors.New("no profile yet: run griot profile first")
			}
			if state.Goal == nil {
				return errors.New("no goal yet: run griot goal set stack <skill> first")
			}
			goal, ok := g.Get(state.Goal.SkillID)
			if !ok {
				return fmt.Errorf("goal skill id %d is not in the skill graph: set a new goal", state.Goal.SkillID)
			}

			in := gap.Input{Graph: g, Profile: *state.Profile, Goal: goal}
			a, err := gap.Analyze(ctx, coachFor(cmd, *cfg, out), followUp(prompter(cmd.InOrStdin(), out), out), in)
			if err != nil {
				return cancelled(err)
			}
			state.Gaps, state.Path = &a, nil
			if err := st.Save(ctx, state); err != nil {
				return err
			}
			printGaps(out, g, goal, a)
			return nil
		},
	}
}

// followUp introduces the low-confidence questions before the first one.
func followUp(ask profile.AskFunc, out io.Writer) profile.AskFunc {
	introduced := false
	return func(ctx context.Context, q string) (string, error) {
		if !introduced {
			fmt.Fprintln(out, "\nThe analysis is unsure about some gaps. Your answers sharpen it.")
			introduced = true
		}
		return ask(ctx, q)
	}
}

func printGaps(out io.Writer, g *skillgraph.Graph, goal skillgraph.Skill, a gap.Analysis) {
	if len(a.Gaps) == 0 {
		fmt.Fprintf(out, "\nNo gaps found: you already cover %s.\n", goal.Name)
		return
	}
	fmt.Fprintf(out, "\nGaps to %s, saved:\n", goal.Name)
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "  #\tSkill\tWeight\tConfidence\tWhy")
	for _, gp := range a.Gaps {
		s, _ := g.Get(gp.SkillID)
		conf := "offline"
		if !a.Offline {
			conf = fmt.Sprintf("%.2f", gp.Confidence)
			if gp.Confidence < gap.ConfidenceThreshold {
				conf += " (low)"
			}
		}
		fmt.Fprintf(tw, "  %d\t%s\t%d/%d\t%s\t%s\n", gp.Priority, s.Name, gp.Weight, gap.MaxWeight, conf, gp.Reason)
	}
	tw.Flush()
}
