package cmd

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/zewolfe/griot/internal/config"
	"github.com/zewolfe/griot/internal/plan"
	"github.com/zewolfe/griot/internal/schedule"
)

const nowHelp = `pretend today is another day: +2d, or a date such as 2026-12-10`

func newTodayCmd(cfg *config.Config, skills string) *cobra.Command {
	var (
		minutes int
		nowFlag string
	)
	cmd := &cobra.Command{
		Use:   "today",
		Short: "Plan today's session: due reviews, then the next step",
		Long: fmt.Sprintf(`Plan a session that fits --minutes. Finished steps come back for a %d-minute recall review
1, 3, 7 and 14 days after they were done, then after each review; after four they are retained.
Due reviews take at most half the session, most overdue first, so a session under 6 minutes
has no room for one. Reviews that do not fit move to the next session, so a missed day never
doubles a session. The rest of the time goes to the next step. Record reviews with griot
reviewed and steps with griot done.`, schedule.ReviewMinutes),
		Example: "  griot today --minutes 20\n  griot today --minutes 20 --now +2d",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			now, err := parseNow(nowFlag, time.Now())
			if err != nil {
				return err
			}
			_, _, state, _, err := loadPath(cmd.Context(), cfg, skills)
			if err != nil {
				return err
			}
			pr := progressOf(state)
			s, err := schedule.Plan(plan.Check(*state.Path, pr), pr, minutes, now)
			if err != nil {
				return err
			}
			printSession(cmd.OutOrStdout(), s, now)
			return nil
		},
	}
	cmd.Flags().IntVar(&minutes, "minutes", 20, "minutes you have today")
	cmd.Flags().StringVar(&nowFlag, "now", "", nowHelp)
	return cmd
}

func newReviewedCmd(cfg *config.Config, skills string) *cobra.Command {
	var nowFlag string
	cmd := &cobra.Command{
		Use:     "reviewed <step>...",
		Short:   "Record that you reviewed finished steps",
		Long:    "Record a recall review of finished, due steps, by number or slug, and say when each is next due.",
		Example: "  griot reviewed 1 2",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			now, err := parseNow(nowFlag, time.Now())
			if err != nil {
				return err
			}
			ctx, out := cmd.Context(), cmd.OutOrStdout()
			_, _, state, st, err := loadPath(ctx, cfg, skills)
			if err != nil {
				return err
			}
			items := plan.Check(*state.Path, progressOf(state))
			pr, recorded, err := schedule.Reviewed(items, progressOf(state), args, now)
			if err != nil {
				return err
			}
			state.Progress = &pr
			if err := st.Save(ctx, state); err != nil {
				return err
			}
			for _, slug := range recorded {
				next := "retained: no more reviews"
				if at, ok := schedule.Due(pr.Done[slug]); ok {
					next = "next review " + at.Format("Mon 2 Jan")
				}
				fmt.Fprintf(out, "Reviewed %s; %s.\n", pr.Done[slug].Title, next)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&nowFlag, "now", "", nowHelp)
	return cmd
}

// parseNow reads --now: empty for the real time, +Nd for N days on, or a
// date, which keeps the real time of day so reviews stay in order.
func parseNow(s string, real time.Time) (time.Time, error) {
	if s == "" {
		return real, nil
	}
	if days, ok := strings.CutSuffix(strings.TrimPrefix(s, "+"), "d"); ok && strings.HasPrefix(s, "+") {
		n, err := strconv.Atoi(days)
		if err != nil || n < 0 || n > 366 {
			return time.Time{}, fmt.Errorf("--now %q: want +Nd with N from 0 to 366", s)
		}
		return real.AddDate(0, 0, n), nil
	}
	d, err := time.ParseInLocation(time.DateOnly, s, real.Location())
	if err != nil {
		return time.Time{}, fmt.Errorf("--now %q: want +2d or a date such as 2026-12-10", s)
	}
	return time.Date(d.Year(), d.Month(), d.Day(), real.Hour(), real.Minute(), real.Second(), 0, real.Location()), nil
}

func printSession(out io.Writer, s schedule.Session, now time.Time) {
	fmt.Fprintf(out, "\nToday, %s: %d min.\n", now.Format("Mon 2 Jan 2006"), s.Budget)
	if len(s.Reviews) > 0 {
		fmt.Fprintf(out, "\nReviews, %d min (at most half the session):\n", s.ReviewTime())
		for _, r := range s.Reviews {
			fmt.Fprintf(out, "  %d. %s  %d min, %s\n", r.Number, r.Step.Title, schedule.ReviewMinutes, overdue(r.OverdueDays))
			fmt.Fprintf(out, "     Recall it without notes, then check this pitfall: %s\n", r.Step.Pitfalls[0])
		}
	}
	if n := len(s.Later); n > 0 {
		fmt.Fprintf(out, "\nNot today: %s, moved to the next session.\n", plural(n, "due review"))
	}
	switch {
	case s.Next != nil:
		st := s.Next.Step
		fmt.Fprintf(out, "\nNext step, %d min:\n  %d. %s  (%s in all)\n     Try: %s\n", s.NewMinutes, s.Next.Number, st.Title, duration(st.Minutes), st.Techniques[0])
	case len(s.Reviews) == 0:
		fmt.Fprintln(out, "\nNothing to do today: the path is complete and no reviews are due.")
	default:
		fmt.Fprintln(out, "\nThe path is complete, so today is reviews only.")
	}
	fmt.Fprintln(out, "\nWhen you finish: griot reviewed <step> records a review; griot done <step> marks a step done.")
}

func overdue(days int) string {
	if days == 0 {
		return "due today"
	}
	return plural(days, "day") + " overdue"
}
