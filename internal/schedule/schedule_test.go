package schedule

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zewolfe/griot/internal/plan"
)

var day0 = time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)

func days(n int) time.Time { return day0.AddDate(0, 0, n) }

// fourSteps is a path of four 60-minute steps, 1 to 4.
func fourSteps() plan.Path {
	var p plan.Path
	for _, slug := range []string{"s.a", "s.b", "s.c", "s.d"} {
		p.Steps = append(p.Steps, plan.Step{Slug: slug, Title: "Title " + slug, Minutes: 60, Pitfalls: []string{"p"}, Techniques: []string{"t"}})
	}
	return p
}

// progress marks steps done on the given days, with optional reviews.
func progress(done map[string]plan.Done) plan.Progress { return plan.Progress{Done: done} }

func TestDue(t *testing.T) {
	tests := []struct {
		name   string
		done   plan.Done
		want   time.Time
		wantOK bool
	}{
		{"first review a day after done", plan.Done{At: day0}, days(1), true},
		{"then three days after that review", plan.Done{At: day0, Reviews: []time.Time{days(1)}}, days(4), true},
		{"a late review restarts the wait", plan.Done{At: day0, Reviews: []time.Time{days(5)}}, days(8), true},
		{"fourth wait is 14 days", plan.Done{At: day0, Reviews: []time.Time{days(1), days(4), days(11)}}, days(25), true},
		{"retained after four reviews", plan.Done{At: day0, Reviews: []time.Time{days(1), days(4), days(11), days(25)}}, time.Time{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Due(tt.done)
			if ok != tt.wantOK || !got.Equal(tt.want) {
				t.Errorf("Due() = %v, %v; want %v, %v", got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestPlan(t *testing.T) {
	tests := []struct {
		name        string
		done        map[string]plan.Done
		budget      int
		now         time.Time
		wantReviews []int // step numbers, in order
		wantLater   []int
		wantNext    int // 0 means none
		wantNew     int
		wantErr     string
	}{
		{name: "nothing done", budget: 20, now: day0, wantNext: 1, wantNew: 20},
		{name: "done today, nothing due yet", done: map[string]plan.Done{"s.a": {At: day0}}, budget: 20, now: day0, wantNext: 2, wantNew: 20},
		{
			name:   "most overdue first, ties in path order",
			done:   map[string]plan.Done{"s.a": {At: days(-1)}, "s.b": {At: days(-3)}, "s.c": {At: days(-1)}},
			budget: 20, now: day0, wantReviews: []int{2, 1, 3}, wantNext: 4, wantNew: 11,
		},
		{
			name:   "overflow moves to the next session",
			done:   map[string]plan.Done{"s.a": {At: days(-2)}, "s.b": {At: days(-3)}, "s.c": {At: days(-1)}},
			budget: 12, now: day0, wantReviews: []int{2, 1}, wantLater: []int{3}, wantNext: 4, wantNew: 6,
		},
		{
			name:   "budget too small for a review",
			done:   map[string]plan.Done{"s.a": {At: days(-1)}},
			budget: 5, now: day0, wantLater: []int{1}, wantNext: 2, wantNew: 5,
		},
		{
			name: "retained and not yet due are left out",
			done: map[string]plan.Done{
				"s.a": {At: days(-40), Reviews: []time.Time{days(-39), days(-36), days(-29), days(-15)}},
				"s.b": {At: days(-1), Reviews: []time.Time{day0}},
			},
			budget: 20, now: day0, wantNext: 3, wantNew: 20,
		},
		{
			name:   "path complete: reviews only",
			done:   map[string]plan.Done{"s.a": {At: days(-1)}, "s.b": {At: days(-1)}, "s.c": {At: day0}, "s.d": {At: day0}},
			budget: 20, now: day0, wantReviews: []int{1, 2},
		},
		{name: "bad budget", budget: 1, now: day0, wantErr: "out of range"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, pr := fourSteps(), progress(tt.done)
			s, err := Plan(plan.Check(p, pr), pr, tt.budget, tt.now)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Plan() error = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			numbers := func(rs []Review) []int {
				var out []int
				for _, r := range rs {
					out = append(out, r.Number)
				}
				return out
			}
			next := 0
			if s.Next != nil {
				next = s.Next.Number
			}
			if !slices.Equal(numbers(s.Reviews), tt.wantReviews) || !slices.Equal(numbers(s.Later), tt.wantLater) || next != tt.wantNext || s.NewMinutes != tt.wantNew {
				t.Errorf("Plan() = reviews %v, later %v, next %d with %d min; want %v, %v, %d with %d min",
					numbers(s.Reviews), numbers(s.Later), next, s.NewMinutes, tt.wantReviews, tt.wantLater, tt.wantNext, tt.wantNew)
			}
		})
	}
}

// TestPlanNeverExceedsBudget packs many overdue reviews at every budget.
func TestPlanNeverExceedsBudget(t *testing.T) {
	p := fourSteps()
	pr := progress(map[string]plan.Done{"s.a": {At: days(-9)}, "s.b": {At: days(-5)}, "s.c": {At: days(-2)}})
	for budget := plan.MinDailyMinutes; budget <= 90; budget++ {
		s, err := Plan(plan.Check(p, pr), pr, budget, day0)
		if err != nil {
			t.Fatal(err)
		}
		if s.ReviewTime() > budget/2 || s.ReviewTime()+s.NewMinutes > budget || len(s.Reviews)+len(s.Later) != 3 {
			t.Fatalf("budget %d: %d review min, %d new min, %d+%d reviews", budget, s.ReviewTime(), s.NewMinutes, len(s.Reviews), len(s.Later))
		}
	}
}

func TestPlanAcrossDST(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skipf("no time zone data: %v", err)
	}
	// Done late on 28 March; the clocks change that night, and the review is due on the 29th.
	done := time.Date(2026, 3, 28, 23, 30, 0, 0, berlin)
	pr := progress(map[string]plan.Done{"s.a": {At: done}})
	s, err := Plan(plan.Check(fourSteps(), pr), pr, 20, time.Date(2026, 3, 29, 8, 0, 0, 0, berlin))
	if err != nil || len(s.Reviews) != 1 || s.Reviews[0].OverdueDays != 0 {
		t.Errorf("Plan() = %+v, %v; want step 1 due today", s.Reviews, err)
	}
}

func TestReviewed(t *testing.T) {
	// One review, with room for a second: appending in place would write into it.
	history := make([]time.Time, 1, 2)
	history[0] = days(-3) // due again three days later: today
	pr := progress(map[string]plan.Done{
		"s.a": {At: days(-4), Reviews: history},
		"s.b": {At: day0},
		"s.c": {At: days(-40), Reviews: []time.Time{days(-39), days(-36), days(-29), days(-15)}},
	})
	tests := []struct {
		name    string
		refs    []string
		want    []string
		wantErr string
	}{
		{name: "due by number", refs: []string{"1"}, want: []string{"s.a"}},
		{name: "due by slug", refs: []string{"s.a"}, want: []string{"s.a"}},
		{name: "not due yet", refs: []string{"2"}, wantErr: "step 2 is not due until Wed 2 Dec"},
		{name: "retained", refs: []string{"3"}, wantErr: "step 3 is retained"},
		{name: "not done", refs: []string{"4"}, wantErr: "step 4 is not done yet"},
		{name: "unknown", refs: []string{"9"}, wantErr: `no step "9"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, recorded, err := Reviewed(plan.Check(fourSteps(), pr), pr, tt.refs, day0)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Reviewed() error = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || !slices.Equal(recorded, tt.want) {
				t.Fatalf("Reviewed() = %v, %v; want %v", recorded, err, tt.want)
			}
			if r := got.Done["s.a"].Reviews; len(r) != 2 || !r[1].Equal(day0) {
				t.Errorf("reviews = %v, want the old one and today", r)
			}
			if len(pr.Done["s.a"].Reviews) != 1 || !history[:2][1].IsZero() {
				t.Errorf("caller's history changed: %v", history[:2])
			}
		})
	}
}
