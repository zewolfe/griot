package coach

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/zewolfe/griot/internal/gap"
	"github.com/zewolfe/griot/internal/plan"
	"github.com/zewolfe/griot/internal/profile"
	"github.com/zewolfe/griot/internal/skillgraph"
)

// Static interviews with fixed questions and needs no model. It ignores the
// resume and any turns it did not ask itself.
type Static struct{}

type staticQuestion struct {
	text  string
	apply func(p *profile.Profile, answer string) error
}

func staticQuestions() []staticQuestion {
	return []staticQuestion{
		{"What field, stack or craft do you know best? (e.g. TypeScript backend, analog electronics)", func(p *profile.Profile, a string) error {
			p.Background = a
			return profile.CheckBackground(a)
		}},
		{"How many years of professional experience do you have? (a whole number)", func(p *profile.Profile, a string) error {
			n, err := strconv.Atoi(a)
			if err == nil && (n < 0 || n > profile.MaxYears) {
				err = fmt.Errorf("%d out of range 0-%d", n, profile.MaxYears)
			}
			p.YearsExperience = n
			return err
		}},
		{"List your skills with a level from 1 (heard of it) to 5 (could teach it), e.g. \"TypeScript:5, Docker:3\".", func(p *profile.Profile, a string) error {
			skills, err := parseSkills(a)
			p.Skills = skills
			return err
		}},
	}
}

// Next asks the first question without a usable answer, re-asking on bad
// input, and returns the profile once every answer parses.
func (Static) Next(_ context.Context, _ string, turns []profile.Turn) (profile.Step, error) {
	var p profile.Profile
	for _, q := range staticQuestions() {
		answer, ok := lastAnswer(turns, q.text)
		if !ok {
			return profile.Step{Question: q.text}, nil
		}
		if err := q.apply(&p, answer); err != nil {
			return profile.Step{Question: fmt.Sprintf("Could not use that answer (%v). %s", err, q.text)}, nil
		}
	}
	return profile.Step{Profile: &p}, nil
}

func lastAnswer(turns []profile.Turn, question string) (string, bool) {
	for i := len(turns) - 1; i >= 0; i-- {
		// Re-asked questions carry a prefix with the reason.
		if strings.HasSuffix(turns[i].Question, question) {
			return turns[i].Answer, true
		}
	}
	return "", false
}

// parseSkills reads "name:level, name:level".
func parseSkills(s string) ([]profile.Skill, error) {
	var skills []profile.Skill
	for item := range strings.SplitSeq(s, ",") {
		name, level, ok := strings.Cut(item, ":")
		if !ok {
			return nil, fmt.Errorf("%q: want name:level", item)
		}
		n, err := strconv.Atoi(strings.TrimSpace(level))
		if err != nil {
			return nil, fmt.Errorf("%q: level is not a number", item)
		}
		skills = append(skills, profile.Skill{Name: strings.TrimSpace(name), Level: n})
	}
	return skills, profile.CheckSkills(skills)
}

// knownLevel is the self-rating from which the offline analysis treats a
// skill as known: "used it on real work".
const knownLevel = 3

// Analyze proposes the goal and its ancestors from the skill graph, broad
// skills first, leaving out skills the learner rated knownLevel or higher.
// shortcut: names match the graph exactly (ignoring case), so "Go" does not match "Golang".
func (Static) Analyze(_ context.Context, in gap.Input) (gap.Analysis, error) {
	known := make(map[string]bool)
	for _, s := range in.Profile.Skills {
		if s.Level >= knownLevel {
			known[strings.ToLower(s.Name)] = true
		}
	}
	chain := append([]skillgraph.Skill{in.Goal}, in.Graph.Ancestors(in.Goal.ID)...)
	a := gap.Analysis{Offline: true}
	for i := len(chain) - 1; i >= 0; i-- {
		s := chain[i]
		if known[strings.ToLower(s.Name)] {
			continue
		}
		g := gap.Gap{SkillID: s.ID, Priority: len(a.Gaps) + 1, Weight: gap.MaxWeight, Reason: "Your goal."}
		if s.ID != in.Goal.ID {
			// Offline cannot judge how much an ancestor matters, so it gets the middle weight.
			g.Weight, g.Reason = 3, fmt.Sprintf("%s builds on it in the skill graph.", in.Goal.Name)
		}
		a.Gaps = append(a.Gaps, g)
	}
	return a, nil
}

// Generate makes one step per gap, in priority order, with the learning
// ladder as technique. A step requires earlier steps for its ancestors.
// shortcut: minutes are 30 per weight point, a rough guess; the model estimates per step.
func (Static) Generate(_ context.Context, in plan.Input) (plan.Path, error) {
	slugs := make(map[int]string, len(in.Gaps.Gaps))
	p := plan.Path{Offline: true}
	for _, g := range in.Gaps.Gaps {
		s, _ := in.Graph.Get(g.SkillID)
		step := plan.Step{
			Slug:    fmt.Sprintf("skill%d", s.ID),
			Title:   "Learn " + s.Name,
			SkillID: s.ID,
			Minutes: 30 * g.Weight,
			Why:     g.Reason,
			Techniques: []string{
				"Recall: write down what you already know before reading anything.",
				"Read: study one small worked example closely.",
				"Write: build one small thing that uses it.",
			},
			Pitfalls: []string{
				"Rereading instead of testing yourself from memory.",
				"Starting with a project too big for one session.",
			},
		}
		for _, a := range in.Graph.Ancestors(s.ID) {
			if slug, ok := slugs[a.ID]; ok {
				step.Requires = append(step.Requires, slug)
			}
		}
		slugs[s.ID] = step.Slug
		p.Steps = append(p.Steps, step)
	}
	return p, nil
}

// Coach is everything griot asks a model. Static implements it offline.
type Coach interface {
	profile.Interviewer
	gap.Analyzer
	plan.Generator
}

// Fallback uses Primary until a call fails, then Static for the rest of the
// session, calling OnFallback once so the UI can say so.
type Fallback struct {
	Primary    Coach
	Static     Coach
	OnFallback func(error)
	failed     bool
}

// Next implements profile.Interviewer.
func (f *Fallback) Next(ctx context.Context, resume string, turns []profile.Turn) (profile.Step, error) {
	return withFallback(ctx, f, func(c Coach) (profile.Step, error) { return c.Next(ctx, resume, turns) })
}

// Generate implements plan.Generator.
func (f *Fallback) Generate(ctx context.Context, in plan.Input) (plan.Path, error) {
	return withFallback(ctx, f, func(c Coach) (plan.Path, error) { return c.Generate(ctx, in) })
}

// Analyze implements gap.Analyzer.
func (f *Fallback) Analyze(ctx context.Context, in gap.Input) (gap.Analysis, error) {
	return withFallback(ctx, f, func(c Coach) (gap.Analysis, error) { return c.Analyze(ctx, in) })
}

func withFallback[T any](ctx context.Context, f *Fallback, call func(Coach) (T, error)) (T, error) {
	if !f.failed {
		v, err := call(f.Primary)
		if err == nil {
			return v, nil
		}
		// The learner cancelled; falling back would ignore them.
		if errors.Is(ctx.Err(), context.Canceled) {
			var zero T
			return zero, err
		}
		f.failed = true
		f.OnFallback(err)
	}
	return call(f.Static)
}
