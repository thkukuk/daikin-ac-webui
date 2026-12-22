package logging

import (
	"bytes"
	"log/slog"
	"strings"
	"sync"
	"testing"
)

func TestSplitsByLevel(t *testing.T) {
	t.Setenv("JOURNAL_STREAM", "")

	var out, errOut bytes.Buffer
	log := slog.New(NewHandler(&out, &errOut, slog.LevelDebug)).With("k", "v")
	log.Debug("dbg")
	log.Info("info")
	log.Warn("warn")
	log.Error("boom")

	for _, msg := range []string{"msg=dbg", "msg=info", "msg=warn"} {
		if !strings.Contains(out.String(), msg) {
			t.Errorf("stdout missing %q: %s", msg, out.String())
		}
		if strings.Contains(errOut.String(), msg) {
			t.Errorf("stderr unexpectedly contains %q", msg)
		}
	}
	if !strings.Contains(errOut.String(), "msg=boom") || !strings.Contains(errOut.String(), "k=v") {
		t.Errorf("stderr missing error record: %s", errOut.String())
	}
	if strings.Contains(out.String(), "msg=boom") {
		t.Errorf("stdout unexpectedly contains error record")
	}
	if strings.Contains(out.String()+errOut.String(), "<") {
		t.Errorf("unexpected priority prefix outside systemd")
	}
}

func TestRespectsLevel(t *testing.T) {
	var out, errOut bytes.Buffer
	slog.New(NewHandler(&out, &errOut, slog.LevelWarn)).Info("hidden")
	if out.Len() != 0 {
		t.Errorf("info logged despite warn level: %s", out.String())
	}
}

func TestUnderJournalPrefixesPriority(t *testing.T) {
	t.Setenv("JOURNAL_STREAM", "42:1337")

	cases := []struct {
		logFunc  func(l *slog.Logger, msg string, args ...any)
		priority string
		stderr   bool
	}{
		{(*slog.Logger).Debug, "<7>", false},
		{(*slog.Logger).Info, "<6>", false},
		{(*slog.Logger).Warn, "<4>", false},
		{(*slog.Logger).Error, "<3>", true},
	}
	for _, tc := range cases {
		var out, errOut bytes.Buffer
		tc.logFunc(slog.New(NewHandler(&out, &errOut, slog.LevelDebug)), "msg")
		got, other := out.String(), errOut.String()
		if tc.stderr {
			got, other = other, got
		}
		if !strings.HasPrefix(got, tc.priority) {
			t.Errorf("output %q does not start with %q", got, tc.priority)
		}
		if other != "" {
			t.Errorf("unexpected output on other stream: %q", other)
		}
	}
}

func TestUnderJournalConcurrentWritesStayPaired(t *testing.T) {
	t.Setenv("JOURNAL_STREAM", "42:1337")

	var buf bytes.Buffer
	// Same writer for both streams to check the shared mutex.
	logger := slog.New(NewHandler(&buf, &buf, slog.LevelDebug)).With("worker", "shared")

	var wg sync.WaitGroup
	for range 50 {
		wg.Add(2)
		go func() { defer wg.Done(); logger.Info("info line") }()
		go func() { defer wg.Done(); logger.Error("error line") }()
	}
	wg.Wait()

	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		switch {
		case strings.HasPrefix(line, "<6>") && strings.Contains(line, "info line"):
		case strings.HasPrefix(line, "<3>") && strings.Contains(line, "error line"):
		default:
			t.Errorf("malformed line: %q", line)
		}
	}
}
