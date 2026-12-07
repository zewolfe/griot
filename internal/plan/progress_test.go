package plan

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// progressPath has a, then b and c which both require a.
func progressPath(created time.Time) Path {
	return Path{CreatedAt: created, Steps: []Step{
		step("s.a", 9, 60), step("s.b", 9, 30, "s.a"), step("s.c", 113, 90, "s.a"),
	}}
}

func done(at time.Time, slugs ...string) Progress {
	pr := Progress{Done: map[string]time.Time{}, UpdatedAt: at}
	for _, s := range slugs {
		pr.Done[s] = at
	}
	return pr
}

func TestCheck(t *testing.T) {
	day := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		progress Progress
		wantDone []bool
		wantNext int // step number; 0 means none
	}{
		{name: "nothing done", wantDone: []bool{false, false, false}, wantNext: 1},
		{name: "first done", progress: done(day, "s.a"), wantDone: []bool{true, false, false}, wantNext: 2},
		{name: "skipped ahead", progress: done(day, "s.a", "s.b"), wantDone: []bool{true, true, false}, wantNext: 3},
		// b and c need a, so neither is next until a is done.
		{name: "done out of order", progress: done(day, "s.c"), wantDone: []bool{false, false, true}, wantNext: 1},
		{name: "all done", progress: done(day, "s.a", "s.b", "s.c"), wantDone: []bool{true, true, true}},
		{name: "slug from an old path ignored", progress: done(day, "old.step"), wantDone: []bool{false, false, false}, wantNext: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items := Check(progressPath(day), tt.progress)
			next := 0
			for i, it := range items {
				if it.Number != i+1 || it.Done != tt.wantDone[i] {
					t.Errorf("item %d = number %d, done %v; want %d, %v", i, it.Number, it.Done, i+1, tt.wantDone[i])
				}
				if it.Next {
					if next != 0 {
						t.Errorf("both %d and %d marked next", next, it.Number)
					}
					next = it.Number
				}
			}
			if next != tt.wantNext {
				t.Errorf("next = %d, want %d", next, tt.wantNext)
			}
		})
	}
}

func TestMarkDone(t *testing.T) {
	earlier := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	now := earlier.AddDate(0, 0, 2)
	tests := []struct {
		name        string
		progress    Progress
		refs        []string
		wantAdded   []string
		wantUpdated time.Time
		wantErr     string
	}{
		{name: "by number", refs: []string{"2"}, wantAdded: []string{"s.b"}, wantUpdated: now},
		{name: "by slug and number", refs: []string{"s.c", "1"}, wantAdded: []string{"s.c", "s.a"}, wantUpdated: now},
		{name: "same step twice", refs: []string{"1", "s.a"}, wantAdded: []string{"s.a"}, wantUpdated: now},
		{name: "already done keeps its date", progress: done(earlier, "s.a"), refs: []string{"1"}, wantUpdated: earlier},
		{name: "number zero", refs: []string{"0"}, wantErr: `no step "0"`},
		{name: "number past the end", refs: []string{"4"}, wantErr: "from 1 to 3"},
		{name: "unknown slug", refs: []string{"s.z"}, wantErr: `no step "s.z"`},
		{name: "one bad ref rejects all", refs: []string{"1", "nope"}, wantErr: `no step "nope"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := progressPath(earlier)
			before := len(tt.progress.Done)
			pr, added, err := MarkDone(Check(p, tt.progress), tt.progress, tt.refs, now)
			if len(tt.progress.Done) != before {
				t.Errorf("caller's progress changed")
			}
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("MarkDone() error = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("MarkDone() error = %v", err)
			}
			if !slices.Equal(added, tt.wantAdded) || !pr.UpdatedAt.Equal(tt.wantUpdated) {
				t.Errorf("added %v, updated %v; want %v, %v", added, pr.UpdatedAt, tt.wantAdded, tt.wantUpdated)
			}
			for slug, at := range tt.progress.Done {
				if !pr.Done[slug].Equal(at) {
					t.Errorf("%s done at %v, want kept at %v", slug, pr.Done[slug], at)
				}
			}
			for _, slug := range tt.wantAdded {
				if !pr.Done[slug].Equal(now) {
					t.Errorf("%s done at %v, want %v", slug, pr.Done[slug], now)
				}
			}
		})
	}
}

func TestEstimateLeft(t *testing.T) {
	created := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	at := func(days int) time.Time { return created.AddDate(0, 0, days) }
	tests := []struct {
		name       string
		progress   Progress
		now        time.Time
		wantDone   int
		wantLeft   int
		wantPlan   int // planned days at 20 min a day, 10 for new steps
		wantPace   float64
		wantDays   int
		wantFinish string
		wantStale  int
	}{
		{name: "nothing done", now: created, wantLeft: 180, wantPlan: 18},
		{
			name: "same day counts as one day", progress: done(created, "s.a"), now: created,
			wantDone: 60, wantLeft: 120, wantPlan: 12, wantPace: 60, wantDays: 2, wantFinish: "2026-12-08",
		},
		{
			name: "slower than planned", progress: done(at(11), "s.a"), now: at(11),
			wantDone: 60, wantLeft: 120, wantPlan: 12, wantPace: 5, wantDays: 24, wantFinish: "2027-01-10",
		},
		{
			// The pace stops at the last update; the dates start from now.
			name: "stale update", progress: done(at(2), "s.a"), now: at(9),
			wantDone: 60, wantLeft: 120, wantPlan: 12, wantPace: 20, wantDays: 6, wantFinish: "2026-12-21", wantStale: 7,
		},
		{
			name: "step from an earlier path does not count toward pace", progress: done(at(-3), "s.a"), now: created,
			wantDone: 60, wantLeft: 120, wantPlan: 12,
		},
		{
			name: "all done", progress: done(at(1), "s.a", "s.b", "s.c"), now: at(1),
			wantDone: 180, wantLeft: 0, wantPlan: 0, wantPace: 90,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := progressPath(created)
			est, err := EstimateLeft(p, Check(p, tt.progress), tt.progress, 20, tt.now)
			if err != nil {
				t.Fatalf("EstimateLeft() error = %v", err)
			}
			finish := ""
			if !est.ActualFinish.IsZero() {
				finish = est.ActualFinish.Format(time.DateOnly)
			}
			if est.DoneMinutes != tt.wantDone || est.LeftMinutes != tt.wantLeft || est.Planned.Days != tt.wantPlan ||
				est.ActualPerDay != tt.wantPace || est.ActualDays != tt.wantDays || finish != tt.wantFinish || est.DaysSinceUpdate != tt.wantStale {
				t.Errorf("EstimateLeft() = done %d, left %d, planned %d days, pace %v, %d days to %q, %d days stale; want %d, %d, %d, %v, %d, %q, %d",
					est.DoneMinutes, est.LeftMinutes, est.Planned.Days, est.ActualPerDay, est.ActualDays, finish, est.DaysSinceUpdate,
					tt.wantDone, tt.wantLeft, tt.wantPlan, tt.wantPace, tt.wantDays, tt.wantFinish, tt.wantStale)
			}
		})
	}
	t.Run("bad budget", func(t *testing.T) {
		if _, err := EstimateLeft(progressPath(created), nil, Progress{}, 1, created); err == nil {
			t.Error("EstimateLeft() with a 1-minute budget succeeded")
		}
	})
}

func TestCalendarDays(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skipf("no time zone data: %v", err)
	}
	tests := []struct {
		name string
		a, b time.Time
		want int
	}{
		{"same day", time.Date(2026, 12, 7, 0, 1, 0, 0, berlin), time.Date(2026, 12, 7, 23, 59, 0, 0, berlin), 0},
		{"late night to early morning", time.Date(2026, 12, 7, 23, 50, 0, 0, berlin), time.Date(2026, 12, 8, 0, 10, 0, 0, berlin), 1},
		{"across DST", time.Date(2026, 3, 28, 12, 0, 0, 0, berlin), time.Date(2026, 3, 30, 12, 0, 0, 0, berlin), 2},
		// 23:30 UTC is already the next day in Berlin, where a was recorded.
		{"b in another zone", time.Date(2026, 12, 7, 12, 0, 0, 0, berlin), time.Date(2026, 12, 7, 23, 30, 0, 0, time.UTC), 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := calendarDays(tt.a, tt.b); got != tt.want {
				t.Errorf("calendarDays() = %d, want %d", got, tt.want)
			}
		})
	}
}
