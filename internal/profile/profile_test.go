package profile

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func valid() Profile {
	return Profile{Background: "TypeScript", YearsExperience: 8, Skills: []Skill{{"TypeScript", 5}, {"Docker", 3}}}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		edit    func(p *Profile)
		wantErr string
	}{
		{"valid", func(*Profile) {}, ""},
		{"empty background", func(p *Profile) { p.Background = " " }, "background"},
		{"long background", func(p *Profile) { p.Background = strings.Repeat("a", MaxBackgroundLen+1) }, "background: longer than 200 bytes"},
		// A real-looking background that the old 64-byte limit rejected in a live interview.
		{"descriptive background", func(p *Profile) {
			p.Background = "Backend and platform engineering, mostly Go and Kubernetes, with some Java and TypeScript/React"
		}, ""},
		{"long skill name", func(p *Profile) { p.Skills[0].Name = strings.Repeat("a", MaxNameLen+1) }, "skill: longer than 64 bytes"},
		{"terminal escape", func(p *Profile) { p.Skills[0].Name = "Go\x1b[2J" }, "control"},
		{"negative years", func(p *Profile) { p.YearsExperience = -1 }, "years"},
		{"too many years", func(p *Profile) { p.YearsExperience = MaxYears + 1 }, "years"},
		{"no skills", func(p *Profile) { p.Skills = nil }, "no skills"},
		{"level too low", func(p *Profile) { p.Skills[0].Level = 0 }, "level"},
		{"level too high", func(p *Profile) { p.Skills[0].Level = 6 }, "level"},
		{"duplicate ignoring case", func(p *Profile) { p.Skills[1].Name = "typescript" }, "twice"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := valid()
			tt.edit(&p)
			err := p.Validate()
			if tt.wantErr == "" && err != nil || tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Errorf("Validate() = %v, want error containing %q", err, tt.wantErr)
			}
		})
	}
}

// script replays steps in order and records the turns it was given.
type script struct {
	steps []Step
	err   error
	seen  [][]Turn
}

func (s *script) Next(_ context.Context, _ string, turns []Turn) (Step, error) {
	s.seen = append(s.seen, turns)
	if s.err != nil {
		return Step{}, s.err
	}
	if len(s.steps) == 0 {
		return Step{Question: "again?"}, nil
	}
	step := s.steps[0]
	s.steps = s.steps[1:]
	return step, nil
}

func TestInterview(t *testing.T) {
	good, bad := valid(), Profile{Background: "Go"}
	errBoom := errors.New("boom")
	asked := 0
	answer := func(_ context.Context, q string) (string, error) { asked++; return "re: " + q, nil }
	tests := []struct {
		name    string
		iv      *script
		ask     AskFunc
		want    Profile
		wantErr string
		turns   int // turns the interviewer saw on its last call, which equals questions asked
	}{
		{"asks then finishes", &script{steps: []Step{{Question: "a?"}, {Question: "b?"}, {Profile: &good}}}, answer, good, "", 2},
		{"finishes at once", &script{steps: []Step{{Profile: &good}}}, answer, good, "", 0},
		{"interviewer fails", &script{err: errBoom}, answer, Profile{}, "boom", 0},
		{"invalid profile", &script{steps: []Step{{Profile: &bad}}}, answer, Profile{}, "invalid profile", 0},
		{"learner input fails", &script{steps: []Step{{Question: "a?"}}}, func(context.Context, string) (string, error) { return "", errBoom }, Profile{}, "boom", 0},
		{"never finishes", &script{}, answer, Profile{}, "not finished", maxTurns},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asked = 0
			got, err := Interview(t.Context(), tt.iv, tt.ask, "resume")
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Interview() error = %v, want containing %q", err, tt.wantErr)
				}
			} else if err != nil {
				t.Fatalf("Interview() error = %v", err)
			}
			if got.Background != tt.want.Background || len(got.Skills) != len(tt.want.Skills) {
				t.Errorf("Interview() = %+v, want %+v", got, tt.want)
			}
			last := tt.iv.seen[len(tt.iv.seen)-1]
			if len(last) != tt.turns {
				t.Errorf("last call saw %d turns, want %d", len(last), tt.turns)
			}
			if asked != tt.turns {
				t.Errorf("asked %d questions, want %d", asked, tt.turns)
			}
			if len(last) > 0 && last[0].Answer != "re: "+last[0].Question {
				t.Errorf("turn %+v does not pair the answer with its question", last[0])
			}
		})
	}
}
