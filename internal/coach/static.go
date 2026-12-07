package coach

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/zewolfe/griot/internal/profile"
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
			return profile.CheckName(a)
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

// Fallback uses Primary until a call fails, then Static for the rest of the
// session, calling OnFallback once so the UI can say so.
type Fallback struct {
	Primary    profile.Interviewer
	Static     profile.Interviewer
	OnFallback func(error)
	failed     bool
}

// Next implements profile.Interviewer.
func (f *Fallback) Next(ctx context.Context, resume string, turns []profile.Turn) (profile.Step, error) {
	if !f.failed {
		step, err := f.Primary.Next(ctx, resume, turns)
		if err == nil {
			return step, nil
		}
		// The learner cancelled; falling back would ignore them.
		if errors.Is(ctx.Err(), context.Canceled) {
			return profile.Step{}, err
		}
		f.failed = true
		f.OnFallback(err)
	}
	return f.Static.Next(ctx, resume, turns)
}
