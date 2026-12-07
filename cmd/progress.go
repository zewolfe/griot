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
	"github.com/zewolfe/griot/internal/store"
)

func newProgressCmd(cfg *config.Config) *cobra.Command {
	var minutes int
	cmd := &cobra.Command{
		Use:   "progress",
		Short: "Show what is done, what is next and when you will finish",
		Long: `Show each step of your saved path as done or open, the next step, the time left, and two
finish dates: at your planned daily budget, and at the pace you have actually kept. Your pace is
the step minutes you marked done per day, from the day the path was built to your last update.
Mark steps done with griot done.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			state, _, err := loadPath(cmd.Context(), cfg, minutes)
			if err != nil {
				return err
			}
			return printProgress(cmd.OutOrStdout(), *state.Path, progressOf(state), minutes, time.Now())
		},
	}
	cmd.Flags().IntVar(&minutes, "minutes", 20, "minutes you can spend a day")
	return cmd
}

func newDoneCmd(cfg *config.Config) *cobra.Command {
	var minutes int
	cmd := &cobra.Command{
		Use:     "done <step>...",
		Short:   "Mark steps of your path as done",
		Long:    "Mark steps done by their number in griot progress or by slug, save them, and show your progress.",
		Example: "  griot done 1\n  griot done 2 3\n  griot done react.hooks",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, out := cmd.Context(), cmd.OutOrStdout()
			state, st, err := loadPath(ctx, cfg, minutes)
			if err != nil {
				return err
			}
			now := time.Now()
			pr, err := recordDone(ctx, st, &state, args, now)
			if err != nil {
				return err
			}
			return printProgress(out, *state.Path, pr, minutes, now)
		},
	}
	cmd.Flags().IntVar(&minutes, "minutes", 20, "minutes you can spend a day")
	return cmd
}

// loadPath loads the state and checks it has a valid saved path.
func loadPath(ctx context.Context, cfg *config.Config, minutes int) (store.State, *store.File, error) {
	if err := plan.CheckBudget(minutes); err != nil {
		return store.State{}, nil, err
	}
	st := store.NewFile(cfg.StateFile)
	state, err := st.Load(ctx)
	if err != nil {
		return store.State{}, nil, err
	}
	if state.Path == nil || state.Gaps == nil {
		return store.State{}, nil, errors.New("no path yet: run griot path first")
	}
	if err := state.Path.Validate(*state.Gaps); err != nil {
		return store.State{}, nil, fmt.Errorf("saved path is invalid (%w): run griot gap to rebuild it", err)
	}
	return state, st, nil
}

// recordDone marks the referenced steps done and saves the progress.
func recordDone(ctx context.Context, st *store.File, state *store.State, refs []string, now time.Time) (plan.Progress, error) {
	items := plan.Check(*state.Path, progressOf(*state))
	pr, added, err := plan.MarkDone(items, progressOf(*state), refs, now)
	if err != nil {
		return plan.Progress{}, err
	}
	if len(added) == 0 {
		return pr, nil
	}
	state.Progress = &pr
	if err := st.Save(ctx, *state); err != nil {
		return plan.Progress{}, err
	}
	return pr, nil
}

func progressOf(s store.State) plan.Progress {
	if s.Progress == nil {
		return plan.Progress{}
	}
	return *s.Progress
}

func printProgress(out io.Writer, p plan.Path, pr plan.Progress, minutes int, now time.Time) error {
	items := plan.Check(p, pr)
	est, err := plan.EstimateLeft(p, items, pr, minutes, now)
	if err != nil {
		return err
	}
	done := 0
	fmt.Fprintln(out)
	for _, it := range items {
		mark, note := "[ ]", ""
		switch {
		case it.Done:
			mark, note = "[x]", "  done "+it.DoneAt.Format("2 Jan")
			done++
		case it.Next:
			note = "  <- next"
		}
		fmt.Fprintf(out, "%s %d. %s  (%s)%s\n", mark, it.Number, it.Step.Title, duration(it.Step.Minutes), note)
	}
	fmt.Fprintf(out, "\n%d of %s done, %s of %s.\n", done, plural(len(items), "step"), duration(est.DoneMinutes), duration(est.DoneMinutes+est.LeftMinutes))
	if est.LeftMinutes == 0 {
		fmt.Fprintln(out, "Path complete.")
		return nil
	}
	fmt.Fprintf(out, "Left: %s.\n", duration(est.LeftMinutes))
	fmt.Fprintf(out, "Planned pace (%d of your %d min a day): %s, done by %s.\n",
		est.Planned.NewMinutesPerDay, minutes, plural(est.Planned.Days, "day"), est.Planned.Finish.Format("Mon 2 Jan 2006"))
	if est.ActualPerDay == 0 {
		fmt.Fprintln(out, "Your pace: not measured yet. Mark a step done with griot done.")
		return nil
	}
	fmt.Fprintf(out, "Your pace (%.0f min a day, last update %s): %s, done by %s.\n",
		est.ActualPerDay, daysAgo(est.DaysSinceUpdate), plural(est.ActualDays, "day"), est.ActualFinish.Format("Mon 2 Jan 2006"))
	return nil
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
