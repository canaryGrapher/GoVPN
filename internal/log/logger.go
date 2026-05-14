// Package log wires zerolog as the project-wide logger.
// All output is NDJSON on stdout: timestamp, level, plus per-call fields.
package log

import (
	"os"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// Init configures the global zerolog instance.
func Init(level string) {
	// Use short JSON field names — matches the example log in the report
	// and the patterns the demo scripts grep for.
	zerolog.TimeFieldFormat = time.RFC3339Nano
	zerolog.TimestampFieldName = "ts"
	zerolog.MessageFieldName = "msg"
	zerolog.SetGlobalLevel(parseLevel(level))
	log.Logger = zerolog.New(os.Stdout).With().Timestamp().Logger()
}

// L returns the global logger.
func L() *zerolog.Logger {
	return &log.Logger
}

func parseLevel(s string) zerolog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return zerolog.DebugLevel
	case "warn":
		return zerolog.WarnLevel
	case "error":
		return zerolog.ErrorLevel
	default:
		return zerolog.InfoLevel
	}
}
