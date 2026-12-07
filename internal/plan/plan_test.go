package plan

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/zewolfe/griot/internal/gap"
)

// testGaps covers skills 9 (React.js) and 113 (Next.js).
func testGaps() gap.Analysis {
	return gap.Analysis{Gaps: []gap.Gap{{SkillID: 9, Priority: 1}, {SkillID: 113, Priority: 2}}}
}

func step(slug string, skill, minutes int, requires ...string) Step {
	return Step{Slug: slug, Title: "t", SkillID: skill, Minutes: minutes, Why: "w",
		Techniques: []string{"a"}, Pitfalls: []string{"b"}, Requires: requires}
}

func validPath() Path {
	return Path{Steps: []Step{step("react.hooks", 9, 60), step("nextjs.app-router", 113, 90, "react.hooks")}}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		edit    func(p *Path)
		wantErr string
	}{
		{"valid", func(*Path) {}, ""},
		{"no steps", func(p *Path) { p.Steps = nil }, "0 steps"},
		{"too many steps", func(p *Path) {
			for len(p.Steps) <= MaxSteps {
				p.Steps = append(p.Steps, p.Steps[0])
			}
		}, "steps, want"},
		{"slug with path chars", func(p *Path) { p.Steps[0].Slug = "../etc" }, "slug must match"},
		{"slug uppercase", func(p *Path) { p.Steps[0].Slug = "React" }, "slug must match"},
		{"slug hyphen in first part", func(p *Path) { p.Steps[0].Slug = "next-js" }, "slug must match"},
		{"slug used twice", func(p *Path) { p.Steps[1].Slug = "react.hooks"; p.Steps[1].Requires = nil }, "slug used twice"},
		{"skill not a gap", func(p *Path) { p.Steps[0].SkillID = 7 }, "not one of the gaps"},
		{"gap without step", func(p *Path) { p.Steps[1].SkillID = 9 }, "no step for gap skill id 113"},
		{"minutes too low", func(p *Path) { p.Steps[0].Minutes = MinStepMinutes - 1 }, "minutes"},
		{"minutes too high", func(p *Path) { p.Steps[0].Minutes = MaxStepMinutes + 1 }, "minutes"},
		{"empty title", func(p *Path) { p.Steps[0].Title = "" }, "title: empty"},
		{"long why", func(p *Path) { p.Steps[0].Why = strings.Repeat("a", maxTextLen+1) }, "why: longer"},
		{"escape in title", func(p *Path) { p.Steps[0].Title = "x\x1b[2J" }, "control"},
		{"no techniques", func(p *Path) { p.Steps[0].Techniques = nil }, "techniques: 0 given"},
		{"too many pitfalls", func(p *Path) { p.Steps[0].Pitfalls = []string{"a", "b", "c", "d"} }, "pitfalls: 4 given"},
		{"empty pitfall", func(p *Path) { p.Steps[0].Pitfalls = []string{""} }, "pitfalls: empty"},
		{"requires later step", func(p *Path) { p.Steps[0].Requires = []string{"nextjs.app-router"} }, "not an earlier step"},
		{"requires itself", func(p *Path) { p.Steps[0].Requires = []string{"react.hooks"} }, "not an earlier step"},
		{"requires unknown step", func(p *Path) { p.Steps[1].Requires = []string{"vue.basics"} }, "not an earlier step"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := validPath()
			tt.edit(&p)
			err := p.Validate(testGaps())
			if tt.wantErr == "" && err != nil || tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Errorf("Validate() = %v, want error containing %q", err, tt.wantErr)
			}
		})
	}
}

type fakeGenerator struct {
	path Path
	err  error
}

func (f fakeGenerator) Generate(context.Context, Input) (Path, error) { return f.path, f.err }

func TestBuild(t *testing.T) {
	now := time.Date(2026, 12, 7, 8, 30, 0, 0, time.UTC)
	invalid := validPath()
	invalid.Steps[0].Slug = "Bad"
	tests := []struct {
		name    string
		gen     fakeGenerator
		wantErr string
	}{
		{name: "valid path is stamped", gen: fakeGenerator{path: validPath()}},
		{name: "generator fails", gen: fakeGenerator{err: errors.New("boom")}, wantErr: "boom"},
		{name: "invalid path rejected", gen: fakeGenerator{path: invalid}, wantErr: "invalid path"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := Build(t.Context(), tt.gen, Input{Gaps: testGaps()}, now)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Build() error = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || !p.CreatedAt.Equal(now) || len(p.Steps) != 2 {
				t.Errorf("Build() = %+v, %v; want 2 steps created at %v", p, err, now)
			}
		})
	}
}

func TestProject(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skipf("no time zone data: %v", err)
	}
	monday := time.Date(2026, 12, 7, 7, 0, 0, 0, berlin)
	tests := []struct {
		name       string
		minutes    []int // step minutes
		budget     int
		now        time.Time
		wantNew    int
		wantDays   int
		wantFinish string
		wantErr    string
	}{
		{name: "exact fit", minutes: []int{60, 90}, budget: 20, now: monday, wantNew: 10, wantDays: 15, wantFinish: "2026-12-21"},
		{name: "rounds up a partial day", minutes: []int{61}, budget: 20, now: monday, wantNew: 10, wantDays: 7, wantFinish: "2026-12-13"},
		{name: "fits today", minutes: []int{5}, budget: 20, now: monday, wantNew: 10, wantDays: 1, wantFinish: "2026-12-07"},
		{name: "odd budget gives new steps the larger half", minutes: []int{30}, budget: 15, now: monday, wantNew: 8, wantDays: 4, wantFinish: "2026-12-10"},
		{name: "minimum budget", minutes: []int{5}, budget: MinDailyMinutes, now: monday, wantNew: 1, wantDays: 5, wantFinish: "2026-12-11"},
		// 29 March 2026 has 23 hours in Berlin; the finish stays on the right calendar day.
		{name: "across DST", minutes: []int{30}, budget: 20, now: time.Date(2026, 3, 28, 23, 30, 0, 0, berlin), wantNew: 10, wantDays: 3, wantFinish: "2026-03-30"},
		{name: "budget too small", minutes: []int{5}, budget: MinDailyMinutes - 1, now: monday, wantErr: "out of range"},
		{name: "budget too large", minutes: []int{5}, budget: MaxDailyMinutes + 1, now: monday, wantErr: "out of range"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var p Path
			for _, m := range tt.minutes {
				p.Steps = append(p.Steps, Step{Minutes: m})
			}
			pr, err := Project(p, tt.budget, tt.now)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Project() error = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Project() error = %v", err)
			}
			if pr.NewMinutesPerDay != tt.wantNew || pr.Days != tt.wantDays || pr.Finish.Format(time.DateOnly) != tt.wantFinish {
				t.Errorf("Project() = %d new min/day, %d days, finish %s; want %d, %d, %s",
					pr.NewMinutesPerDay, pr.Days, pr.Finish.Format(time.DateOnly), tt.wantNew, tt.wantDays, tt.wantFinish)
			}
		})
	}
}
