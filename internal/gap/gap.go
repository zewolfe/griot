// Package gap finds the skills a learner is missing for their goal, ranked by
// priority and weighted, with the analyser's confidence in each.
package gap

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/zewolfe/griot/internal/profile"
	"github.com/zewolfe/griot/internal/skillgraph"
)

const (
	// ConfidenceThreshold is the confidence below which griot asks the learner
	// before trusting a gap.
	ConfidenceThreshold = 0.6
	// MaxGaps bounds an analysis to what a short-session path can cover.
	MaxGaps = 15
	// Weight bounds: 1 = nice to have, 5 = the goal is unreachable without it.
	MinWeight, MaxWeight = 1, 5
	// maxQuestions caps the follow-up questions in one analysis.
	maxQuestions = 5
	maxTextLen   = 300
)

// Gap is one skill the learner is missing.
type Gap struct {
	SkillID int `json:"skill_id"`
	// Priority is the order to address it in; 1 comes first.
	Priority int `json:"priority"`
	Weight   int `json:"weight"`
	// Confidence is the model's own 0-1 estimate that this is a real gap.
	// It is not calibrated; griot uses it only to decide what to ask.
	Confidence float64 `json:"confidence"`
	Reason     string  `json:"reason"`
	// Question would settle a low-confidence gap.
	Question string `json:"question,omitempty"`
	// NotInPath keeps the gap on record but out of the learning path.
	NotInPath bool `json:"not_in_path,omitempty"`
	// ByLearner marks a gap the learner added, not the analyser.
	ByLearner bool `json:"by_learner,omitempty"`
}

// Analysis is the full set of gaps, sorted by priority.
type Analysis struct {
	Gaps []Gap `json:"gaps"`
	// Offline analyses come from the skill graph alone and carry no confidence.
	Offline bool `json:"offline,omitempty"`
}

// Input is what an analyser needs.
type Input struct {
	Graph   *skillgraph.Graph
	Profile profile.Profile
	Goal    skillgraph.Skill
	// Answers are the learner's replies to earlier low-confidence questions.
	Answers []profile.Turn
}

// Analyzer proposes the gaps between a profile and a goal.
type Analyzer interface {
	Analyze(ctx context.Context, in Input) (Analysis, error)
}

// Analyze runs the analyser. If some gaps fall below the confidence
// threshold, it asks the learner about them once and runs it again.
func Analyze(ctx context.Context, an Analyzer, ask profile.AskFunc, in Input) (Analysis, error) {
	a, err := run(ctx, an, in)
	if err != nil {
		return Analysis{}, err
	}
	questions := Questions(a, in.Graph)
	if len(questions) == 0 {
		return a, nil
	}
	for _, q := range questions {
		answer, err := ask(ctx, q)
		if err != nil {
			return Analysis{}, fmt.Errorf("asking %q: %w", q, err)
		}
		in.Answers = append(in.Answers, profile.Turn{Question: q, Answer: answer})
	}
	return run(ctx, an, in)
}

func run(ctx context.Context, an Analyzer, in Input) (Analysis, error) {
	a, err := an.Analyze(ctx, in)
	if err != nil {
		return Analysis{}, fmt.Errorf("analysing gaps: %w", err)
	}
	if err := a.Validate(in.Graph); err != nil {
		return Analysis{}, fmt.Errorf("invalid analysis: %w", err)
	}
	slices.SortFunc(a.Gaps, func(x, y Gap) int { return cmp.Compare(x.Priority, y.Priority) })
	return a, nil
}

// InPath returns the gaps the learning path should cover.
func (a Analysis) InPath() Analysis {
	out := Analysis{Offline: a.Offline}
	for _, g := range a.Gaps {
		if !g.NotInPath {
			out.Gaps = append(out.Gaps, g)
		}
	}
	return out
}

// Pick is one skill the learner keeps or adds, and whether it is in the path.
type Pick struct {
	SkillID int
	InPath  bool
}

// learnerWeight is the middle of the scale: griot cannot judge a skill the
// learner added, so it neither stresses nor plays it down.
const learnerWeight = 3

// Edit applies the learner's picks, in order: gaps left out of picks are
// removed, picked skills that were not gaps are added as learner gaps, and
// priorities follow the order of picks.
func (a Analysis) Edit(g *skillgraph.Graph, picks []Pick) (Analysis, error) {
	existing := make(map[int]Gap, len(a.Gaps))
	for _, gp := range a.Gaps {
		existing[gp.SkillID] = gp
	}
	out := Analysis{Offline: a.Offline, Gaps: make([]Gap, 0, len(picks))}
	for i, p := range picks {
		gp, ok := existing[p.SkillID]
		if !ok {
			gp = Gap{SkillID: p.SkillID, Weight: learnerWeight, Confidence: 1, Reason: "Added by you.", ByLearner: true}
		}
		gp.Priority, gp.NotInPath = i+1, !p.InPath
		out.Gaps = append(out.Gaps, gp)
	}
	if err := out.Validate(g); err != nil {
		return Analysis{}, fmt.Errorf("editing gaps: %w", err)
	}
	return out, nil
}

// Questions returns what to ask about gaps below the threshold, most
// important first; offline analyses have nothing to ask.
func Questions(a Analysis, g *skillgraph.Graph) []string {
	if a.Offline {
		return nil
	}
	var qs []string
	for _, gp := range a.Gaps {
		if gp.Confidence >= ConfidenceThreshold || len(qs) == maxQuestions {
			continue
		}
		q := gp.Question
		if q == "" {
			s, _ := g.Get(gp.SkillID)
			q = fmt.Sprintf("How well do you know %s, and where have you used it?", s.Name)
		}
		qs = append(qs, q)
	}
	return qs
}

// Validate checks an analysis against the graph. Priorities must run 1..n.
func (a Analysis) Validate(g *skillgraph.Graph) error {
	if len(a.Gaps) > MaxGaps {
		return fmt.Errorf("%d gaps, more than %d", len(a.Gaps), MaxGaps)
	}
	seen := make(map[int]bool, len(a.Gaps))
	priorities := make(map[int]bool, len(a.Gaps))
	for _, gp := range a.Gaps {
		if _, ok := g.Get(gp.SkillID); !ok {
			return fmt.Errorf("skill id %d is not in the skill graph", gp.SkillID)
		}
		if seen[gp.SkillID] {
			return fmt.Errorf("skill id %d listed twice", gp.SkillID)
		}
		seen[gp.SkillID] = true
		if gp.Priority < 1 || gp.Priority > len(a.Gaps) || priorities[gp.Priority] {
			return fmt.Errorf("skill id %d: priority %d is not a unique rank 1-%d", gp.SkillID, gp.Priority, len(a.Gaps))
		}
		priorities[gp.Priority] = true
		if gp.Weight < MinWeight || gp.Weight > MaxWeight {
			return fmt.Errorf("skill id %d: weight %d out of range %d-%d", gp.SkillID, gp.Weight, MinWeight, MaxWeight)
		}
		if gp.Confidence < 0 || gp.Confidence > 1 {
			return fmt.Errorf("skill id %d: confidence %v out of range 0-1", gp.SkillID, gp.Confidence)
		}
		if err := checkText(gp.Reason, true); err != nil {
			return fmt.Errorf("skill id %d: reason: %w", gp.SkillID, err)
		}
		if err := checkText(gp.Question, false); err != nil {
			return fmt.Errorf("skill id %d: question: %w", gp.SkillID, err)
		}
	}
	return nil
}

func checkText(s string, required bool) error {
	if required && s == "" {
		return errors.New("empty")
	}
	if len(s) > maxTextLen {
		return fmt.Errorf("longer than %d bytes", maxTextLen)
	}
	return profile.CheckText(s)
}
