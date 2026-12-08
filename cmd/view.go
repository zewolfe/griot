package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/zewolfe/griot/internal/plan"
	"github.com/zewolfe/griot/internal/skillgraph"
)

// pathView is the learning path with its progress, as `--json` prints it
// for path, progress, done and undone. Field names are a contract with UIs.
type pathView struct {
	Goal          string          `json:"goal"`
	Offline       bool            `json:"offline"`
	Model         string          `json:"model,omitempty"`
	PromptVersion int             `json:"prompt_version,omitempty"`
	BuiltAt       time.Time       `json:"built_at"`
	DailyMinutes  int             `json:"daily_minutes"`
	Steps         []stepView      `json:"steps"`
	Lost          []plan.LostStep `json:"lost"`
	DoneMinutes   int             `json:"done_minutes"`
	LeftMinutes   int             `json:"left_minutes"`
	// ExpectedMinutes is where the planned pace would be by today.
	ExpectedMinutes int  `json:"expected_minutes"`
	Complete        bool `json:"complete"`
	// Planned is null once the path is complete.
	Planned *paceView `json:"planned"`
	// Actual is null until a step is done after the path was built.
	Actual *paceView `json:"actual"`
}

type stepView struct {
	Number int `json:"number"`
	plan.Step
	Skill  string     `json:"skill"`
	Done   bool       `json:"done"`
	DoneAt *time.Time `json:"done_at,omitempty"`
	Next   bool       `json:"next"`
}

type paceView struct {
	MinutesPerDay float64 `json:"minutes_per_day"`
	Days          int     `json:"days"`
	// Finish is a calendar date, YYYY-MM-DD, in the learner's time zone.
	Finish          string     `json:"finish"`
	LastUpdate      *time.Time `json:"last_update,omitempty"`
	DaysSinceUpdate int        `json:"days_since_update,omitempty"`
}

func newPathView(g *skillgraph.Graph, goal skillgraph.Skill, p plan.Path, pr plan.Progress, minutes int, now time.Time) (pathView, error) {
	items := plan.Check(p, pr)
	est, err := plan.EstimateLeft(p, items, pr, minutes, now)
	if err != nil {
		return pathView{}, err
	}
	v := pathView{
		Goal: goal.Name, Offline: p.Offline, Model: p.Model, PromptVersion: p.PromptVersion, BuiltAt: p.CreatedAt,
		DailyMinutes: minutes, Steps: make([]stepView, len(items)), Lost: plan.Lost(p, pr),
		DoneMinutes: est.DoneMinutes, LeftMinutes: est.LeftMinutes, Complete: est.LeftMinutes == 0,
		ExpectedMinutes: est.ExpectedMinutes,
	}
	if v.Lost == nil {
		v.Lost = []plan.LostStep{} // an empty array, not null, so UIs need no null check
	}
	for i, it := range items {
		skill, _ := g.Get(it.Step.SkillID)
		v.Steps[i] = stepView{Number: it.Number, Step: it.Step, Skill: skill.Name, Done: it.Done, Next: it.Next}
		if it.Done {
			v.Steps[i].DoneAt = &it.DoneAt
		}
	}
	if v.Complete {
		return v, nil
	}
	v.Planned = &paceView{
		MinutesPerDay: float64(est.Planned.NewMinutesPerDay), Days: est.Planned.Days, Finish: est.Planned.Finish.Format(time.DateOnly),
	}
	if est.ActualPerDay > 0 {
		v.Actual = &paceView{
			MinutesPerDay: est.ActualPerDay, Days: est.ActualDays, Finish: est.ActualFinish.Format(time.DateOnly),
			LastUpdate: &pr.UpdatedAt, DaysSinceUpdate: est.DaysSinceUpdate,
		}
	}
	return v, nil
}

func writeJSON(out io.Writer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return fmt.Errorf("writing JSON: %w", err)
	}
	return nil
}

func printLost(out io.Writer, lost []plan.LostStep) {
	if len(lost) == 0 {
		return
	}
	fmt.Fprintf(out, "\nNot in this path any more (rebuilt since you finished them; griot undone <slug> clears one):\n")
	for _, l := range lost {
		name := l.Slug
		if l.Title != "" { // steps finished before titles were kept have none
			name += "  " + l.Title
		}
		fmt.Fprintf(out, "  %s, done %s\n", name, l.DoneAt.Format("2 Jan"))
	}
}
