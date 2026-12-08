package cmd

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/zewolfe/griot/internal/plan"
	"github.com/zewolfe/griot/internal/skillgraph"
	"github.com/zewolfe/griot/internal/store"
	"github.com/zewolfe/griot/internal/tui"
)

// showPath opens the saved path in the path view, saves the steps the
// learner marked done or open, and prints the resulting progress.
func showPath(ctx context.Context, forms tui.Forms, out io.Writer, g *skillgraph.Graph, goal skillgraph.Skill,
	state *store.State, st *store.File, minutes int, now time.Time) error {
	p, pr := *state.Path, progressOf(*state)
	items := plan.Check(p, pr)
	number := make(map[string]int, len(items))
	for _, it := range items {
		number[it.Step.Slug] = it.Number
	}
	steps := make([]tui.Step, len(items))
	for i, it := range items {
		skill, _ := g.Get(it.Step.SkillID)
		requires := make([]int, len(it.Step.Requires))
		for j, r := range it.Step.Requires {
			requires[j] = number[r]
		}
		steps[i] = tui.Step{
			Key: it.Number, Title: it.Step.Title, Label: skill.Name, Minutes: it.Step.Minutes,
			Detail: stepDetail(it.Step, requires), Requires: requires, Done: it.Done,
		}
	}
	refresh := func(done []int) (int, string) {
		next, _, err := withDone(items, pr, done, now)
		if err != nil {
			return 0, err.Error()
		}
		v, err := newPathView(g, goal, p, next, minutes, now)
		if err != nil {
			return 0, err.Error()
		}
		return nextStep(v), footer(v)
	}

	done, saved, err := forms.ShowPath(ctx, "Path to "+goal.Name+"  (^ needed first, v builds on it)", steps, refresh)
	if err != nil {
		return err
	}
	if !saved {
		fmt.Fprintln(out, "Left without saving; your progress is unchanged.")
	} else if next, changed, err := withDone(items, pr, done, now); err != nil {
		return err
	} else if changed {
		state.Progress = &next
		if err := st.Save(ctx, *state); err != nil {
			return err
		}
	}
	v, err := newPathView(g, goal, p, progressOf(*state), minutes, now)
	if err != nil {
		return err
	}
	printProgress(out, v)
	return nil
}

// withDone marks exactly the steps numbered in done as done and the rest of
// the path open, keeping the dates of steps that stay done.
func withDone(items []plan.Item, pr plan.Progress, done []int, now time.Time) (plan.Progress, bool, error) {
	isDone := make(map[int]bool, len(done))
	for _, n := range done {
		isDone[n] = true
	}
	var mark, open []string
	for _, it := range items {
		if isDone[it.Number] {
			mark = append(mark, strconv.Itoa(it.Number))
		} else {
			open = append(open, strconv.Itoa(it.Number))
		}
	}
	pr, marked, err := plan.Mark(items, pr, mark, true, now)
	if err != nil {
		return plan.Progress{}, false, err
	}
	pr, opened, err := plan.Mark(items, pr, open, false, now)
	if err != nil {
		return plan.Progress{}, false, err
	}
	return pr, len(marked)+len(opened) > 0, nil
}

func stepDetail(s plan.Step, requires []int) string {
	lines := []string{
		"Why: " + s.Why,
		"Techniques: " + strings.Join(s.Techniques, " / "),
		"Pitfalls: " + strings.Join(s.Pitfalls, " / "),
	}
	if len(requires) > 0 {
		refs := make([]string, len(requires))
		for i, n := range requires {
			refs[i] = strconv.Itoa(n)
		}
		lines = append(lines, "Builds on: step "+strings.Join(refs, ", "))
	}
	return strings.Join(lines, "\n")
}

func nextStep(v pathView) int {
	for _, s := range v.Steps {
		if s.Next {
			return s.Number
		}
	}
	return 0
}

// footer sums up a view in one line: time left and both finish dates.
func footer(v pathView) string {
	if v.Complete {
		return "Path complete."
	}
	line := fmt.Sprintf("Left: %s · planned: %s, by %s", duration(v.LeftMinutes), plural(v.Planned.Days, "day"), longDate(v.Planned.Finish))
	if v.Actual != nil {
		line += fmt.Sprintf(" · your pace: %s, by %s", plural(v.Actual.Days, "day"), longDate(v.Actual.Finish))
	}
	return line
}
