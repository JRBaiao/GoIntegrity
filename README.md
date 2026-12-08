# GoIntegrity

A lightweight, cross-platform file integrity monitor written in Go. GoIntegrity creates a SHA-256 baseline, verifies regular files against it, and records timestamped security alerts. It is a defensive CLI tool and a beginner-friendly cybersecurity portfolio project, with no external Go dependencies.

See the [verified results and screenshots](#verified-results-and-screenshots) for a captured test run and file-change demonstration.

## Features

- Recursive, streaming SHA-256 hashing with file size, permission, and modification-time metadata.
- `UNCHANGED`, `MODIFIED`, `DELETED`, `NEW`, and `PERMISSION_CHANGED` classifications.
- Periodic monitoring with configurable intervals, state-based alert suppression, and graceful Ctrl+C / SIGTERM shutdown.
- JSON baselines and reports, plus append-only JSON Lines security logs.
- Explicitly approved baseline updates, atomic file replacement where the OS supports it, and private state files.
- Symlink skipping, confined file opens, inaccessible-file reporting, and automatic state-directory exclusions.
- Unit and integration tests using temporary directories; optional Docker deployment.

## Architecture

```mermaid
flowchart TD
    CLI[cmd/gointegrity → internal/cli] --> Scanner[scanner: directory traversal]
    Scanner --> Hashing[hashing: streaming SHA-256]
    CLI --> Baseline[baseline: validated inventory]
    CLI --> Monitor[monitor: periodic scans and alert state]
    Monitor --> Compare[reports: baseline comparison]
    CLI --> Compare
    Compare --> Alerts[alerts: severity classification]
    Baseline --> Storage[storage: private JSON and writer lock]
    Compare --> Storage
    Alerts --> Log[logs/security.log: JSON Lines]
    Storage --> JSON[data/baseline.json and reports/latest.json]
```

The shared `internal/model` package defines JSON records. `main.go` handles process signals and exit status; `internal/cli` wires the other packages together. Scanning is sequential to keep behavior easy to understand.

```text
cmd/gointegrity/main.go
internal/
  alerts/      Severity mapping and JSON Lines logging
  baseline/    Baseline creation, validation, and persistence
  cli/         Command parsing, confirmation, and terminal output
  hashing/     Streaming SHA-256
  model/       Shared records and event constants
  monitor/     Periodic scans and alert-state tracking
  reports/     Comparison and structured reports
  scanner/     Directory traversal and file metadata
  storage/     Private state files, atomic replacement, writer lock
data/          Generated baseline; contents ignored by Git
logs/          Generated security log; contents ignored by Git
reports/       Generated latest report; contents ignored by Git
testfiles/     Controlled demonstration fixtures
docs/          Development walkthrough, screenshots, and test evidence
```

## Technology stack

Go 1.24 or newer, SHA-256, JSON, Go's `testing` package, and optional Docker. The implementation uses only the standard library, including `crypto/sha256`, `encoding/json`, `io`, `io/fs`, `os`, `path/filepath`, `flag`, `time`, and `os/signal`. Go 1.24 is required for `os.Root`, which confines file opens to the monitored directory tree.

## Build and install

Install Go, then open a terminal in this repository. No dependency download or `go.sum` is needed.

**macOS and Linux**

```sh
go build -o bin/gointegrity ./cmd/gointegrity
./bin/gointegrity version
./bin/gointegrity init --path ./testfiles
./bin/gointegrity scan
```

**Windows (PowerShell)**

```powershell
go build -o bin/gointegrity.exe ./cmd/gointegrity
.\bin\gointegrity.exe version
.\bin\gointegrity.exe init --path .\testfiles
.\bin\gointegrity.exe scan
```

To install into Go's binary directory on any platform, use `go install ./cmd/gointegrity`. Add that directory to your `PATH` to use the commands below directly. For local execution without installation, `go run ./cmd/gointegrity help` also works; use the built binary when you need the exact exit code, since `go run` wraps program failures.

## CLI usage

| Command | Behavior |
| --- | --- |
| `gointegrity init --path ./files` | Create the first baseline; refuse to overwrite one |
| `gointegrity scan` | Compare files, log changes, and save a report |
| `gointegrity scan --json` | Emit the report as JSON on stdout |
| `gointegrity monitor --interval 10s` | Scan immediately, then every 10 seconds |
| `gointegrity report` | Display the latest saved report without rescanning |
| `gointegrity report --json` | Display the latest saved JSON report |
| `gointegrity update` | Require the exact answer `yes` before replacing the baseline |
| `gointegrity update --yes` | Explicitly approve replacement in a script |
| `gointegrity help` | Show commands and common flags |
| `gointegrity version` | Show the version |

Flags follow the command. Quote paths containing spaces. Monitoring intervals use Go durations such as `500ms`, `10s`, or `1m`; the value must be positive. Scans never overlap. If scanning takes longer than the interval, pending ticks are coalesced by Go's ticker.

All stateful commands accept `--state-dir DIR`, defaulting to the current working directory. For example:

```sh
gointegrity init --path ./files --state-dir ./fim-state
gointegrity scan --state-dir ./fim-state
gointegrity monitor --interval 30s --state-dir ./fim-state
```

Use the same state directory on every command. The baseline stores the absolute monitored directory, so later scans do not need `--path`. Moving the monitored tree requires a new baseline in a separate state directory. A baseline is local to the filesystem and OS that created it.

The `data`, `logs`, and `reports` directories **inside the state directory are reserved for application state** and are excluded in their entirety. Do not put files you intend to monitor there. Choosing a separate state directory avoids conflicts with a monitored application's own `data` directory. Monitoring a reserved directory itself is rejected. Original exclusions remain in the baseline when state is relocated.

Exit codes:

| Code | Meaning |
| --- | --- |
| `0` | Successful command; for `scan`, no changes or scan errors |
| `1` | Invalid arguments, operational failure, or incomplete `scan` |
| `2` | Completed `scan` found integrity changes |

An incomplete scan returns `1` even if it also found changes. `report` returns `0` when it successfully displays historical results; inspect `scan_errors` for the status of that saved scan. Monitoring continues through individual file errors and exits successfully when interrupted; fatal root, storage, or logging failures stop it with `1`. A missing or unreadable monitored root is a fatal error, never a mass-deletion alert.

## Detection and alerts

| Event | Meaning | Severity |
| --- | --- | --- |
| `UNCHANGED` | Content hash and permissions match | No alert |
| `NEW` | A regular file is absent from the baseline | `INFO` |
| `PERMISSION_CHANGED` | Recorded permission bits differ | `MEDIUM` |
| `MODIFIED` | A recorded SHA-256 differs | `HIGH` |
| `DELETED` | A recorded file is absent from a successfully scanned location | `HIGH` |

A file can produce both modification and permission events. Modification time and size are collected as metadata; a timestamp-only change does not cause a content alert. Ownership, directory permissions, ACLs, extended attributes, and symlink contents are outside the initial version's scope.

Example terminal output (digest values abbreviated here):

```text
2026-12-08T12:00:00Z | scanned=3 unchanged=1 modified=1 deleted=1 new=1 permissions=0 errors=0
2026-12-08T12:00:00Z [HIGH] MODIFIED "config.txt": sha256 changed from ... to ...
2026-12-08T12:00:00Z [HIGH] DELETED "obsolete.txt": previously recorded regular file is missing
2026-12-08T12:00:00Z [INFO] NEW "new.txt": new regular file; sha256=... permissions=-rw-------
```

Alerts are stored in `logs/security.log`, one JSON object per line:

```json
{"timestamp":"2026-12-08T12:00:00Z","path":"obsolete.txt","event":"DELETED","severity":"HIGH","details":"previously recorded regular file is missing"}
```

The log is created on the first alert. Paths and details are JSON escaped to prevent newline injection; terminal paths are quoted. All recorded times use UTC. Severity mapping lives in `internal/alerts.DefaultSeverity` so a future policy can replace it; configuration is not implemented yet.

Each explicit `scan` logs its findings. Within one monitoring session, identical path/event/detail states are logged once. A different hash, a different permission value, or recurrence after recovery produces another alert. Unreadable intervals preserve the previous alert state. Suppression resets when monitoring restarts. Every scan still saves a full report of all current deviations, including suppressed alerts.

Monitoring always compares against the original baseline. Removing an unbaselined new file clears its `NEW` state; it does not produce a baseline `DELETED` event. Changes that occur and revert between scans can be missed.

## Reports and baseline approval

`reports/latest.json` contains the scan timestamp, monitored directory, summary counts, per-file results, security alerts, and scan errors. Counts of successfully hashed files exclude unreadable files and deleted baseline entries. Permission and content counts can overlap. Empty result arrays are valid for an empty directory.

The latest report is replaced after every scan; the security log retains alert history. Archive reports externally if historical snapshots are required. `report` displays the saved timestamp even after an `update`; it remains the last scan until you run another scan.

Before approving changes, investigate the report and compare files against a trusted source:

```sh
gointegrity scan
gointegrity report --json
gointegrity update
# Type yes only after reviewing the changes.
gointegrity scan
```

Baseline creation and updates fail if any file cannot be scanned, preserving the previous baseline. Changes detected during normal scanning never update the baseline. State JSON is encoded into a private temporary file, synced, closed, and renamed in the same directory. Rename atomicity depends on the OS/filesystem; directory-entry durability across power loss is not guaranteed.

## Controlled demonstration

Use copies of the supplied fixtures so the original samples remain available.

**macOS and Linux**

```sh
mkdir -p demo/files
cp testfiles/* demo/files/
./bin/gointegrity init --path ./demo/files --state-dir ./demo/state
printf '\nchanged setting\n' >> demo/files/config.txt
rm demo/files/obsolete.txt
printf 'new file\n' > demo/files/new.txt
chmod 600 demo/files/notes.txt
./bin/gointegrity scan --state-dir ./demo/state
# Expected exit code: 2. Inspect all four change categories.
./bin/gointegrity monitor --interval 2s --state-dir ./demo/state
# In another terminal, modify config.txt again. Stop monitoring with Ctrl+C.
```

**Windows (PowerShell)**

```powershell
New-Item -ItemType Directory -Force demo\files | Out-Null
Copy-Item testfiles\* demo\files\
.\bin\gointegrity.exe init --path .\demo\files --state-dir .\demo\state
Add-Content demo\files\config.txt 'changed setting'
Remove-Item demo\files\obsolete.txt
Set-Content demo\files\new.txt 'new file'
.\bin\gointegrity.exe scan --state-dir .\demo\state
$LASTEXITCODE # 2
.\bin\gointegrity.exe monitor --interval 2s --state-dir .\demo\state
```

Windows does not expose Unix permission bits in the same way. Permission detection is limited to the mode information returned by Go; it does not inspect Windows ACLs. The Unix demo assumes `notes.txt` initially has mode `0644`; use `chmod 644 demo/files/notes.txt` **before** `init` if needed.

## Testing

```sh
go test ./...
go test -race ./...
go test -cover ./...
go vet ./...
go build -o bin/gointegrity ./cmd/gointegrity
```

Tests cover known SHA-256 vectors, read errors and cancellation, recursive and empty scans, modifications, deletions, additions, permissions, invalid paths, symlink skipping and replacement, inaccessible files/subtrees, baseline JSON, atomic-write failure preservation, private logs, exclusive state locks, CLI approval and reporting, and monitor suppression/recovery. Temporary directories keep tests away from your files. Unix permission tests skip when the process can bypass mode restrictions; synthetic error tests still verify that unreadability is never misreported as deletion. Symlink tests may skip if the OS does not permit creating links.

The GitHub Actions workflow runs tests, vet, and builds on Linux, macOS, and Windows, plus race detection on Linux.

### Verified results and screenshots

Verified locally on **8 December 2026**, using **Go 1.27.2 on macOS arm64**. The demonstration used copies of the sample files in an isolated temporary directory, plus one unchanged control file. The temporary directory was removed afterward; the original `testfiles` were left unchanged.

| Check | Observed result |
| --- | --- |
| `go test -count=1 -race -cover ./...` | Passed; fresh execution with race detection and coverage |
| `go vet ./...` | Passed; no findings |
| Initial baseline and clean scan | Four files recorded; four `UNCHANGED`; exit code `0` |
| Controlled changes | One `MODIFIED`, one `DELETED`, one `NEW`, one `PERMISSION_CHANGED`, and one `UNCHANGED`; no scan errors; expected exit code `2` |
| Continuous monitoring | Identical alerts suppressed across repeated scans; a second content change generated a fresh alert |
| Interruption | SIGINT stopped monitoring with exit code `0` and released the writer lock |
| Baseline protection and approval | Scanning and monitoring preserved the baseline; declining an update preserved it; explicitly approving an update produced a clean subsequent scan |

The screenshots show real captured command output rendered in a terminal-style viewer. The capture harness adds the `[exit code: ...]` annotations. Raw transcripts and the JSON results are linked below each image.

**Automated tests and static analysis**

![Passing Go tests with race detection, package coverage, and a successful go vet run](docs/screenshots/automated-tests.png)

[Read the complete automated-check transcript](docs/testing/automated-tests.txt).

**Baseline creation and file-change detection**

The clean scan is followed by controlled content, deletion, creation, and permission changes. Exit code `2` confirms a completed scan with detected changes.

![Baseline creation, a clean scan, and detection of modified, new, permission-changed, and deleted files](docs/screenshots/integrity-detection.png)

[Read the detection transcript](docs/testing/integrity-detection.txt) · [Inspect the scan report](docs/testing/scan-report.json).

**Continuous monitoring and graceful shutdown**

The repeated summary lines have no repeated alerts. A second modification produces a new `HIGH` alert, followed by a clean interruption.

![Periodic monitoring suppresses identical alerts, detects a second modification, and stops gracefully](docs/screenshots/monitoring.png)

[Read the monitoring transcript](docs/testing/monitoring.txt) · [Review the demo assertions](docs/testing/demo-results.json) · [Read the baseline-approval transcript](docs/testing/baseline-approval.txt).

## Docker (optional)

```sh
docker build -t gointegrity .
docker volume create gointegrity-state
docker run --rm \
  --mount type=bind,source="$(pwd)/testfiles",target=/watch,readonly \
  --mount type=volume,source=gointegrity-state,target=/state \
  gointegrity init --path /watch
docker run --rm \
  --mount type=bind,source="$(pwd)/testfiles",target=/watch,readonly \
  --mount type=volume,source=gointegrity-state,target=/state \
  gointegrity monitor --interval 10s
```

The final image contains only the static binary, runs as UID/GID `65532`, and uses `/state` as its working directory. The named volume preserves state between containers. On Windows PowerShell, use `${PWD}/testfiles` for the source path and place the command on one line (or use PowerShell continuations). The container user needs read/traverse permission on the watched files. Keep the watched mount read-only; state needs write access. Linux container permission semantics apply even when Docker runs on macOS or Windows.

## Security considerations and limitations

- **SHA-256 does not authenticate the baseline.** Anyone who can replace it can conceal changes. Generate it from a trusted state, restrict access to the state directory, and keep a trusted offline copy. Digital signatures are future work.
- Use a trusted, access-controlled state directory. New state subdirectories use mode `0700`; baseline, report, lock, and log files use `0600` where supported. Existing directory permissions are not changed. POSIX modes do not substitute for Windows ACLs.
- Symlinks and special files are skipped. A previously recorded file replaced by a symlink, directory, or special file is reported as an unverifiable scan error, rather than a deletion. A symlink used as the monitored root is rejected; parent path aliases are canonicalized.
- `os.Root` confines opened files to the tree. Before/after identity and metadata checks catch common file-replacement and concurrent-write races. A scan is not an atomic filesystem snapshot: a hostile writer can evade polling or restore metadata, and this tool does not prevent tampering. Hard links, mount points, and files accessible through multiple names remain subject to normal filesystem semantics.
- Unreadable files/subtrees generate scan errors while other files continue. No deletion is inferred for an inaccessible path. A newly inaccessible unbaselined file also creates an error. Initial symlinks are skipped without errors.
- The application never writes monitored file content or permissions. Its only filesystem mutations are its state directories, lock, baseline, log, and reports. Do not run it with elevated privileges unless your monitoring requirements call for that access.
- One writer per state directory is enforced by `data/.gointegrity.lock`. Normal exits release it. After a crash or force-kill, first verify no GoIntegrity process uses that state, then remove only that stale lock and retry. Locks and replacement are intended for a local filesystem; network filesystem guarantees vary.
- Alerts indicate a difference, not proof that the change was malicious. Review before using `update` or `--yes`. A baseline cannot be used while its writer lock is held by another scan/monitor/update; historical reports can still be read.
- File hashes and paths can reveal sensitive metadata. State is plaintext. There is no log rotation, report archive, remote delivery, or alert-state persistence across process restarts. Disk exhaustion, audit-log tampering, availability monitoring, and filesystem snapshot coordination require external controls.

## Development phases and Go concepts

See [the development walkthrough](docs/development.md) for a guided reading order and explanations.

| Phase | Implementation | Go concepts |
| --- | --- | --- |
| 1 — Fundamentals | Hashing, recursive scanning, metadata, JSON baseline | Packages, structs, maps, readers, loops, error returns, `defer`, JSON tags |
| 2 — Integrity detection | Snapshot comparison, event classification, CLI output | Map lookups, slices, sorting, functions, `flag`, formatted output |
| 3 — Security monitoring | Periodic scans, severity mapping, JSON Lines logs | Context cancellation, tickers, channels, `select`, signals, append mode |
| 4 — Reporting and testing | Reports, partial-scan safety, unit/integration tests | JSON encoding/decoding, table tests, `t.TempDir`, testable interfaces |
| 5 — Deployment and documentation | CLI build, container, cross-platform CI, demo | Module builds, linker version injection, static binaries, exit codes |

## Future improvements

The initial version intentionally leaves these unimplemented: web dashboard, `fsnotify` events, email/webhook delivery, SQLite/PostgreSQL storage, concurrent scanning, digitally signed baselines, REST APIs, SIEM integration, configurable severity policies, and AWS S3 monitoring. Separate scanning, comparison, storage, and notification packages provide places to add them without changing the CLI's core responsibilities.

## License

MIT. See [LICENSE](LICENSE).
