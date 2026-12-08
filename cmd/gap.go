package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/zewolfe/griot/internal/config"
	"github.com/zewolfe/griot/internal/gap"
	"github.com/zewolfe/griot/internal/profile"
	"github.com/zewolfe/griot/internal/skillgraph"
	"github.com/zewolfe/griot/internal/store"
	"github.com/zewolfe/griot/internal/tui"
)

func newGapCmd(cfg *config.Config, skills string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "gap",
		Short: "Find the skills you are missing for your goal",
		Long: fmt.Sprintf(`Find the skills you are missing for your goal, starting from the skill graph, and save them.
Each gap has a priority (1 = address first), a weight from %d to %d (how much the goal depends
on it) and the model's confidence. Below %.1f confidence griot asks you about the gap once,
then analyses again with your answers. Without the model, the gaps are your goal and its
ancestors in the skill graph, minus skills you rated 3 or higher. A new analysis replaces
your edits and clears the saved path.
On a terminal the result opens in a list where you can edit it, as in griot gap edit.`, gap.MinWeight, gap.MaxWeight, gap.ConfidenceThreshold),
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, out := cmd.Context(), cmd.OutOrStdout()
			g, goal, state, st, err := loadGoal(ctx, cfg, skills)
			if err != nil {
				return err
			}
			if state.Profile == nil {
				return errors.New("no profile yet: run griot profile first")
			}
			forms, onTerminal := terminalForms(cmd)
			ask := prompter(cmd.InOrStdin(), out)
			if onTerminal {
				ask = forms.Ask
			}
			in := gap.Input{Graph: g, Profile: *state.Profile, Goal: goal}
			a, err := gap.Analyze(ctx, coachFor(cmd, *cfg, out), followUp(ask, out), in)
			if err != nil {
				return cancelled(err)
			}
			state.Gaps, state.Path = &a, nil
			if err := st.Save(ctx, state); err != nil {
				return err
			}
			if onTerminal && len(a.Gaps) > 0 {
				err := editGaps(ctx, forms, out, g, goal, &state, st)
				if errors.Is(err, tui.ErrCancelled) {
					return errors.New("cancelled: the analysis is saved, your edits are not")
				}
				if err != nil {
					return err
				}
			}
			printGaps(out, g, goal, *state.Gaps)
			return nil
		},
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "edit",
		Short: "Change your saved gaps in a list",
		Long: `Open your saved gaps in a list. Space puts a gap in or out of your learning path, x removes it,
a adds any skill from the skill graph, enter saves and esc leaves without saving.
A change clears the saved path, so griot path rebuilds it. Needs a terminal.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, out := cmd.Context(), cmd.OutOrStdout()
			forms, onTerminal := terminalForms(cmd)
			if !onTerminal {
				return errors.New("griot gap edit needs a terminal")
			}
			g, goal, state, st, err := loadGoal(ctx, cfg, skills)
			if err != nil {
				return err
			}
			if state.Gaps == nil {
				return errors.New("no gap analysis yet: run griot gap first")
			}
			if err := editGaps(ctx, forms, out, g, goal, &state, st); err != nil {
				return cancelled(err)
			}
			printGaps(out, g, goal, *state.Gaps)
			return nil
		},
	})
	return cmd
}

// loadGoal loads the skill graph and the state, and checks a goal is set.
func loadGoal(ctx context.Context, cfg *config.Config, skills string) (*skillgraph.Graph, skillgraph.Skill, store.State, *store.File, error) {
	fail := func(err error) (*skillgraph.Graph, skillgraph.Skill, store.State, *store.File, error) {
		return nil, skillgraph.Skill{}, store.State{}, nil, err
	}
	g, err := skillgraph.Parse([]byte(skills))
	if err != nil {
		return fail(err)
	}
	st := store.NewFile(cfg.StateFile)
	state, err := st.Load(ctx)
	if err != nil {
		return fail(err)
	}
	if state.Goal == nil {
		return fail(errors.New("no goal yet: run griot goal set stack <skill> first"))
	}
	goal, ok := g.Get(state.Goal.SkillID)
	if !ok {
		return fail(fmt.Errorf("goal skill id %d is not in the skill graph: set a new goal", state.Goal.SkillID))
	}
	return g, goal, state, st, nil
}

// editGaps opens the saved gaps in the list editor and saves the learner's
// changes. A change clears the path, because the path is built from the gaps.
func editGaps(ctx context.Context, forms tui.Forms, out io.Writer, g *skillgraph.Graph, goal skillgraph.Skill, state *store.State, st *store.File) error {
	a := *state.Gaps
	items := make([]tui.Item, len(a.Gaps))
	for i, gp := range a.Gaps {
		s, _ := g.Get(gp.SkillID)
		detail := gp.Reason
		if gp.Question != "" {
			detail += "\nOpen question: " + gp.Question
		}
		items[i] = tui.Item{
			Key: gp.SkillID, Title: s.Name, Detail: detail, Picked: !gp.NotInPath,
			Note: fmt.Sprintf("weight %d/%d, confidence %s", gp.Weight, gap.MaxWeight, confidenceLabel(a, gp)),
		}
	}
	candidates := make([]tui.Item, 0, len(g.Skills()))
	for _, s := range g.Skills() {
		c := tui.Item{Key: s.ID, Title: s.Name}
		if parents := g.Ancestors(s.ID); len(parents) > 0 {
			c.Note = "under " + parents[0].Name
		}
		candidates = append(candidates, c)
	}
	final, saved, err := forms.EditList(ctx, "Gaps to "+goal.Name+"  ([x] = in your path)", items, candidates, gap.MaxGaps)
	if err != nil {
		return err
	}
	if !saved {
		fmt.Fprintln(out, "Left without saving; your gaps are unchanged.")
		return nil
	}
	picks := make([]gap.Pick, len(final))
	for i, it := range final {
		picks[i] = gap.Pick{SkillID: it.Key, InPath: it.Picked}
	}
	edited, err := a.Edit(g, picks)
	if err != nil {
		return err
	}
	if reflect.DeepEqual(edited, a) {
		return nil
	}
	state.Gaps, state.Path = &edited, nil
	return st.Save(ctx, *state)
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
	fmt.Fprintln(tw, "  #\tSkill\tIn path\tWeight\tConfidence\tWhy")
	for _, gp := range a.Gaps {
		s, _ := g.Get(gp.SkillID)
		inPath := "yes"
		if gp.NotInPath {
			inPath = "no"
		}
		fmt.Fprintf(tw, "  %d\t%s\t%s\t%d/%d\t%s\t%s\n", gp.Priority, s.Name, inPath, gp.Weight, gap.MaxWeight, confidenceLabel(a, gp), gp.Reason)
	}
	tw.Flush()
}

// confidenceLabel says how sure the analysis is about a gap, or who added it.
func confidenceLabel(a gap.Analysis, gp gap.Gap) string {
	switch {
	case gp.ByLearner:
		return "added by you"
	case a.Offline:
		return "offline"
	case gp.Confidence < gap.ConfidenceThreshold:
		return fmt.Sprintf("%.2f (low)", gp.Confidence)
	}
	return fmt.Sprintf("%.2f", gp.Confidence)
}
