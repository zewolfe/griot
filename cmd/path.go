package cmd

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/zewolfe/griot/internal/coach"
	"github.com/zewolfe/griot/internal/config"
	"github.com/zewolfe/griot/internal/plan"
	"github.com/zewolfe/griot/internal/skillgraph"
	"github.com/zewolfe/griot/internal/store"
	"github.com/zewolfe/griot/internal/tui"
)

func newPathCmd(cfg *config.Config, skills string) *cobra.Command {
	var flags viewFlags
	cmd := &cobra.Command{
		Use:   "path",
		Short: "Show the steps to your goal and how long they take",
		Long: `Show the steps that close your gaps: why each comes where it does, techniques, pitfalls,
minutes per step, total time and a finish date at your daily budget. Half of each session is
kept for reviews, so the date is an upper bound.
The first run builds the path from your saved gaps and saves it; later runs show the saved path.
Run griot gap again to rebuild it. Offline, each gap becomes one step with generic techniques.
With --json, prints the same path and progress document as griot progress --json; notices
about the model go to stderr.
On a terminal the path opens in a view: each step with its time as a bar, ^ marking the steps
the selected one builds on and v the steps that build on it, its details below and the finish
dates at the bottom. Space marks a step done or open, enter saves, esc leaves without saving.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := plan.CheckBudget(flags.minutes); err != nil {
				return err
			}
			ctx, out := cmd.Context(), cmd.OutOrStdout()
			// Notices go to stderr in JSON mode, so stdout stays one JSON document.
			notices := out
			if flags.json {
				notices = cmd.ErrOrStderr()
			}
			g, err := skillgraph.Parse([]byte(skills))
			if err != nil {
				return err
			}
			st := store.NewFile(cfg.StateFile)
			state, err := st.Load(ctx)
			if err != nil {
				return err
			}
			if state.Profile == nil || state.Goal == nil || state.Gaps == nil {
				return errors.New("no gap analysis yet: run griot profile, griot goal set and griot gap first")
			}
			goal, ok := g.Get(state.Goal.SkillID)
			if !ok {
				return fmt.Errorf("goal skill id %d is not in the skill graph: set a new goal", state.Goal.SkillID)
			}
			// Edges own the wall clock; the core only receives it.
			now := time.Now()
			// The path covers only the gaps the learner kept in it.
			inPath := state.Gaps.InPath()
			if len(inPath.Gaps) == 0 {
				if flags.json { // an empty, complete path
					v, err := newPathView(g, goal, plan.Path{}, progressOf(state), flags.minutes, now)
					if err != nil {
						return err
					}
					return writeJSON(out, v)
				}
				if len(state.Gaps.Gaps) == 0 {
					fmt.Fprintf(out, "No gaps, so no path: you already cover %s.\n", goal.Name)
				} else {
					fmt.Fprintln(out, "No gaps are in your path: griot gap edit puts them back.")
				}
				return nil
			}
			if state.Path == nil {
				in := plan.Input{Graph: g, Profile: *state.Profile, Goal: goal, Gaps: inPath}
				// A spinner would draw over JSON on stdout, so JSON mode gets none.
				// Choose before building: building a coach can print a notice.
				var c coach.Coach
				if flags.json {
					c = newCoach(*cfg, notices)
				} else {
					c = coachFor(cmd, *cfg, out)
				}
				p, err := plan.Build(ctx, c, in, now)
				if err != nil {
					return cancelled(err)
				}
				state.Path = &p
				if err := st.Save(ctx, state); err != nil {
					return err
				}
			} else if err := state.Path.Validate(inPath); err != nil {
				return fmt.Errorf("saved path is invalid (%w): run griot gap to rebuild it", err)
			}
			if flags.json {
				v, err := newPathView(g, goal, *state.Path, progressOf(state), flags.minutes, now)
				if err != nil {
					return err
				}
				return writeJSON(out, v)
			}
			if forms, ok := terminalForms(cmd); ok {
				err := showPath(ctx, forms, out, g, goal, &state, st, flags.minutes, now)
				if errors.Is(err, tui.ErrCancelled) {
					return errors.New("cancelled: your progress is unchanged")
				}
				return err
			}
			pr, err := plan.Project(*state.Path, flags.minutes, now)
			if err != nil {
				return err
			}
			printPath(out, g, goal, *state.Path, pr, flags.minutes)
			printLost(out, plan.Lost(*state.Path, progressOf(state)))
			return nil
		},
	}
	flags.register(cmd)
	return cmd
}

func printPath(out io.Writer, g *skillgraph.Graph, goal skillgraph.Skill, p plan.Path, pr plan.Projection, minutes int) {
	source := "offline"
	if !p.Offline {
		source = "by " + p.Model
	}
	fmt.Fprintf(out, "\nPath to %s, %s (built %s, %s):\n", goal.Name, plural(len(p.Steps), "step"), source, p.CreatedAt.Format("2 Jan 2006"))
	number := make(map[string]int, len(p.Steps))
	for i, s := range p.Steps {
		number[s.Slug] = i + 1
		skill, _ := g.Get(s.SkillID)
		fmt.Fprintf(out, "\n%d. %s  [%s, %s]\n", i+1, s.Title, skill.Name, duration(s.Minutes))
		fmt.Fprintf(out, "   Why: %s\n", s.Why)
		fmt.Fprintf(out, "   Techniques: %s\n", strings.Join(s.Techniques, " / "))
		fmt.Fprintf(out, "   Pitfalls: %s\n", strings.Join(s.Pitfalls, " / "))
		if len(s.Requires) > 0 {
			nums := make([]int, len(s.Requires))
			for j, r := range s.Requires {
				nums[j] = number[r]
			}
			slices.Sort(nums)
			refs := make([]string, len(nums))
			for j, n := range nums {
				refs[j] = strconv.Itoa(n)
			}
			fmt.Fprintf(out, "   Builds on: step %s\n", strings.Join(refs, ", "))
		}
	}
	fmt.Fprintf(out, "\nTotal: %s. At %d min a day (%d for new steps, the rest for reviews): %s, done by %s.\n",
		duration(pr.TotalMinutes), minutes, pr.NewMinutesPerDay, plural(pr.Days, "day"), pr.Finish.Format("Mon 2 Jan 2006"))
}

// plural formats a count with its noun, adding "s" unless the count is 1.
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// duration formats minutes as "45 min" or "5 h 30 min".
func duration(minutes int) string {
	h, m := minutes/60, minutes%60
	switch {
	case h == 0:
		return fmt.Sprintf("%d min", m)
	case m == 0:
		return fmt.Sprintf("%d h", h)
	}
	return fmt.Sprintf("%d h %d min", h, m)
}
