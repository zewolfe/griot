package plan

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"time"
)

// Progress records finished steps by slug, so it survives a rebuilt path
// for every step whose slug is kept.
type Progress struct {
	Done map[string]Done `json:"done,omitempty"`
	// UpdatedAt is when a step was last marked done; pace is measured up to it.
	UpdatedAt time.Time `json:"updated_at"`
}

// Done is when a step was finished. The title is kept so a step lost from
// a rebuilt path can still be named.
type Done struct {
	At    time.Time `json:"at"`
	Title string    `json:"title"`
	// Reviews are when the learner recalled the step again, oldest first.
	Reviews []time.Time `json:"reviews,omitempty"`
}

// UnmarshalJSON also reads the first format, a bare timestamp, so state
// files written before titles were kept still load.
func (d *Done) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		*d = Done{}
		return json.Unmarshal(data, &d.At)
	}
	type plain Done // drops this method, so the next line cannot recurse
	return json.Unmarshal(data, (*plain)(d))
}

// LostStep is a finished step that the current path no longer has.
type LostStep struct {
	Slug   string    `json:"slug"`
	Title  string    `json:"title"`
	DoneAt time.Time `json:"done_at"`
}

// Lost lists finished steps missing from the path, oldest first. They stay
// recorded, so they count as done again if a later path brings them back.
func Lost(p Path, pr Progress) []LostStep {
	inPath := make(map[string]bool, len(p.Steps))
	for _, s := range p.Steps {
		inPath[s.Slug] = true
	}
	var lost []LostStep
	for slug, d := range pr.Done {
		if !inPath[slug] {
			lost = append(lost, LostStep{Slug: slug, Title: d.Title, DoneAt: d.At})
		}
	}
	slices.SortFunc(lost, func(a, b LostStep) int {
		return cmp.Or(a.DoneAt.Compare(b.DoneAt), cmp.Compare(a.Slug, b.Slug))
	})
	return lost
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
		d, done := pr.Done[s.Slug]
		items[i] = Item{Number: i + 1, Step: s, Done: done, DoneAt: d.At}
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

// Mark sets the steps in refs, given by number or slug, to done at now or
// back to open. It returns the slugs that changed; a step already done
// keeps its date. Unmarking also takes the slug of a lost step.
func Mark(items []Item, pr Progress, refs []string, done bool, now time.Time) (Progress, []string, error) {
	bySlug := make(map[string]Step, len(items))
	for _, it := range items {
		bySlug[it.Step.Slug] = it.Step
	}
	var slugs []string
	for _, ref := range refs {
		// A number in range wins over a slug made only of digits.
		if n, err := strconv.Atoi(ref); err == nil && n >= 1 && n <= len(items) {
			slugs = append(slugs, items[n-1].Step.Slug)
			continue
		}
		_, inPath := bySlug[ref]
		_, lost := pr.Done[ref]
		if !inPath && (done || !lost) {
			return Progress{}, nil, fmt.Errorf("no step %q in the path: use a step number from 1 to %d or a slug", ref, len(items))
		}
		slugs = append(slugs, ref)
	}
	// Copy before writing, so the caller's Progress is untouched on error or reuse.
	next := Progress{Done: maps.Clone(pr.Done), UpdatedAt: pr.UpdatedAt}
	if next.Done == nil {
		next.Done = make(map[string]Done, len(slugs))
	}
	var changed []string
	for _, slug := range slugs {
		if _, isDone := next.Done[slug]; isDone == done {
			continue
		}
		if done {
			next.Done[slug] = Done{At: now, Title: bySlug[slug].Title}
		} else {
			delete(next.Done, slug)
		}
		changed = append(changed, slug)
	}
	if len(changed) > 0 {
		next.UpdatedAt = now
	}
	return next, changed, nil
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
	// ExpectedMinutes is how much of the path the planned pace would have
	// covered by now, counting the day the path was built as day one.
	ExpectedMinutes int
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
	sinceBuilt := CalendarDays(p.CreatedAt, now) + 1
	est.ExpectedMinutes = min(max(sinceBuilt, 0)*planned.NewMinutesPerDay, est.DoneMinutes+est.LeftMinutes)
	if pr.UpdatedAt.IsZero() || paced == 0 {
		return est, nil
	}
	est.DaysSinceUpdate = CalendarDays(pr.UpdatedAt, now)
	// Count both the first and the last day: a step done on day one is one day of work.
	est.ActualPerDay = float64(paced) / float64(CalendarDays(p.CreatedAt, pr.UpdatedAt)+1)
	if est.LeftMinutes > 0 {
		est.ActualDays = int(math.Ceil(float64(est.LeftMinutes) / est.ActualPerDay))
		est.ActualFinish = now.AddDate(0, 0, est.ActualDays-1)
	}
	return est, nil
}

// CalendarDays counts date changes from a to b in a's location, so a DST
// change or a late-night session does not skew the count.
func CalendarDays(a, b time.Time) int {
	b = b.In(a.Location())
	da := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC)
	db := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
	return int(db.Sub(da).Hours() / 24)
}
