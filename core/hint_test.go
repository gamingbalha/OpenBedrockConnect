package core

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
)

// recordHandler keeps every record it handles.
type recordHandler struct {
	mu   sync.Mutex
	recs []slog.Record
}

func (h *recordHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h *recordHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.recs = append(h.recs, r.Clone())
	return nil
}
func (h *recordHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *recordHandler) WithGroup(string) slog.Handler      { return h }

func TestHintHandler(t *testing.T) {
	cases := []struct{ err, want string }{
		{"handle *packet.Login: parse login request: validate identity data: DisplayName must not be empty or longer than 16 characters, but got 0 characters", HintNotSignedIn},
		{"server outdated", HintConsoleNewer},
		{"client outdated", HintConsoleOlder},
		{"incompatible protocol version: expected 2225, got 2300", HintConsoleNewer},
		{"incompatible protocol version: expected 2225, got 2100", HintConsoleOlder},
		{"some other error", ""},
	}
	for _, c := range cases {
		rec := &recordHandler{}
		got := ""
		log := slog.New(newHintHandler(rec, func(h string) { got = h }))
		log.Error("listener error", "error", errors.New(c.err))
		if got != c.want {
			t.Errorf("%q: hint %q, want %q", c.err, got, c.want)
		}
		if len(rec.recs) == 0 {
			t.Fatalf("%q: nothing logged", c.err)
		}
		if c.want != "" && rec.recs[0].Message != c.want {
			t.Errorf("%q: logged %q, want the hint", c.err, rec.recs[0].Message)
		}
	}
}

func TestHintHandlerKeepsAttrs(t *testing.T) {
	rec := &recordHandler{}
	log := slog.New(newHintHandler(rec, nil)).With("src", "listener")
	log.Error("x", "error", errors.New("client outdated"))
	if len(rec.recs) == 0 || rec.recs[0].Message != HintConsoleOlder || rec.recs[0].Level != slog.LevelWarn {
		t.Fatalf("records %v", rec.recs)
	}
}
