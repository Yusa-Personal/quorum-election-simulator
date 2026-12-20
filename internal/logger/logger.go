package logger

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Anthya1104/quorum-election-cli/internal/config"
	"github.com/sirupsen/logrus"
)

// InitLogger sends logrus output to stdout and to config.LogFilePath. When
// the log file cannot be opened, it prints one warning to stderr and logs to
// stdout only.
func InitLogger(level string) error {
	var out io.Writer = os.Stdout
	file, err := os.OpenFile(config.LogFilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: could not open log file %s: %v; logging to console only\n", config.LogFilePath, err)
	} else {
		out = io.MultiWriter(os.Stdout, file)
	}
	logrus.SetOutput(out)

	if err := setLevel(level); err != nil {
		return err
	}
	logrus.SetFormatter(&logrus.TextFormatter{
		FullTimestamp: true,
	})
	return nil
}

func setLevel(level string) error {
	lvl, err := logrus.ParseLevel(strings.ToLower(level))
	if err != nil {
		return err
	}

	logrus.SetLevel(lvl)
	return nil
}
