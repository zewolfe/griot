package cmd

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestConfigCmd(t *testing.T) {
	tests := []struct {
		name, key, want string
	}{
		{"offline without key", "", "api_key:    not set (offline coach)"},
		{"key set but hidden", "sk-live-123", "api_key:    set"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			t.Setenv("HOME", t.TempDir())
			t.Setenv("ANTHROPIC_API_KEY", tt.key)
			var out bytes.Buffer
			root := NewRoot(readSkills(t))
			root.SetOut(&out)
			root.SetArgs([]string{"config"})
			if err := root.Execute(); err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if !strings.Contains(out.String(), tt.want) {
				t.Errorf("output %q, want containing %q", out.String(), tt.want)
			}
			if strings.Contains(out.String(), "sk-live") {
				t.Errorf("API key leaked: %q", out.String())
			}
		})
	}
}

// readSkills returns the real taxonomy, so command tests see what learners see.
func readSkills(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../skills.json")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
