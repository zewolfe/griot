package tui

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// accessible drives the forms with typed lines. Each prompt reads with its
// own scanner, so the reader hands out one byte at a time to stop the first
// prompt from swallowing the next answer.
func accessible(input string, limit int) (Forms, *bytes.Buffer) {
	var out bytes.Buffer
	return Forms{In: iotest.OneByteReader(strings.NewReader(input)), Out: &out, Accessible: true, AnswerLimit: limit}, &out
}

func TestAsk(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		limit   int
		want    string
		wantOut []string
	}{
		{name: "answer is trimmed and echoed", input: "  TypeScript backend  \n", want: "TypeScript backend", wantOut: []string{"Your background?", "> TypeScript backend"}},
		{name: "over the limit is asked again", input: "far too long\nshort\n", limit: 5, want: "short", wantOut: []string{"keep it under 5 bytes"}},
		{name: "input ends", input: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, out := accessible(tt.input, tt.limit)
			got, err := f.Ask(t.Context(), "Your background?")
			if err != nil || got != tt.want {
				t.Fatalf("Ask() = %q, %v; want %q", got, err, tt.want)
			}
			for _, want := range tt.wantOut {
				if !strings.Contains(out.String(), want) {
					t.Errorf("output lacks %q:\n%s", want, out.String())
				}
			}
		})
	}
}

func TestPickFile(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "resume.md")
	bad := filepath.Join(dir, "empty.md")
	other := filepath.Join(dir, "resume.pdf")
	for path, data := range map[string]string{good: "# Resume", bad: "", other: "%PDF"} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	notEmpty := func(path string) error {
		if data, err := os.ReadFile(path); err != nil || len(data) == 0 {
			return errors.New("resume is empty")
		}
		return nil
	}
	tests := []struct {
		name     string
		input    string
		validate func(string) error
		want     string
		wantOut  []string
	}{
		{name: "no", input: "n\n", want: ""},
		{name: "default is no", input: "\n", want: ""},
		{name: "yes and a file", input: "y\n" + good + "\n", validate: notEmpty, want: good, wantOut: []string{"Picked " + good}},
		{name: "invalid file asked again", input: "y\n" + bad + "\n" + good + "\n", validate: notEmpty, want: good, wantOut: []string{"resume is empty"}},
		{name: "wrong type asked again", input: "y\n" + other + "\n" + good + "\n", want: good, wantOut: []string{"cannot select: " + other}},
		{name: "missing file asked again", input: "y\n" + filepath.Join(dir, "nope.md") + "\n" + good + "\n", want: good, wantOut: []string{"not a file"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, out := accessible(tt.input, 0)
			got, err := f.PickFile(t.Context(), "Add your resume?", "Pick a resume", []string{".md", ".txt"}, tt.validate)
			if err != nil || got != tt.want {
				t.Fatalf("PickFile() = %q, %v; want %q\n%s", got, err, tt.want, out.String())
			}
			for _, want := range tt.wantOut {
				if !strings.Contains(out.String(), want) {
					t.Errorf("output lacks %q:\n%s", want, out.String())
				}
			}
		})
	}
}

func TestNote(t *testing.T) {
	var out bytes.Buffer
	Forms{Out: &out}.Note("Welcome to griot", "A few questions.")
	if !strings.Contains(out.String(), "Welcome to griot") || !strings.Contains(out.String(), "A few questions.") {
		t.Errorf("Note() wrote %q", out.String())
	}
}

// TestCancel runs a full-screen form and presses ctrl+c.
func TestCancel(t *testing.T) {
	var out bytes.Buffer
	_, err := Forms{In: strings.NewReader("\x03"), Out: &out}.Ask(t.Context(), "Your background?")
	if !errors.Is(err, ErrCancelled) {
		t.Errorf("Ask() error = %v, want ErrCancelled", err)
	}
}

func TestWait(t *testing.T) {
	errBoom := errors.New("boom")
	tests := []struct {
		name    string
		work    func(context.Context) error
		cancel  bool
		wantErr error
	}{
		{name: "work succeeds", work: func(context.Context) error { return nil }},
		{name: "work error is returned", work: func(context.Context) error { return errBoom }, wantErr: errBoom},
		{name: "cancelled before start", work: func(context.Context) error { return nil }, cancel: true, wantErr: context.Canceled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			if tt.cancel {
				cancel()
			}
			defer cancel()
			f, out := accessible("", 0)
			err := f.Wait(ctx, "Thinking...", tt.work)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Wait() error = %v, want %v", err, tt.wantErr)
			}
			if !tt.cancel && !strings.Contains(out.String(), "Thinking") {
				t.Errorf("output lacks the title: %q", out.String())
			}
		})
	}
}

// TestWaitModel steps the spinner: it spins until the work reports back,
// then quits and clears its line.
func TestWaitModel(t *testing.T) {
	errBoom := errors.New("boom")
	m := waitModel{title: "Thinking...", spin: spinner.New()}
	if v := ansi.Strip(m.View().Content); !strings.Contains(v, "Thinking...") {
		t.Errorf("view while working = %q, want the title", v)
	}
	next, cmd := m.Update(workDone{err: errBoom})
	m = next.(waitModel)
	if !m.done || !errors.Is(m.err, errBoom) || cmd == nil {
		t.Fatalf("after workDone: done %v, err %v, quit cmd %v", m.done, m.err, cmd != nil)
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("workDone did not quit")
	}
	if v := m.View().Content; v != "" {
		t.Errorf("view after done = %q, want the line cleared", v)
	}
}

// TestWaitRuns runs the spinner program without a terminal.
func TestWaitRuns(t *testing.T) {
	errBoom := errors.New("boom")
	for _, want := range []error{nil, errBoom} {
		err := Forms{Out: &bytes.Buffer{}}.Wait(t.Context(), "Thinking...", func(context.Context) error { return want })
		if !errors.Is(err, want) {
			t.Errorf("Wait() = %v, want %v", err, want)
		}
	}
}
