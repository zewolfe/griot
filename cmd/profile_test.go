package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/zewolfe/griot/internal/tui"
)

const offlineAnswers = "TypeScript\n8\nTypeScript:5, Docker:3\n"

func TestProfileCmd(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		apiKey    string
		modelDown bool   // serve the model API as a rejecting local server
		resume    string // written to a file and passed with --resume when non-empty
		state     string // existing state file content when non-empty
		wantOut   []string
		wantErr   string
		wantSaved bool
	}{
		{
			name: "offline interview saves profile", input: offlineAnswers,
			wantOut:   []string{"Offline:", "profile is built and saved", "Background: TypeScript, 8 years", "Docker                   3/5"},
			wantSaved: true,
		},
		{
			name: "model failure falls back", input: offlineAnswers, apiKey: "sk-test", modelDown: true,
			wantOut:   []string{"model is unavailable: the API answered 401 Unauthorized.", "Continuing offline", "profile is built and saved"},
			wantSaved: true,
		},
		{name: "resume ignored offline", input: offlineAnswers, resume: "Senior TypeScript dev", wantOut: []string{"resume is only read by the model"}, wantSaved: true},
		{name: "input ends early", input: "TypeScript\n", wantErr: "nothing saved"},
		{name: "answer too long", input: strings.Repeat("a", maxAnswerBytes+1) + "\n", wantErr: "too long"},
		{name: "resume too large", resume: strings.Repeat("a", maxResumeBytes+1), wantErr: "larger than 64 KB"},
		{name: "binary resume", resume: "%PDF-1.7\xff\xfe", wantErr: "plain text"},
		{name: "corrupt state fails before interview", input: offlineAnswers, state: "{", wantErr: "decoding state"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			statePath := filepath.Join(dir, "state.json")
			t.Setenv("XDG_CONFIG_HOME", dir)
			t.Setenv("HOME", dir)
			t.Setenv("GRIOT_STATE_FILE", statePath)
			t.Setenv("ANTHROPIC_API_KEY", tt.apiKey)
			if tt.modelDown {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					http.Error(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`, http.StatusUnauthorized)
				}))
				defer srv.Close()
				t.Setenv("ANTHROPIC_BASE_URL", srv.URL) // read by the SDK's default options
			}
			if tt.state != "" {
				writeTestFile(t, statePath, tt.state)
			}
			args := []string{"profile"}
			if tt.resume != "" {
				resumePath := filepath.Join(dir, "resume.md")
				writeTestFile(t, resumePath, tt.resume)
				args = append(args, "--resume", resumePath)
			}

			var out bytes.Buffer
			root := NewRoot(readSkills(t))
			root.SetIn(strings.NewReader(tt.input))
			root.SetOut(&out)
			root.SetErr(&out)
			root.SetArgs(args)
			err := root.Execute()

			if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("Execute() error = %v, want containing %q", err, tt.wantErr)
			}
			if tt.wantErr == "" && err != nil {
				t.Fatalf("Execute() error = %v\n%s", err, out.String())
			}
			for _, want := range tt.wantOut {
				if !strings.Contains(out.String(), want) {
					t.Errorf("output lacks %q:\n%s", want, out.String())
				}
			}
			if strings.Contains(out.String(), "sk-test") {
				t.Errorf("API key leaked:\n%s", out.String())
			}
			data, _ := os.ReadFile(statePath)
			if saved := strings.Contains(string(data), `"background": "TypeScript"`); saved != tt.wantSaved {
				t.Errorf("profile saved = %v, want %v; state: %s", saved, tt.wantSaved, data)
			}
		})
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestTerminalForms checks that only a terminal gets forms; files, pipes
// and in-memory readers keep the plain prompts that scripts rely on.
func TestTerminalForms(t *testing.T) {
	file, err := os.Create(filepath.Join(t.TempDir(), "in"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer devNull.Close()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	tests := []struct {
		name string
		in   io.Reader
		out  io.Writer
	}{
		{"in-memory", strings.NewReader(""), &bytes.Buffer{}},
		{"regular file", file, file},
		{"pipe", r, w},
		{"/dev/null, a character device but no terminal", devNull, devNull},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &cobra.Command{}
			cmd.SetIn(tt.in)
			cmd.SetOut(tt.out)
			if _, ok := terminalForms(cmd); ok {
				t.Error("terminalForms() chose forms for a non-terminal")
			}
		})
	}
}

func TestCancelled(t *testing.T) {
	if err := cancelled(fmt.Errorf("asking %q: %w", "q", tui.ErrCancelled)); err == nil || err.Error() != "cancelled: nothing saved" {
		t.Errorf("cancelled() = %v, want the plain message", err)
	}
	other := errors.New("model down")
	if err := cancelled(other); !errors.Is(err, other) {
		t.Errorf("cancelled() = %v, want other errors unchanged", err)
	}
}
