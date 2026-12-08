// Package schedule spaces reviews of finished steps and packs a day's
// session into a minute budget. Time is passed in; nothing here reads a clock.
package schedule

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/zewolfe/griot/internal/plan"
)

// ReviewMinutes is the length of one recall review of a finished step.
const ReviewMinutes = 3

// spacing is the days to wait before each review: after the step is done,
// then after each review. A step reviewed this many times is retained.
// It spans about four weeks, the horizon of a short learning path.
func spacing() []int { return []int{1, 3, 7, 14} }

// Due returns when a finished step is next due for review, counting from the
// last time it was recalled, and false once it is retained. A late review
// restarts the wait from the day it happened, so a missed day stretches the
// gap instead of piling up reviews.
func Due(d plan.Done) (time.Time, bool) {
	gaps := spacing()
	if len(d.Reviews) >= len(gaps) {
		return time.Time{}, false
	}
	last := d.At
	if n := len(d.Reviews); n > 0 {
		last = d.Reviews[n-1]
	}
	return last.AddDate(0, 0, gaps[len(d.Reviews)]), true
}

// Review is a finished step that is due for review today.
type Review struct {
	Number      int
	Step        plan.Step
	OverdueDays int
}

// Session is one day's plan. Its minutes never exceed the budget.
type Session struct {
	Budget int
	// Reviews fit in half the budget, most overdue first.
	Reviews []Review
	// Later are due reviews that did not fit; they roll forward.
	Later []Review
	// Next is the step to work on with the rest; nil when none is next.
	Next       *plan.Item
	NewMinutes int
}

// ReviewTime is the minutes the session spends on reviews.
func (s Session) ReviewTime() int { return len(s.Reviews) * ReviewMinutes }

// Plan packs today's session: due reviews in at most half the budget, then
// the next step with the rest.
func Plan(items []plan.Item, pr plan.Progress, budget int, now time.Time) (Session, error) {
	if err := plan.CheckBudget(budget); err != nil {
		return Session{}, err
	}
	var due []Review
	s := Session{Budget: budget}
	for _, it := range items {
		if it.Next {
			s.Next = &it
		}
		at, ok := Due(pr.Done[it.Step.Slug])
		if !it.Done || !ok || plan.CalendarDays(at, now) < 0 {
			continue
		}
		due = append(due, Review{Number: it.Number, Step: it.Step, OverdueDays: plan.CalendarDays(at, now)})
	}
	slices.SortStableFunc(due, func(a, b Review) int { return cmp.Compare(b.OverdueDays, a.OverdueDays) })
	fit := min(len(due), (budget/2)/ReviewMinutes)
	s.Reviews, s.Later = due[:fit], due[fit:]
	if s.Next != nil {
		s.NewMinutes = budget - s.ReviewTime()
	}
	return s, nil
}

// Reviewed records a review today of the steps in refs, by number or slug.
// Only finished steps that are due can be reviewed; it returns the slugs
// recorded and leaves pr untouched.
func Reviewed(items []plan.Item, pr plan.Progress, refs []string, now time.Time) (plan.Progress, []string, error) {
	next := plan.Progress{Done: maps.Clone(pr.Done), UpdatedAt: pr.UpdatedAt}
	var recorded []string
	for _, ref := range refs {
		it, ok := find(items, ref)
		if !ok {
			return plan.Progress{}, nil, fmt.Errorf("no step %q in the path: use a step number from 1 to %d or a slug", ref, len(items))
		}
		d, done := next.Done[it.Step.Slug]
		if !done {
			return plan.Progress{}, nil, fmt.Errorf("step %d is not done yet, so there is nothing to review", it.Number)
		}
		at, ok := Due(d)
		if !ok {
			return plan.Progress{}, nil, fmt.Errorf("step %d is retained; it needs no more reviews", it.Number)
		}
		if plan.CalendarDays(at, now) < 0 {
			return plan.Progress{}, nil, fmt.Errorf("step %d is not due until %s", it.Number, at.Format("Mon 2 Jan"))
		}
		// Copy the slice, so appending never writes into the caller's history.
		d.Reviews = append(slices.Clone(d.Reviews), now)
		next.Done[it.Step.Slug] = d
		recorded = append(recorded, it.Step.Slug)
	}
	return next, recorded, nil
}

func find(items []plan.Item, ref string) (plan.Item, bool) {
	if n, err := strconv.Atoi(ref); err == nil && n >= 1 && n <= len(items) {
		return items[n-1], true
	}
	for _, it := range items {
		if it.Step.Slug == ref {
			return it, true
		}
	}
	return plan.Item{}, false
}
