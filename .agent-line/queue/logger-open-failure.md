---
id: logger-open-failure
status: ready
created: 2026-12-18T22:40:00+08:00
dependsOn: []
merge: runner
---
## Goal

`InitLogger` in `internal/logger/logger.go` discards the error of
`os.OpenFile(config.LogFilePath, ...)`. When the open fails (for example the
binary runs from a directory without `log/`; a checkout itself has
`log/.gitkeep`), `file` is a nil `*os.File` and goes into
`io.MultiWriter(os.Stdout, file)`, so every log line is followed by a write
error. Reproduced with the built binary: running `version` from a directory
without `log/` prints "Failed to write to log, invalid argument" after the
normal output. `internal/logger` has no tests. Fix the open failure and add
tests. `InitLogger` is called once, from `cmd/main.go`, and `config.LogFilePath`
is the const `log/log_output.txt` (relative path).

## Acceptance criteria

1. When the log file cannot be opened, `InitLogger` sets logrus output to
   stdout only and returns nil. A log line then produces no write error. It
   prints exactly one warning line to stderr (not through logrus) saying the
   file could not be opened, with the path and the error; no other new output.
2. When the file can be opened, a log line is written to both stdout and the
   file, as today. The file is still opened with `O_CREATE|O_WRONLY|O_APPEND`
   and mode 0666.
3. `setLevel` accepts mixed case (`"INFO"`, `"Debug"`) and returns an error for
   an unknown level, leaving the current level unchanged. Behaviour of
   `InitLogger` for an unknown level (returns the error) stays.
4. New `internal/logger/logger_test.go`, package `logger`:
   - Uses `t.TempDir()` and `t.Chdir` (go.mod is Go 1.27.4, so `t.Chdir` is
     available), because the path is a const. One test chdirs into a temp
     directory without `log/` (open fails), one into a temp directory that
     has `log/` (open succeeds).
   - Captures stdout and stderr (for example by swapping `os.Stdout` and
     `os.Stderr` for pipes or temp files before calling `InitLogger`, and
     restoring them) and asserts criteria 1 and 2, including that the failure
     case output has no "Failed to write to log" and the warning appears once.
   - Each test restores logrus output, level and formatter (`t.Cleanup`) and
     closes any file it opened. Tests do not run in parallel.
5. `go test -race ./internal/logger/` passes and covers both branches of the
   open. `gofmt -l cmd internal` prints nothing and `go vet ./...` passes.
6. `readme.md`: the "Working-directory requirement" bullet (currently "A
   writable `log/` directory must exist wherever the application is
   launched.") is rewritten to match the new behaviour: console output always
   works; the log file `log/log_output.txt` is written only when a writable
   `log/` directory exists in the working directory, and otherwise the
   application prints one warning and logs to the console only. No other
   README text changes.
7. The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- Changing `config.LogFilePath` or any other part of `internal/config/config.go`
  (hold path).
- Creating the `log/` directory, log rotation, making the path configurable.
- The log format and level policy, other packages, and any change in
  `cmd/main.go`.
- Closing the log file on exit (the file stays open for the process lifetime).
