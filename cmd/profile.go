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

	"github.com/spf13/cobra"

	"github.com/zewolfe/griot/internal/coach"
	"github.com/zewolfe/griot/internal/config"
	"github.com/zewolfe/griot/internal/profile"
	"github.com/zewolfe/griot/internal/store"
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
Without ` + config.APIKeyEnv + `, or if the model fails, griot asks three fixed questions instead.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, out := cmd.Context(), cmd.OutOrStdout()
			resume, err := readResume(resumePath)
			if err != nil {
				return err
			}
			st := store.NewFile(cfg.StateFile)
			// Load first so a corrupt state file fails before the interview, not after.
			state, err := st.Load(ctx)
			if err != nil {
				return err
			}
			p, err := profile.Interview(ctx, newInterviewer(*cfg, out, resume != ""), prompter(cmd.InOrStdin(), out), resume)
			if err != nil {
				return err
			}
			state.Profile = &p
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

func newInterviewer(cfg config.Config, out io.Writer, hasResume bool) profile.Interviewer {
	if cfg.APIKey == "" {
		fmt.Fprintf(out, "Offline: %s is not set, so griot asks fixed questions.\n", config.APIKeyEnv)
		if hasResume {
			fmt.Fprintln(out, "The resume is only read by the model, so it is ignored offline.")
		}
		return coach.Static{}
	}
	return &coach.Fallback{
		Primary: coach.NewAnthropic(string(cfg.APIKey), cfg.Model, cfg.Timeout),
		Static:  coach.Static{},
		OnFallback: func(err error) {
			fmt.Fprintf(out, "\nThe model is unavailable: %s.\nSwitching to fixed offline questions.\n", coach.Reason(err))
		},
	}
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
