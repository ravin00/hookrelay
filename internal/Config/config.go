package config // loads the runtime configurations from the environment only

type config struct {
	DatabaseURL string // required
	LogLevel string // optional:debug|info|warn|error (default info)
}




// Load reads and validates the environment.
//
// Contract (PR-02 — you implement):
//   - DatabaseURL = os.Getenv("DATABASE_URL"); if empty, return a non-nil error
//     that NAMES the variable (fail fast), e.g. fmt.Errorf("config: DATABASE_URL is required").
//   - LogLevel = os.Getenv("LOG_LEVEL"), defaulting to "info" when unset.
//   - On success return the populated Config and nil.

func Load () (Config, error) {
	panic("DB url is required. This part is completed in the 2 PR")
}