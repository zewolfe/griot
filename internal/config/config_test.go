package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		file    string // written to a temp config.yaml when non-empty
		env     map[string]string
		want    Config
		wantErr string
	}{
		{
			name: "defaults without file",
			want: Config{Model: "claude-sonnet-5-5", Timeout: 30 * time.Second, StateFile: "XDG/griot/state.json"},
		},
		{
			name: "file overrides defaults",
			file: "model: claude-haiku-4-5\ntimeout: 5s\nstate_file: /tmp/s.json\n",
			want: Config{Model: "claude-haiku-4-5", Timeout: 5 * time.Second, StateFile: "/tmp/s.json"},
		},
		{
			name: "env overrides file",
			file: "model: from-file\n",
			env:  map[string]string{"GRIOT_MODEL": "from-env", "GRIOT_TIMEOUT": "1ms"},
			want: Config{Model: "from-env", Timeout: time.Millisecond, StateFile: "XDG/griot/state.json"},
		},
		{
			name: "api key from env",
			env:  map[string]string{APIKeyEnv: "sk-test"},
			want: Config{Model: "claude-sonnet-5-5", Timeout: 30 * time.Second, StateFile: "XDG/griot/state.json", APIKey: "sk-test"},
		},
		{name: "api key in file rejected", file: "api_key: sk-test\n", wantErr: "api_key"},
		{name: "unknown key rejected", file: "modle: x\n", wantErr: "modle"},
		{name: "empty model", file: "model: \"\"\n", wantErr: "model is empty"},
		{name: "zero timeout", file: "timeout: 0s\n", wantErr: "timeout"},
		{name: "negative timeout", env: map[string]string{"GRIOT_TIMEOUT": "-1s"}, wantErr: "timeout"},
		{name: "bad duration", file: "timeout: soon\n", wantErr: "timeout"},
		{name: "malformed yaml", file: "model: [\n", wantErr: "reading config"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			xdg := isolateEnv(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			if tt.file != "" {
				writeFile(t, filepath.Join(xdg, "griot", "config.yaml"), tt.file)
			}

			got, err := Load("")
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Load() error = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			tt.want.StateFile = strings.Replace(tt.want.StateFile, "XDG", xdg, 1)
			if got != tt.want {
				t.Errorf("Load() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLoadExplicitPath(t *testing.T) {
	isolateEnv(t)
	path := filepath.Join(t.TempDir(), "custom.yaml")
	writeFile(t, path, "model: custom\n")

	got, err := Load(path)
	if err != nil || got.Model != "custom" {
		t.Fatalf("Load(%q) = %+v, %v; want model custom", path, got, err)
	}

	missing := filepath.Join(t.TempDir(), "missing.yaml")
	if _, err := Load(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Load(missing) error = %v, want fs.ErrNotExist", err)
	}
}

func TestSecretNeverPrints(t *testing.T) {
	c := Config{APIKey: "sk-live-123"}
	js, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{
		fmt.Sprint(c), fmt.Sprintf("%v", c), fmt.Sprintf("%+v", c), fmt.Sprintf("%#v", c),
		fmt.Sprintf("%q", c.APIKey), string(js),
	} {
		if strings.Contains(out, "sk-live") {
			t.Errorf("secret leaked: %s", out)
		}
	}
	if string(c.APIKey) != "sk-live-123" {
		t.Errorf("raw value lost: %q", string(c.APIKey))
	}
}

// isolateEnv points the user config dir into a temp dir and clears every
// variable Load reads, returning the resulting config dir.
func isolateEnv(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("HOME", tmp) // macOS derives the config dir from HOME
	for _, k := range []string{APIKeyEnv, "GRIOT_MODEL", "GRIOT_TIMEOUT", "GRIOT_STATE_FILE"} {
		t.Setenv(k, "") // restores the original value after the test
		os.Unsetenv(k)
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}
