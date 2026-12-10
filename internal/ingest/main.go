// Command ingest is the webhook ingestion API. PR-02 skeleton: config → pool →
// ping → print "db ok". HTTP server + graceful shutdown arrive in PR-03.
package main

// Contract (PR-02 — you implement):
//   - config.Load(); on error log + os.Exit(1).
//   - slog.SetDefault(JSON handler at the configured level).
//   - ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM); defer stop().
//   - pool := storage.NewPool(ctx, cfg.DatabaseURL); defer pool.Close().
//   - fmt.Println("db ok").  (verify: `go run ./cmd/ingest` prints db ok;
//     `DATABASE_URL= go run ./cmd/ingest` fails fast, exit 1.)
func main() {
	panic("TODO(PR-02): wire config -> slog -> storage.NewPool -> print \"db ok\"")
}