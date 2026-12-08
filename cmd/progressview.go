package cmd

import (
	"context"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"time"

	"github.com/zewolfe/griot/internal/plan"
	"github.com/zewolfe/griot/internal/skillgraph"
	"github.com/zewolfe/griot/internal/store"
	"github.com/zewolfe/griot/internal/tui"
)

// showProgress opens the progress screen. Space marks the next step done and
// u undoes the last change, both in memory; enter saves them.
func showProgress(ctx context.Context, forms tui.Forms, out io.Writer, g *skillgraph.Graph, goal skillgraph.Skill,
	state *store.State, st *store.File, minutes int, now time.Time) error {
	p, start := *state.Path, progressOf(*state)
	pr := start
	var history []plan.Progress // earlier states, so undo restores the pace dates too
	summary := func(status string) tui.Summary {
		v, err := newPathView(g, goal, p, pr, minutes, now)
		if err != nil {
			return tui.Summary{Title: "Progress to " + goal.Name, Status: err.Error()}
		}
		return toSummary(v, status)
	}
	act := func(a tui.Action) tui.Summary {
		if a == tui.Undo {
			if len(history) == 0 {
				return summary("Nothing to undo.")
			}
			pr, history = history[len(history)-1], history[:len(history)-1]
			return summary("Undone.")
		}
		items := plan.Check(p, pr)
		for _, it := range items {
			if !it.Next {
				continue
			}
			next, _, err := plan.Mark(items, pr, []string{strconv.Itoa(it.Number)}, true, now)
			if err != nil {
				return summary(err.Error())
			}
			history, pr = append(history, pr), next
			return summary(fmt.Sprintf("Step %d done: %s.", it.Number, it.Step.Title))
		}
		return summary("No step is next.")
	}

	saved, err := forms.ShowSummary(ctx, summary(""), act)
	if err != nil {
		return err
	}
	switch {
	case !saved:
		pr = start
		fmt.Fprintln(out, "Left without saving; your progress is unchanged.")
	case !reflect.DeepEqual(pr, start):
		state.Progress = &pr
		if err := st.Save(ctx, *state); err != nil {
			return err
		}
	}
	v, err := newPathView(g, goal, p, pr, minutes, now)
	if err != nil {
		return err
	}
	printProgress(out, v)
	return nil
}

// toSummary turns the path view into the progress screen's text and bars.
func toSummary(v pathView, status string) tui.Summary {
	total := v.DoneMinutes + v.LeftMinutes
	done := 0
	for _, s := range v.Steps {
		if s.Done {
			done++
		}
	}
	s := tui.Summary{
		Title:     "Progress to " + v.Goal,
		Done:      fraction(v.DoneMinutes, total),
		Plan:      fraction(v.ExpectedMinutes, total),
		DoneLabel: fmt.Sprintf("%s of %s, %d of %s", duration(v.DoneMinutes), duration(total), done, plural(len(v.Steps), "step")),
		PlanLabel: fmt.Sprintf("%s by today at the planned pace, %s", duration(v.ExpectedMinutes), aheadOrBehind(v.DoneMinutes-v.ExpectedMinutes)),
		Status:    status,
	}
	if v.Complete {
		s.Notes = append(s.Notes, "Path complete.")
	} else {
		s.Headers = []string{"", "Planned pace", "Your pace"}
		actual := []string{"not measured yet", "-", "-"}
		if v.Actual != nil {
			actual = []string{fmt.Sprintf("%.0f min", v.Actual.MinutesPerDay), plural(v.Actual.Days, "day"), longDate(v.Actual.Finish)}
		}
		s.Rows = [][]string{
			{"A day", fmt.Sprintf("%.0f of %d min", v.Planned.MinutesPerDay, v.DailyMinutes), actual[0]},
			{"Left", plural(v.Planned.Days, "day"), actual[1]},
			{"Done by", longDate(v.Planned.Finish), actual[2]},
		}
		if v.Actual != nil {
			s.Rows = append(s.Rows, []string{"Last update", "", daysAgo(v.Actual.DaysSinceUpdate)})
		}
	}
	for _, st := range v.Steps {
		if st.Next {
			s.Next = []string{fmt.Sprintf("%d. %s", st.Number, st.Title), fmt.Sprintf("%s, %s", st.Skill, duration(st.Minutes)), "Try: " + st.Techniques[0]}
		}
	}
	for _, l := range v.Lost {
		s.Notes = append(s.Notes, fmt.Sprintf("No longer in the path: %s, done %s (griot undone %s clears it)", l.Title, l.DoneAt.Format("2 Jan"), l.Slug))
	}
	return s
}

func fraction(part, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(part) / float64(total)
}

func aheadOrBehind(diff int) string {
	switch {
	case diff > 0:
		return duration(diff) + " ahead"
	case diff < 0:
		return duration(-diff) + " behind"
	}
	return "on plan"
}
