// Package plan builds the learning path: the steps that close the gaps,
// why each comes where it does, and how long they take at a daily budget.
package plan

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/zewolfe/griot/internal/gap"
	"github.com/zewolfe/griot/internal/profile"
	"github.com/zewolfe/griot/internal/skillgraph"
)

const (
	// MaxSteps keeps a path reviewable and the model reply short enough to
	// arrive within one call's timeout.
	MaxSteps = 20
	// Step minutes bound one step's estimated learning time.
	MinStepMinutes, MaxStepMinutes = 5, 600
	// MaxTips bounds techniques and pitfalls per step.
	MaxTips = 3
	// Daily budget bounds, in minutes.
	MinDailyMinutes, MaxDailyMinutes = 2, 24 * 60
	maxTitle                         = 80
	maxTextLen                       = 200
)

// SlugPattern is the only shape a step key may take; progress is keyed by it.
const SlugPattern = `^[a-z0-9]+(\.[a-z0-9-]+)*$`

// slugPattern is compiled once; a Regexp is safe for concurrent use and never modified.
var slugPattern = regexp.MustCompile(SlugPattern)

// Step is one unit of the path, sized to fit a few short sessions.
type Step struct {
	// Slug never changes once persisted.
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	SkillID int    `json:"skill_id"`
	Minutes int    `json:"minutes"`
	// Why says what the step unlocks and why it comes at this point.
	Why        string   `json:"why"`
	Techniques []string `json:"techniques"`
	Pitfalls   []string `json:"pitfalls"`
	// Requires lists the slugs of earlier steps this one builds on.
	Requires []string `json:"requires,omitempty"`
}

// Path is the ordered list of steps and where it came from.
type Path struct {
	Steps         []Step    `json:"steps"`
	Offline       bool      `json:"offline,omitempty"`
	Model         string    `json:"model,omitempty"`
	PromptVersion int       `json:"prompt_version,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// Input is what a generator needs.
type Input struct {
	Graph   *skillgraph.Graph
	Profile profile.Profile
	Goal    skillgraph.Skill
	Gaps    gap.Analysis
}

// Generator proposes the steps that close the gaps.
type Generator interface {
	Generate(ctx context.Context, in Input) (Path, error)
}

// Build generates a path, validates it and stamps it with now.
func Build(ctx context.Context, gen Generator, in Input, now time.Time) (Path, error) {
	p, err := gen.Generate(ctx, in)
	if err != nil {
		return Path{}, fmt.Errorf("building path: %w", err)
	}
	if err := p.Validate(in.Gaps); err != nil {
		return Path{}, fmt.Errorf("invalid path: %w", err)
	}
	p.CreatedAt = now
	return p, nil
}

// Validate checks steps against the gaps: valid unique slugs, bounded text,
// prerequisites that come earlier, and at least one step per gap.
func (p Path) Validate(gaps gap.Analysis) error {
	if len(p.Steps) == 0 || len(p.Steps) > MaxSteps {
		return fmt.Errorf("%d steps, want 1-%d", len(p.Steps), MaxSteps)
	}
	inGaps := make(map[int]bool, len(gaps.Gaps))
	for _, g := range gaps.Gaps {
		inGaps[g.SkillID] = true
	}
	covered := make(map[int]bool, len(gaps.Gaps))
	earlier := make(map[string]bool, len(p.Steps))
	for _, s := range p.Steps {
		if err := s.validate(inGaps, earlier); err != nil {
			return fmt.Errorf("step %q: %w", s.Slug, err)
		}
		earlier[s.Slug] = true
		covered[s.SkillID] = true
	}
	for _, g := range gaps.Gaps {
		if !covered[g.SkillID] {
			return fmt.Errorf("no step for gap skill id %d", g.SkillID)
		}
	}
	return nil
}

func (s Step) validate(inGaps map[int]bool, earlier map[string]bool) error {
	switch {
	case !slugPattern.MatchString(s.Slug):
		return errors.New("slug must match " + slugPattern.String())
	case earlier[s.Slug]:
		return errors.New("slug used twice")
	case !inGaps[s.SkillID]:
		return fmt.Errorf("skill id %d is not one of the gaps", s.SkillID)
	case s.Minutes < MinStepMinutes || s.Minutes > MaxStepMinutes:
		return fmt.Errorf("minutes %d out of range %d-%d", s.Minutes, MinStepMinutes, MaxStepMinutes)
	}
	if err := checkText(s.Title, maxTitle); err != nil {
		return fmt.Errorf("title: %w", err)
	}
	if err := checkText(s.Why, maxTextLen); err != nil {
		return fmt.Errorf("why: %w", err)
	}
	if err := checkTips(s.Techniques); err != nil {
		return fmt.Errorf("techniques: %w", err)
	}
	if err := checkTips(s.Pitfalls); err != nil {
		return fmt.Errorf("pitfalls: %w", err)
	}
	for _, r := range s.Requires {
		if !earlier[r] {
			return fmt.Errorf("requires %q, which is not an earlier step", r)
		}
	}
	return nil
}

func checkTips(tips []string) error {
	if len(tips) == 0 || len(tips) > MaxTips {
		return fmt.Errorf("%d given, want 1-%d", len(tips), MaxTips)
	}
	for _, t := range tips {
		if err := checkText(t, maxTextLen); err != nil {
			return err
		}
	}
	return nil
}

func checkText(s string, maxLen int) error {
	if s == "" {
		return errors.New("empty")
	}
	if len(s) > maxLen {
		return fmt.Errorf("longer than %d bytes", maxLen)
	}
	return profile.CheckText(s)
}

// Projection is how long a path takes at a daily budget.
type Projection struct {
	TotalMinutes int
	// NewMinutesPerDay is the share of the budget left for new steps.
	NewMinutesPerDay int
	Days             int
	Finish           time.Time
}

// CheckBudget rejects daily budgets that cannot hold a review and a step.
func CheckBudget(dailyMinutes int) error {
	if dailyMinutes < MinDailyMinutes || dailyMinutes > MaxDailyMinutes {
		return fmt.Errorf("daily budget %d min out of range %d-%d", dailyMinutes, MinDailyMinutes, MaxDailyMinutes)
	}
	return nil
}

// Project spreads the path over daily sessions. Reviews may take half of
// each session, so only the other half is counted for new steps; the date
// is therefore an upper bound.
func Project(p Path, dailyMinutes int, now time.Time) (Projection, error) {
	if err := CheckBudget(dailyMinutes); err != nil {
		return Projection{}, err
	}
	pr := Projection{NewMinutesPerDay: dailyMinutes - dailyMinutes/2}
	for _, s := range p.Steps {
		pr.TotalMinutes += s.Minutes
	}
	pr.Days = (pr.TotalMinutes + pr.NewMinutesPerDay - 1) / pr.NewMinutesPerDay
	// The first session is today, so the last is Days-1 days on. AddDate
	// counts calendar days, so a DST change cannot shift the date.
	pr.Finish = now.AddDate(0, 0, pr.Days-1)
	return pr, nil
}
