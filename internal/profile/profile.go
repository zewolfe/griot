// Package profile holds the learner's background, experience, skills and
// levels, and runs the interview that builds them.
package profile

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// MaxQuestions is how many questions the model may ask before it must finish.
const MaxQuestions = 10

// maxTurns stops a looping interviewer, leaving room for the offline
// questions and re-asks after a model failure late in the interview.
const maxTurns = 2 * MaxQuestions

// Level bounds: 1 = heard of it, 3 = used it on real work, 5 = could teach it.
const (
	MinLevel = 1
	MaxLevel = 5
)

const (
	// MaxNameLen bounds a skill name.
	MaxNameLen = 64
	// MaxBackgroundLen bounds the background, a short description rather
	// than a name, such as "backend and platform engineering in Go".
	MaxBackgroundLen = 200
	// MaxYears bounds years of experience.
	MaxYears = 60
)

// Profile is what the learner already knows, in any field.
type Profile struct {
	// Background is the field, stack or craft the learner knows best; gap
	// analysis bridges from it. Free text, so it is not tied to software.
	Background      string  `json:"background"`
	YearsExperience int     `json:"years_experience"`
	Skills          []Skill `json:"skills"`
}

// Goal is what the learner wants to learn: a skill from the skill graph.
// shortcut: stack goals only; role and project goals come after the demo works.
type Goal struct {
	SkillID int `json:"skill_id"`
}

// Skill is one skill the learner rated.
type Skill struct {
	// shortcut: free-text name, not yet matched to skills.json; match it when gap analysis lands.
	Name  string `json:"name"`
	Level int    `json:"level"`
}

// Validate rejects profiles a coach or the state file could hand us malformed.
func (p Profile) Validate() error {
	if err := CheckBackground(p.Background); err != nil {
		return fmt.Errorf("background: %w", err)
	}
	if p.YearsExperience < 0 || p.YearsExperience > MaxYears {
		return fmt.Errorf("years of experience %d out of range 0-%d", p.YearsExperience, MaxYears)
	}
	return CheckSkills(p.Skills)
}

// CheckSkills rejects an empty list, bad names, out-of-range levels and duplicates.
func CheckSkills(skills []Skill) error {
	if len(skills) == 0 {
		return errors.New("no skills")
	}
	seen := make(map[string]bool, len(skills))
	for _, s := range skills {
		if err := CheckName(s.Name); err != nil {
			return fmt.Errorf("skill: %w", err)
		}
		if s.Level < MinLevel || s.Level > MaxLevel {
			return fmt.Errorf("skill %q: level %d out of range %d-%d", s.Name, s.Level, MinLevel, MaxLevel)
		}
		key := strings.ToLower(s.Name)
		if seen[key] {
			return fmt.Errorf("skill %q listed twice", s.Name)
		}
		seen[key] = true
	}
	return nil
}

// CheckName rejects empty, overlong or control-character names.
func CheckName(s string) error { return checkField(s, MaxNameLen) }

// CheckBackground rejects an empty, overlong or control-character background.
func CheckBackground(s string) error { return checkField(s, MaxBackgroundLen) }

func checkField(s string, maxLen int) error {
	if strings.TrimSpace(s) == "" {
		return errors.New("empty")
	}
	if len(s) > maxLen {
		return fmt.Errorf("longer than %d bytes", maxLen)
	}
	return CheckText(s)
}

// CheckText rejects control characters, which could drive the learner's terminal.
func CheckText(s string) error {
	if strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return errors.New("contains control characters")
	}
	return nil
}

// Turn is one answered interview question.
type Turn struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// Step is the interviewer's next move: a question, or the finished profile
// as the termination signal. Exactly one is set.
type Step struct {
	Question string
	Profile  *Profile
}

// Interviewer decides the next step from the resume and the turns so far.
type Interviewer interface {
	Next(ctx context.Context, resume string, turns []Turn) (Step, error)
}

// AskFunc shows a question to the learner and returns the answer.
type AskFunc func(ctx context.Context, question string) (string, error)

// Interview asks questions until the interviewer returns a profile.
func Interview(ctx context.Context, iv Interviewer, ask AskFunc, resume string) (Profile, error) {
	var turns []Turn
	for {
		step, err := iv.Next(ctx, resume, turns)
		if err != nil {
			return Profile{}, fmt.Errorf("next interview step: %w", err)
		}
		if step.Profile != nil {
			if err := step.Profile.Validate(); err != nil {
				return Profile{}, fmt.Errorf("invalid profile: %w", err)
			}
			return *step.Profile, nil
		}
		if len(turns) == maxTurns {
			return Profile{}, fmt.Errorf("interview not finished after %d questions", maxTurns)
		}
		answer, err := ask(ctx, step.Question)
		if err != nil {
			return Profile{}, fmt.Errorf("asking %q: %w", step.Question, err)
		}
		turns = append(turns, Turn{Question: step.Question, Answer: answer})
	}
}
