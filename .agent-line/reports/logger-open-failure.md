---
item: logger-open-failure
result: done
---
## Summary

`InitLogger` now checks the error of `os.OpenFile`. When the open fails, it
prints one warning line to stderr with the path and the error, sends logrus
output to stdout only and returns nil, so log lines no longer produce
"Failed to write to log". When the open succeeds, output goes to stdout and
the file as before (same flags and mode). `setLevel` is unchanged; it already
lower-cased the level and left the level untouched on an error, and it is now
covered by tests. New `internal/logger/logger_test.go` covers both branches of
the open, mixed-case and unknown levels, and `InitLogger` with an unknown
level. The readme's "Working-directory requirement" bullet describes the new
behaviour.

## Tests run

- `go test -race -count=1 ./internal/logger/`: pass, 100.0% statement coverage
- `gofmt -l cmd internal`: prints nothing; `go vet ./...`: pass
- Built binary run as `version` from a directory without `log/`: one warning
  line, the version line, no write error, exit 0
- Full check of `docs/night-runner.md` section 4.1 on the tip: see the pull
  request body

## Questions
