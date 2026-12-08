package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/zewolfe/griot/internal/config"
	"github.com/zewolfe/griot/internal/plan"
	"github.com/zewolfe/griot/internal/skillgraph"
	"github.com/zewolfe/griot/internal/store"
	"github.com/zewolfe/griot/internal/tui"
)

// viewFlags are the output flags shared by path, progress, done and undone.
type viewFlags struct {
	minutes int
	json    bool
}

func (f *viewFlags) register(cmd *cobra.Command) {
	cmd.Flags().IntVar(&f.minutes, "minutes", 20, "minutes you can spend a day")
	cmd.Flags().BoolVar(&f.json, "json", false, "print the path and progress as JSON")
}

func newProgressCmd(cfg *config.Config, skills string) *cobra.Command {
	var flags viewFlags
	cmd := &cobra.Command{
		Use:   "progress",
		Short: "Show what is done, what is next and when you will finish",
		Long: `Show each step of your saved path as done or open, the next step, the time left, and two
finish dates: at your planned daily budget, and at the pace you have actually kept. Your pace is
the step minutes you marked done per day, from the day the path was built to your last update.
Finished steps that a rebuilt path no longer has are listed as lost.
Mark steps with griot done and griot undone.
On a terminal this opens a progress screen: You and Plan bars (where the planned pace would be
by today), both paces side by side, and the next step. Space marks the next step done, u undoes,
enter saves and esc leaves without saving.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runMark(cmd, cfg, skills, flags, nil, true)
		},
	}
	flags.register(cmd)
	return cmd
}

func newMarkCmd(cfg *config.Config, skills string, done bool) *cobra.Command {
	var flags viewFlags
	cmd := &cobra.Command{
		Use:     "done <step>...",
		Short:   "Mark steps of your path as done",
		Long:    "Mark steps done by their number in griot progress or by slug, save them, and show your progress.\nA step already done keeps its date; to redo one, run griot undone first.",
		Example: "  griot done 1\n  griot done 2 3\n  griot done react.hooks",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runMark(cmd, cfg, skills, flags, args, done)
		},
	}
	if !done {
		cmd.Use, cmd.Short = "undone <step>...", "Mark steps of your path as not done"
		cmd.Long = "Mark steps open again by number or slug, save them, and show your progress.\nThe slug of a lost step clears it from the lost list."
		cmd.Example = "  griot undone 2\n  griot undone react.hooks"
	}
	flags.register(cmd)
	return cmd
}

// runMark marks refs done or open, saves any change, and prints the path
// with its progress. With no refs it only prints.
func runMark(cmd *cobra.Command, cfg *config.Config, skills string, flags viewFlags, refs []string, done bool) error {
	ctx, out := cmd.Context(), cmd.OutOrStdout()
	if err := plan.CheckBudget(flags.minutes); err != nil {
		return err
	}
	g, goal, state, st, err := loadPath(ctx, cfg, skills)
	if err != nil {
		return err
	}
	now := time.Now()
	if len(refs) > 0 {
		if err := recordMarks(ctx, st, &state, refs, done, now); err != nil {
			return err
		}
	} else if forms, ok := terminalForms(cmd); ok && !flags.json {
		err := showProgress(ctx, forms, out, g, goal, &state, st, flags.minutes, now)
		if errors.Is(err, tui.ErrCancelled) {
			return errors.New("cancelled: your progress is unchanged")
		}
		return err
	}
	v, err := newPathView(g, goal, *state.Path, progressOf(state), flags.minutes, now)
	if err != nil {
		return err
	}
	if flags.json {
		return writeJSON(out, v)
	}
	printProgress(out, v)
	return nil
}

// loadPath loads the state and checks it has a valid saved path and goal.
func loadPath(ctx context.Context, cfg *config.Config, skills string) (*skillgraph.Graph, skillgraph.Skill, store.State, *store.File, error) {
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
	if state.Path == nil || state.Gaps == nil || state.Goal == nil {
		return fail(errors.New("no path yet: run griot path first"))
	}
	if err := state.Path.Validate(state.Gaps.InPath()); err != nil {
		return fail(fmt.Errorf("saved path is invalid (%w): run griot gap to rebuild it", err))
	}
	goal, ok := g.Get(state.Goal.SkillID)
	if !ok {
		return fail(fmt.Errorf("goal skill id %d is not in the skill graph: set a new goal", state.Goal.SkillID))
	}
	return g, goal, state, st, nil
}

// recordMarks marks the referenced steps done or open and saves any change.
func recordMarks(ctx context.Context, st *store.File, state *store.State, refs []string, done bool, now time.Time) error {
	pr, changed, err := plan.Mark(plan.Check(*state.Path, progressOf(*state)), progressOf(*state), refs, done, now)
	if err != nil || len(changed) == 0 {
		return err
	}
	state.Progress = &pr
	return st.Save(ctx, *state)
}

func progressOf(s store.State) plan.Progress {
	if s.Progress == nil {
		return plan.Progress{}
	}
	return *s.Progress
}

func printProgress(out io.Writer, v pathView) {
	done := 0
	fmt.Fprintln(out)
	for _, s := range v.Steps {
		mark, note := "[ ]", ""
		switch {
		case s.Done:
			mark, note = "[x]", "  done "+s.DoneAt.Format("2 Jan")
			done++
		case s.Next:
			note = "  <- next"
		}
		fmt.Fprintf(out, "%s %d. %s  (%s)%s\n", mark, s.Number, s.Title, duration(s.Minutes), note)
	}
	printLost(out, v.Lost)
	fmt.Fprintf(out, "\n%d of %s done, %s of %s.\n", done, plural(len(v.Steps), "step"), duration(v.DoneMinutes), duration(v.DoneMinutes+v.LeftMinutes))
	if v.Complete {
		fmt.Fprintln(out, "Path complete.")
		return
	}
	fmt.Fprintf(out, "Left: %s.\n", duration(v.LeftMinutes))
	fmt.Fprintf(out, "Planned pace (%.0f of your %d min a day): %s, done by %s.\n",
		v.Planned.MinutesPerDay, v.DailyMinutes, plural(v.Planned.Days, "day"), longDate(v.Planned.Finish))
	if v.Actual == nil {
		fmt.Fprintln(out, "Your pace: not measured yet. Mark a step done with griot done.")
		return
	}
	fmt.Fprintf(out, "Your pace (%.0f min a day, last update %s): %s, done by %s.\n",
		v.Actual.MinutesPerDay, daysAgo(v.Actual.DaysSinceUpdate), plural(v.Actual.Days, "day"), longDate(v.Actual.Finish))
}

// longDate turns a view's YYYY-MM-DD date into "Mon 2 Jan 2006".
func longDate(date string) string {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return date
	}
	return d.Format("Mon 2 Jan 2006")
}

func daysAgo(days int) string {
	switch days {
	case 0:
		return "today"
	case 1:
		return "yesterday"
	}
	return fmt.Sprintf("%d days ago", days)
}
