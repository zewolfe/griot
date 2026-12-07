// Package skillgraph loads the skills.json taxonomy. The file is untrusted:
// it is validated before use and never edited.
package skillgraph

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

const maxNameLen = 64

// Skill is one node of the taxonomy. ParentID is nil for a root.
type Skill struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	ParentID *int   `json:"parent_id"`
}

// Graph is a validated taxonomy: unique IDs and names, known parents, no cycles.
type Graph struct {
	skills []Skill
	byID   map[int]Skill
	byName map[string]Skill
}

// Parse decodes and validates a skills.json document.
func Parse(data []byte) (*Graph, error) {
	var skills []Skill
	if err := json.Unmarshal(data, &skills); err != nil {
		return nil, fmt.Errorf("decoding skill graph: %w", err)
	}
	g := &Graph{skills: skills, byID: make(map[int]Skill, len(skills)), byName: make(map[string]Skill, len(skills))}
	// Pass 1 indexes every skill, because children can precede their parents.
	for _, s := range skills {
		if err := checkName(s.Name); err != nil {
			return nil, fmt.Errorf("skill %d: %w", s.ID, err)
		}
		if _, dup := g.byID[s.ID]; dup {
			return nil, fmt.Errorf("duplicate skill id %d", s.ID)
		}
		key := strings.ToLower(s.Name)
		if _, dup := g.byName[key]; dup {
			return nil, fmt.Errorf("duplicate skill name %q", s.Name)
		}
		g.byID[s.ID], g.byName[key] = s, s
	}
	// Pass 2 checks parents. A chain longer than the graph must loop.
	for _, s := range skills {
		for cur, steps := s, 0; cur.ParentID != nil; steps++ {
			parent, ok := g.byID[*cur.ParentID]
			if !ok {
				return nil, fmt.Errorf("skill %d: unknown parent id %d", cur.ID, *cur.ParentID)
			}
			if steps == len(skills) {
				return nil, fmt.Errorf("skill %d: parent cycle", s.ID)
			}
			cur = parent
		}
	}
	return g, nil
}

func checkName(s string) error {
	switch {
	case strings.TrimSpace(s) == "":
		return errors.New("empty name")
	case len(s) > maxNameLen:
		return fmt.Errorf("name longer than %d bytes", maxNameLen)
	case strings.IndexFunc(s, unicode.IsControl) >= 0:
		return errors.New("name contains control characters")
	}
	return nil
}

// Skills returns every skill in file order.
func (g *Graph) Skills() []Skill {
	return g.skills
}

// Get returns the skill with id.
func (g *Graph) Get(id int) (Skill, bool) {
	s, ok := g.byID[id]
	return s, ok
}

// Find returns the skill named name, ignoring case and surrounding space.
func (g *Graph) Find(name string) (Skill, bool) {
	s, ok := g.byName[strings.ToLower(strings.TrimSpace(name))]
	return s, ok
}

// Ancestors returns the parent chain of id, nearest first.
func (g *Graph) Ancestors(id int) []Skill {
	var chain []Skill
	for s := g.byID[id]; s.ParentID != nil; {
		s = g.byID[*s.ParentID]
		chain = append(chain, s)
	}
	return chain
}
