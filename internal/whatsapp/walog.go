package whatsapp

import (
	"fmt"
	"log/slog"

	waLog "go.mau.fi/whatsmeow/util/log"
)

// newWALogger maps whatsmeow logs onto slog.
//
// Debug output is dropped deliberately: whatsmeow logs QR payloads at debug level,
// and QR codes must never reach ordinary logs. Use the adapter's own debug lines.
type waLogger struct {
	l *slog.Logger
}

func newWALogger(l *slog.Logger) waLog.Logger {
	return waLogger{l: l}
}

func (w waLogger) Debugf(string, ...any) {}

func (w waLogger) Infof(msg string, args ...any) {
	w.l.Info(fmt.Sprintf(msg, args...), "component", "whatsmeow")
}

func (w waLogger) Warnf(msg string, args ...any) {
	w.l.Warn(fmt.Sprintf(msg, args...), "component", "whatsmeow")
}

func (w waLogger) Errorf(msg string, args ...any) {
	w.l.Error(fmt.Sprintf(msg, args...), "component", "whatsmeow")
}

func (w waLogger) Sub(module string) waLog.Logger {
	return waLogger{l: w.l.With("module", module)}
}

var _ waLog.Logger = waLogger{}
