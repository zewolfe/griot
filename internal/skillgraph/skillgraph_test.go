package skillgraph

import (
	"os"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		wantErr string
	}{
		{name: "child before parent", data: `[{"id":2,"name":"Next.js","parent_id":1},{"id":1,"name":"Node.js","parent_id":null}]`},
		{name: "empty graph", data: `[]`},
		{name: "not json", data: `{`, wantErr: "decoding"},
		{name: "unknown parent", data: `[{"id":1,"name":"A","parent_id":9}]`, wantErr: "unknown parent id 9"},
		{name: "duplicate id", data: `[{"id":1,"name":"A"},{"id":1,"name":"B"}]`, wantErr: "duplicate skill id 1"},
		{name: "duplicate name ignoring case", data: `[{"id":1,"name":"Go"},{"id":2,"name":"go"}]`, wantErr: "duplicate skill name"},
		{name: "self parent", data: `[{"id":1,"name":"A","parent_id":1}]`, wantErr: "cycle"},
		{name: "two-skill cycle", data: `[{"id":1,"name":"A","parent_id":2},{"id":2,"name":"B","parent_id":1}]`, wantErr: "cycle"},
		{name: "empty name", data: `[{"id":1,"name":" "}]`, wantErr: "empty name"},
		{name: "long name", data: `[{"id":1,"name":"` + strings.Repeat("a", maxNameLen+1) + `"}]`, wantErr: "longer than"},
		{name: "terminal escape in name", data: `[{"id":1,"name":"A\u001b[2J"}]`, wantErr: "control"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.data))
			if tt.wantErr == "" && err != nil || tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Errorf("Parse() error = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

// TestRealSkills guards the shipped taxonomy, which has children before parents.
func TestRealSkills(t *testing.T) {
	data, err := os.ReadFile("../../skills.json")
	if err != nil {
		t.Fatal(err)
	}
	g, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse(skills.json) error = %v", err)
	}
	if n := len(g.Skills()); n != 100 {
		t.Errorf("got %d skills, want 100", n)
	}
	s, ok := g.Find("  next.JS ")
	if !ok {
		t.Fatal(`Find("next.JS") found nothing`)
	}
	var names []string
	for _, a := range g.Ancestors(s.ID) {
		names = append(names, a.Name)
	}
	if got := strings.Join(names, " > "); got != "Node.js > JavaScript" {
		t.Errorf("Ancestors(Next.js) = %s, want Node.js > JavaScript", got)
	}
	if got, ok := g.Get(s.ID); !ok || got.Name != "Next.js" {
		t.Errorf("Get(%d) = %+v, %v", s.ID, got, ok)
	}
	if _, ok := g.Find("Go"); ok {
		t.Error(`Find("Go") matched; only exact names should match`)
	}
}
