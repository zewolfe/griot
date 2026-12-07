package plan

import (
	"fmt"
	"math"
	"strconv"
	"time"
)

// Progress records finished steps by slug, so it survives a rebuilt path
// for every step whose slug is kept.
type Progress struct {
	Done map[string]time.Time `json:"done,omitempty"`
	// UpdatedAt is when a step was last marked done; pace is measured up to it.
	UpdatedAt time.Time `json:"updated_at"`
}

// Item is one step of the path with its status.
type Item struct {
	Number int
	Step   Step
	Done   bool
	DoneAt time.Time
	// Next marks the first open step whose required steps are all done.
	Next bool
}

// Check lists the path's steps in order with what is done and what is next.
func Check(p Path, pr Progress) []Item {
	items := make([]Item, len(p.Steps))
	nextFound := false
	for i, s := range p.Steps {
		doneAt, done := pr.Done[s.Slug]
		items[i] = Item{Number: i + 1, Step: s, Done: done, DoneAt: doneAt}
		if !done && !nextFound && requiresDone(s, pr) {
			items[i].Next, nextFound = true, true
		}
	}
	return items
}

func requiresDone(s Step, pr Progress) bool {
	for _, r := range s.Requires {
		if _, ok := pr.Done[r]; !ok {
			return false
		}
	}
	return true
}

// MarkDone records the steps in refs, given by number or slug, as done at
// now. It returns the slugs newly done; a step already done keeps its date.
func MarkDone(items []Item, pr Progress, refs []string, now time.Time) (Progress, []string, error) {
	bySlug := make(map[string]Item, len(items))
	for _, it := range items {
		bySlug[it.Step.Slug] = it
	}
	var picked []Item
	for _, ref := range refs {
		// A number in range wins over a slug made only of digits.
		it, ok := bySlug[ref]
		if n, err := strconv.Atoi(ref); err == nil && n >= 1 && n <= len(items) {
			it, ok = items[n-1], true
		}
		if !ok {
			return Progress{}, nil, fmt.Errorf("no step %q in the path: use a step number from 1 to %d or a slug", ref, len(items))
		}
		picked = append(picked, it)
	}
	// Copy before writing, so the caller's Progress is untouched on error or reuse.
	next := Progress{Done: make(map[string]time.Time, len(pr.Done)+len(picked)), UpdatedAt: pr.UpdatedAt}
	for slug, at := range pr.Done {
		next.Done[slug] = at
	}
	var added []string
	for _, it := range picked {
		if _, done := next.Done[it.Step.Slug]; done {
			continue
		}
		next.Done[it.Step.Slug] = now
		added = append(added, it.Step.Slug)
	}
	if len(added) > 0 {
		next.UpdatedAt = now
	}
	return next, added, nil
}

// Estimate compares finishing at the planned pace with finishing at the
// pace the learner has actually kept.
type Estimate struct {
	DoneMinutes, LeftMinutes int
	// Planned is the remaining steps at the daily budget.
	Planned Projection
	// ActualPerDay is step minutes done per calendar day from the path's
	// creation to the last update; zero until a step is done after creation.
	ActualPerDay float64
	ActualDays   int
	ActualFinish time.Time
	// DaysSinceUpdate is how stale the actual pace is.
	DaysSinceUpdate int
}

// EstimateLeft re-estimates time to completion for the steps not done.
func EstimateLeft(p Path, items []Item, pr Progress, dailyMinutes int, now time.Time) (Estimate, error) {
	var est Estimate
	var left Path
	paced := 0 // minutes done since the path was created, the window pace is measured over
	for _, it := range items {
		if !it.Done {
			left.Steps = append(left.Steps, it.Step)
			est.LeftMinutes += it.Step.Minutes
			continue
		}
		est.DoneMinutes += it.Step.Minutes
		// Steps carried over from an earlier path were not done at this pace.
		if !it.DoneAt.Before(p.CreatedAt) {
			paced += it.Step.Minutes
		}
	}
	planned, err := Project(left, dailyMinutes, now)
	if err != nil {
		return Estimate{}, err
	}
	est.Planned = planned
	if pr.UpdatedAt.IsZero() || paced == 0 {
		return est, nil
	}
	est.DaysSinceUpdate = calendarDays(pr.UpdatedAt, now)
	// Count both the first and the last day: a step done on day one is one day of work.
	est.ActualPerDay = float64(paced) / float64(calendarDays(p.CreatedAt, pr.UpdatedAt)+1)
	if est.LeftMinutes > 0 {
		est.ActualDays = int(math.Ceil(float64(est.LeftMinutes) / est.ActualPerDay))
		est.ActualFinish = now.AddDate(0, 0, est.ActualDays-1)
	}
	return est, nil
}

// calendarDays counts date changes from a to b in a's location, so a DST
// change or a late-night session does not skew the count.
func calendarDays(a, b time.Time) int {
	b = b.In(a.Location())
	da := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC)
	db := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
	return int(db.Sub(da).Hours() / 24)
}
