// Package config loads griot's settings from an optional YAML file and
// GRIOT_* environment variables. The API key is read from the environment only.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/viper"
)

// APIKeyEnv is the only place the Anthropic API key is read from.
const APIKeyEnv = "ANTHROPIC_API_KEY"

// Config holds the effective settings after defaults, file and env are merged.
type Config struct {
	// Model is the Anthropic model ID used by the coach.
	Model string `mapstructure:"model"`
	// Timeout bounds each model call before the static coach takes over.
	Timeout time.Duration `mapstructure:"timeout"`
	// StateFile is the JSON file holding profile, topics and progress.
	StateFile string `mapstructure:"state_file"`
	// APIKey is empty when unset; the coach then runs offline.
	APIKey Secret `mapstructure:"-"`
}

// Secret is a string that never prints or serialises its value.
type Secret string

func (Secret) String() string   { return "[redacted]" }
func (Secret) GoString() string { return "[redacted]" }

// MarshalText keeps the key out of JSON, YAML and slog output.
func (Secret) MarshalText() ([]byte, error) { return []byte("[redacted]"), nil }

// Load merges defaults, the config file and GRIOT_* env vars, in rising
// priority. An empty path means the default file, which may be absent;
// an explicit path must exist.
func Load(path string) (Config, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return Config{}, fmt.Errorf("finding config dir: %w", err)
	}
	v := viper.New()
	v.SetDefault("model", "claude-sonnet-5-5")
	v.SetDefault("timeout", 30*time.Second)
	v.SetDefault("state_file", filepath.Join(dir, "griot", "state.json"))
	v.SetEnvPrefix("GRIOT")
	v.AutomaticEnv()

	explicit := path != ""
	if !explicit {
		path = filepath.Join(dir, "griot", "config.yaml")
	}
	v.SetConfigFile(path)
	if err := v.ReadInConfig(); err != nil && (explicit || !errors.Is(err, fs.ErrNotExist)) {
		return Config{}, fmt.Errorf("reading config %s: %w", path, err)
	}

	var c Config
	// UnmarshalExact rejects unknown keys, so a typo fails instead of being ignored.
	if err := v.UnmarshalExact(&c); err != nil {
		return Config{}, fmt.Errorf("parsing config %s: %w", path, err)
	}
	c.APIKey = Secret(os.Getenv(APIKeyEnv))
	if err := c.validate(); err != nil {
		return Config{}, fmt.Errorf("invalid config: %w", err)
	}
	return c, nil
}

func (c Config) validate() error {
	switch {
	case c.Model == "":
		return errors.New("model is empty")
	case c.Timeout <= 0:
		return fmt.Errorf("timeout %s must be positive", c.Timeout)
	case c.StateFile == "":
		return errors.New("state_file is empty")
	}
	return nil
}
