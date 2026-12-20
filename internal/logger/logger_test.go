package logger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Anthya1104/quorum-election-cli/internal/config"
	"github.com/sirupsen/logrus"
)

// restoreLogrus puts back the logrus output, level and formatter after the test.
func restoreLogrus(t *testing.T) {
	t.Helper()
	out := logrus.StandardLogger().Out
	level := logrus.GetLevel()
	formatter := logrus.StandardLogger().Formatter
	t.Cleanup(func() {
		logrus.SetOutput(out)
		logrus.SetLevel(level)
		logrus.SetFormatter(formatter)
	})
}

// captureStd swaps os.Stdout and os.Stderr for temp files until the test
// ends. The returned function reads what was written to each so far.
func captureStd(t *testing.T) func() (stdout, stderr string) {
	t.Helper()
	dir := t.TempDir()
	outFile, err := os.Create(filepath.Join(dir, "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	errFile, err := os.Create(filepath.Join(dir, "stderr"))
	if err != nil {
		outFile.Close()
		t.Fatal(err)
	}
	origOut, origErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = outFile, errFile
	t.Cleanup(func() {
		os.Stdout, os.Stderr = origOut, origErr
		outFile.Close()
		errFile.Close()
	})
	return func() (string, string) {
		o, err := os.ReadFile(outFile.Name())
		if err != nil {
			t.Fatal(err)
		}
		e, err := os.ReadFile(errFile.Name())
		if err != nil {
			t.Fatal(err)
		}
		return string(o), string(e)
	}
}

func TestInitLoggerOpenFailureLogsToStdoutOnly(t *testing.T) {
	restoreLogrus(t)
	t.Chdir(t.TempDir()) // no log/ directory, so the open fails
	read := captureStd(t)

	if err := InitLogger(config.LogLevelInfo); err != nil {
		t.Fatalf("InitLogger returned %v, want nil", err)
	}
	if logrus.StandardLogger().Out != os.Stdout {
		t.Errorf("logrus output is %v, want os.Stdout only", logrus.StandardLogger().Out)
	}
	logrus.Info("hello after failed open")

	stdout, stderr := read()
	if !strings.Contains(stdout, "hello after failed open") {
		t.Errorf("stdout %q does not contain the log line", stdout)
	}
	if strings.Contains(stdout+stderr, "Failed to write to log") {
		t.Errorf("unexpected write error; stdout %q, stderr %q", stdout, stderr)
	}
	lines := strings.Split(strings.TrimSuffix(stderr, "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("stderr has %d lines, want exactly one warning: %q", len(lines), stderr)
	}
	warning := lines[0]
	if !strings.Contains(warning, "could not open log file") ||
		!strings.Contains(warning, config.LogFilePath) ||
		!strings.Contains(warning, "no such file or directory") {
		t.Errorf("warning %q does not name the failure, the path and the error", warning)
	}
	if _, err := os.Stat(config.LogFilePath); !os.IsNotExist(err) {
		t.Errorf("log file exists after failed open: %v", err)
	}
}

func TestInitLoggerWritesToStdoutAndFile(t *testing.T) {
	restoreLogrus(t)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "log"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if err := os.WriteFile(config.LogFilePath, []byte("existing line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	read := captureStd(t)

	if err := InitLogger(config.LogLevelInfo); err != nil {
		t.Fatalf("InitLogger returned %v, want nil", err)
	}
	logrus.Info("hello to both")

	stdout, stderr := read()
	if !strings.Contains(stdout, "hello to both") {
		t.Errorf("stdout %q does not contain the log line", stdout)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
	data, err := os.ReadFile(config.LogFilePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "existing line\n") {
		t.Errorf("log file %q was not appended to", data)
	}
	if !strings.Contains(string(data), "hello to both") {
		t.Errorf("log file %q does not contain the log line", data)
	}
}

func TestSetLevelAcceptsMixedCase(t *testing.T) {
	restoreLogrus(t)
	for _, tc := range []struct {
		in   string
		want logrus.Level
	}{
		{"INFO", logrus.InfoLevel},
		{"Debug", logrus.DebugLevel},
		{"warn", logrus.WarnLevel},
	} {
		if err := setLevel(tc.in); err != nil {
			t.Errorf("setLevel(%q) = %v, want nil", tc.in, err)
			continue
		}
		if got := logrus.GetLevel(); got != tc.want {
			t.Errorf("setLevel(%q) set %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestSetLevelUnknownLeavesLevelUnchanged(t *testing.T) {
	restoreLogrus(t)
	logrus.SetLevel(logrus.WarnLevel)
	if err := setLevel("verbose"); err == nil {
		t.Fatal("setLevel(\"verbose\") = nil, want an error")
	}
	if got := logrus.GetLevel(); got != logrus.WarnLevel {
		t.Errorf("level = %v after unknown level, want %v", got, logrus.WarnLevel)
	}
}

func TestInitLoggerUnknownLevelReturnsError(t *testing.T) {
	restoreLogrus(t)
	t.Chdir(t.TempDir())
	captureStd(t)
	if err := InitLogger("verbose"); err == nil {
		t.Fatal("InitLogger(\"verbose\") = nil, want an error")
	}
}
