# Development walkthrough

Read this alongside the source and tests. The project implements all five phases; this guide explains the progression so you can rebuild or extend it yourself.

## Phase 1 — Fundamentals

Start with `internal/model/model.go`. A Go `struct` groups related values; exported fields have capitalized names. Backtick JSON tags choose the field names written to disk. A `map[string]File` uses a relative path as a key so later lookups are straightforward.

`internal/hashing/hash.go` accepts an `io.Reader`, an interface implemented by files and in-memory readers. A fixed-size buffer feeds `crypto/sha256` in chunks, so memory use does not grow with file size. Returning `(string, error)` makes read failures explicit. The function checks `context.Context` between reads so a large scan can stop when canceled; it cannot interrupt a kernel read that is already blocked.

`internal/scanner/scanner.go` validates the root, opens an `os.Root`, and calls `fs.WalkDir`. Directory entries identify symlinks without following them. Regular files are opened inside the confined root, checked for identity, hashed, and checked again. `defer file.Close()` releases the file even when an early return handles an error. Every recorded filename uses a portable, root-relative forward-slash path; the root itself is absolute.

An unreadable file adds a `ScanError` to the snapshot. It does not terminate the whole walk. A fatal root failure is returned to the caller. This distinction is essential: a partial inventory must never be treated as evidence that all unreadable files disappeared.

`internal/baseline` creates an inventory only from a complete scan. `internal/storage` encodes JSON to a temporary file with private permissions and renames it into place after syncing. Loading rejects malformed JSON, unknown fields, unsupported versions, and invalid file records. Validation catches mistakes; it does not authenticate the baseline.

Try `go test ./internal/hashing ./internal/scanner ./internal/baseline`.

## Phase 2 — Integrity detection

Read `internal/reports.Compare`. A map lookup has two results: `value, exists := files[path]`. This distinguishes an absent file from a record containing zero values. Comparison takes the union of baseline and current paths, sorts them, then checks content and permission changes independently.

New and deleted files are set differences. Missing files under a scan error remain unknown. Replaced non-regular paths also remain unverifiable. A matching hash and permissions means `UNCHANGED`, even if the modification timestamp changed. A file can be both `MODIFIED` and `PERMISSION_CHANGED`, so summary counts are not mutually exclusive.

`internal/cli` uses one `flag.FlagSet` per command. Formatting paths with `%q` makes control characters visible instead of executing them in the terminal. The CLI interprets an error, a change, and a clean scan as different exit codes; the library packages return values and errors without exiting the process.

Try changing a copied sample and running `scan --json`. Read `internal/cli/cli_test.go` for the full create, scan, reject-update, approve-update workflow.

## Phase 3 — Security monitoring

`internal/alerts.DefaultSeverity` maps event types to severity without coupling policy to scanning. The log uses `json.Encoder` in append mode: one object per line, with embedded filename newlines safely escaped.

`internal/monitor.Run` receives functions for scanning and publishing results. Function parameters keep the scheduling code independent of CLI output and make it easy to test without touching real user files. A `time.Ticker` provides scan opportunities. `select` waits for either a tick or a cancellation signal; scans run one at a time.

`cmd/gointegrity/main.go` converts Ctrl+C and SIGTERM into a canceled context. The first scan happens immediately. Individual scan errors are included in reports and monitoring continues; fatal scan or write errors stop the process.

`monitor.Tracker` keeps the last observed deviation for each path/event pair. Timestamps are excluded from equality: every scan has a new time, but that alone should not repeat an alert. Recovery clears the active state. Errors preserve it because the file's state is unknown. A later changed hash or recurrence creates a fresh alert. The report still contains every currently detected deviation.

The CLI uses a short-lived goroutine and channel while waiting for an update confirmation, so cancellation can stop the command even while input is waiting. The monitor itself does not scan files concurrently.

Try `go test ./internal/monitor ./internal/alerts`.

## Phase 4 — Reporting and testing

The report includes a summary for quick reading and full results, alerts, and errors for programmatic inspection. `reports.Save` reuses the same private atomic-write helper as baselines. `report` reads this saved JSON without rescanning; its timestamp tells you how recent the evidence is.

Tests use the standard `testing` package. `t.TempDir()` creates isolated directories and arranges cleanup. `t.Helper()` attributes helper failures to the calling test. Table tests run related inputs without duplicating test code. Integration tests connect real scanner, comparison, storage, and command handling rather than mocking every package.

Some environments run tests as root or restrict symlink creation. Permission tests skip when mode `0000` is still readable; synthetic comparison tests always exercise unreadable-subtree handling. Windows tests cover the supported mode behavior without pretending that Unix modes represent ACLs.

`internal/storage` also tests that a failed encode preserves the old JSON and that a second writer cannot acquire the state lock. The lock prevents cooperating CLI processes from racing to replace a baseline without confirmation. It is not a defense against an attacker who controls the state directory.

Run `go test ./...`, then `go test -race ./...` and `go vet ./...`.

## Phase 5 — Deployment and documentation

Build the executable with `go build -o bin/gointegrity ./cmd/gointegrity`. `main.version` can be set with `-ldflags '-X main.version=v1.0.0'`. The CLI returns an integer status; only `main` calls `os.Exit`, after releasing signal resources. Normal command returns execute deferred lock cleanup.

The multi-stage Dockerfile compiles a static binary, then copies it into an empty runtime image. A non-root identity reads a read-only watch mount and writes to a separate state volume. The GitHub Actions workflow builds and tests across the three desktop platforms. The demo uses copies of fixtures so practice changes are limited to a directory created for the exercise.

Keep production concerns separate from learning exercises: the current tool detects baseline differences, but does not prevent changes, authenticate baselines, inspect ACLs, or provide a transactional filesystem snapshot. Those limitations inform the extension points described in the README.
