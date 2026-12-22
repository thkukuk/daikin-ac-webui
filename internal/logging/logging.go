// Package logging sets up the slog default logger.
//
// Records of level Error and above go to stderr, everything else to stdout.
// Container runtimes (podman/conmon with the journald log driver) map stdout
// to journal priority "info" and stderr to "err", so only real errors show up
// as errors there.
//
// When running directly under systemd (detected via JOURNAL_STREAM, which
// systemd sets whenever stdout/stderr is connected to the journal), each line
// is additionally prefixed with its syslog priority ("<N>", see
// systemd.exec(5) SyslogLevelPrefix=), so warnings and debug messages get
// their exact priority and "journalctl -p" filtering works. Outside of
// systemd no prefix is written, since a human reading a terminal has no use
// for a literal "<3>".
package logging

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"
)

// Setup installs the default logger writing to stdout/stderr at the given
// level.
func Setup(level slog.Level) {
	slog.SetDefault(slog.New(NewHandler(os.Stdout, os.Stderr, level)))
}

// NewHandler builds the slog.Handler Setup installs: records below
// slog.LevelError are written to out, all others to errOut.
func NewHandler(out, errOut io.Writer, level slog.Level) slog.Handler {
	opts := &slog.HandlerOptions{Level: level}
	return &splitHandler{
		mu:     &sync.Mutex{},
		prefix: underJournal(),
		out:    target{w: out, h: slog.NewTextHandler(out, opts)},
		err:    target{w: errOut, h: slog.NewTextHandler(errOut, opts)},
	}
}

// underJournal reports whether systemd connected our output to the journal.
// systemd sets JOURNAL_STREAM for every service with StandardOutput=journal
// or StandardError=journal (the default); see systemd.exec(5).
func underJournal() bool {
	return os.Getenv("JOURNAL_STREAM") != ""
}

// priority maps a slog level to the syslog priority systemd expects in a
// "<N>" line prefix: 3 err, 4 warning, 6 info, 7 debug.
func priority(l slog.Level) int {
	switch {
	case l >= slog.LevelError:
		return 3
	case l >= slog.LevelWarn:
		return 4
	case l >= slog.LevelInfo:
		return 6
	default:
		return 7
	}
}

type target struct {
	w io.Writer
	h slog.Handler
}

// splitHandler dispatches records to the stdout or stderr target by level.
// mu is shared with every handler derived via WithAttrs/WithGroup, so the
// prefix-then-record sequence can't be split by a concurrent log call.
type splitHandler struct {
	mu     *sync.Mutex
	prefix bool
	out    target
	err    target
}

func (h *splitHandler) pick(level slog.Level) target {
	if level >= slog.LevelError {
		return h.err
	}
	return h.out
}

func (h *splitHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.pick(level).h.Enabled(ctx, level)
}

func (h *splitHandler) Handle(ctx context.Context, r slog.Record) error {
	t := h.pick(r.Level)
	if !h.prefix {
		return t.h.Handle(ctx, r)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, err := fmt.Fprintf(t.w, "<%d>", priority(r.Level)); err != nil {
		return err
	}
	return t.h.Handle(ctx, r)
}

func (h *splitHandler) derive(f func(slog.Handler) slog.Handler) *splitHandler {
	return &splitHandler{
		mu:     h.mu,
		prefix: h.prefix,
		out:    target{w: h.out.w, h: f(h.out.h)},
		err:    target{w: h.err.w, h: f(h.err.h)},
	}
}

func (h *splitHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return h.derive(func(i slog.Handler) slog.Handler { return i.WithAttrs(attrs) })
}

func (h *splitHandler) WithGroup(name string) slog.Handler {
	return h.derive(func(i slog.Handler) slog.Handler { return i.WithGroup(name) })
}
