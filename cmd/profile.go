package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/zewolfe/griot/internal/coach"
	"github.com/zewolfe/griot/internal/config"
	"github.com/zewolfe/griot/internal/profile"
	"github.com/zewolfe/griot/internal/store"
	"github.com/zewolfe/griot/internal/tui"
)

const (
	maxResumeBytes = 64 << 10
	maxAnswerBytes = 4 << 10
)

func newProfileCmd(cfg *config.Config) *cobra.Command {
	var resumePath string
	cmd := &cobra.Command{
		Use:   "profile",
		Short: "Build your skill profile in a short interview",
		Long: `Build your skill profile in a short interview and save it, replacing any earlier profile.
The model asks questions until it has your background, experience and skills.
Without ` + config.APIKeyEnv + `, or if the model fails, griot asks three fixed questions instead.
On a terminal the questions are forms, and without --resume griot offers a file picker for one.
A new profile clears the saved gap analysis and path.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, out := cmd.Context(), cmd.OutOrStdout()
			st := store.NewFile(cfg.StateFile)
			// Load first so a corrupt state file fails before the interview, not after.
			state, err := st.Load(ctx)
			if err != nil {
				return err
			}
			ask := prompter(cmd.InOrStdin(), out)
			if forms, ok := terminalForms(cmd); ok {
				forms.Note("Welcome to griot", "A few questions build your skill profile: what you know, and how well.\nAnswer in your own words. ctrl+c cancels without saving.")
				ask = forms.Ask
				// Only the model reads a resume, so offline there is nothing to pick.
				if resumePath == "" && cfg.APIKey != "" {
					resumePath, err = forms.PickFile(ctx,
						"Add your resume? The interviewer reads it first and skips what it already answers.",
						"Pick a plain-text or Markdown resume (64 KB max)", []string{".txt", ".md", ".markdown"},
						func(path string) error { _, err := readResume(path); return err })
					if err != nil {
						return cancelled(err)
					}
				}
			}
			resume, err := readResume(resumePath)
			if err != nil {
				return err
			}
			c := coachFor(cmd, *cfg, out)
			if resume != "" && cfg.APIKey == "" {
				fmt.Fprintln(out, "The resume is only read by the model, so it is ignored offline.")
			}
			p, err := profile.Interview(ctx, c, ask, resume)
			if err != nil {
				return cancelled(err)
			}
			state.Profile, state.Gaps, state.Path = &p, nil, nil
			if err := st.Save(ctx, state); err != nil {
				return err
			}
			fmt.Fprintln(out, "\nYour profile is built and saved.")
			printProfile(out, p)
			return nil
		},
	}
	cmd.Flags().StringVar(&resumePath, "resume", "", "plain-text or Markdown resume the interviewer reads first (max 64 KB)")
	return cmd
}

// newCoach returns the model coach with its static fallback, or the static
// coach alone when no API key is set. It tells the learner which one runs.
func newCoach(cfg config.Config, out io.Writer) coach.Coach {
	if cfg.APIKey == "" {
		fmt.Fprintf(out, "Offline: %s is not set, so griot works without the model.\n", config.APIKeyEnv)
		return coach.Static{}
	}
	return &coach.Fallback{
		Primary: coach.NewAnthropic(string(cfg.APIKey), cfg.Model, cfg.Timeout),
		Static:  coach.Static{},
		OnFallback: func(err error) {
			fmt.Fprintf(out, "\nThe model is unavailable: %s.\nContinuing offline.\n", coach.Reason(err))
		},
	}
}

// terminalForms returns huh forms when both stdin and stdout are terminals.
// Pipes, scripts and tests keep the plain line prompts.
func terminalForms(cmd *cobra.Command) (tui.Forms, bool) {
	in, inOK := cmd.InOrStdin().(*os.File)
	out, outOK := cmd.OutOrStdout().(*os.File)
	if !inOK || !outOK || !isTerminal(in) || !isTerminal(out) {
		return tui.Forms{}, false
	}
	return tui.Forms{In: in, Out: out, AnswerLimit: maxAnswerBytes}, true
}

// isTerminal asks the terminal driver, not the file mode: /dev/null is a
// character device too, but no terminal.
func isTerminal(f *os.File) bool {
	return term.IsTerminal(f.Fd())
}

// cancelled turns a cancelled form into a plain message.
func cancelled(err error) error {
	if errors.Is(err, tui.ErrCancelled) {
		return errors.New("cancelled: nothing saved")
	}
	return err
}

// readResume reads a size-capped, UTF-8 text resume; an empty path means none.
func readResume(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("opening resume: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxResumeBytes+1))
	if err != nil {
		return "", fmt.Errorf("reading resume: %w", err)
	}
	if len(data) > maxResumeBytes {
		return "", fmt.Errorf("resume is larger than %d KB", maxResumeBytes>>10)
	}
	if !utf8.Valid(data) {
		return "", errors.New("resume must be plain text or Markdown; export a PDF or DOCX to .txt first")
	}
	return string(data), nil
}

// prompter asks on out and reads one line per answer from in.
func prompter(in io.Reader, out io.Writer) profile.AskFunc {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 1024), maxAnswerBytes)
	return func(_ context.Context, question string) (string, error) {
		fmt.Fprintf(out, "\n%s\n> ", question)
		if !sc.Scan() {
			if err := sc.Err(); err != nil {
				return "", fmt.Errorf("reading answer: %w", err)
			}
			return "", errors.New("input ended before the interview finished; nothing saved")
		}
		return strings.TrimSpace(sc.Text()), nil
	}
}

func printProfile(out io.Writer, p profile.Profile) {
	fmt.Fprintf(out, "Background: %s, %d years of experience\nSkills:\n", p.Background, p.YearsExperience)
	for _, s := range p.Skills {
		fmt.Fprintf(out, "  %-24s %d/%d\n", s.Name, s.Level, profile.MaxLevel)
	}
}
