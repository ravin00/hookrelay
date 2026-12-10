// Package config loads runtime configuration from the environment only.
// No flags, no files: 12-factor style.
package config

type Config struct {
	DatabaseURL string // required
	LogLevel    string // optional: debug|info|warn|error (default info)
}

// Load reads and validates the environment.
//
// Contract (PR-02 — you implement):
//   - DatabaseURL = os.Getenv("DATABASE_URL"); if empty, return a non-nil error
//     that NAMES the variable (fail fast), e.g. fmt.Errorf("config: DATABASE_URL is required").
//   - LogLevel = os.Getenv("LOG_LEVEL"), defaulting to "info" when unset.
//   - On success return the populated Config and nil.
//
// See config_test.go for the behaviour the tests expect.
func Load() (Config, error) {
	panic("TODO(PR-02): read + validate env (DATABASE_URL required, LOG_LEVEL default info)")
}
