package core

import (
	"context"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
)

// Plain-language hints for the join failures a console owner can fix.
const (
	HintNotSignedIn  = "A console tried to join without being signed in to a Microsoft account. Sign in to Minecraft on the console and try again."
	HintConsoleNewer = "Minecraft on a console is newer than this version of Open Bedrock Connect supports. Update Open Bedrock Connect."
	HintConsoleOlder = "Minecraft on a console is older than this version of Open Bedrock Connect supports. Update Minecraft on the console."
)

var protocolMismatch = regexp.MustCompile(`incompatible protocol version: expected (\d+), got (\d+)`)

// hintFor maps a library error text to a hint, or "".
func hintFor(text string) string {
	switch {
	case strings.Contains(text, "DisplayName must not be empty"):
		return HintNotSignedIn
	case strings.Contains(text, "server outdated"):
		return HintConsoleNewer
	case strings.Contains(text, "client outdated"):
		return HintConsoleOlder
	}
	if m := protocolMismatch.FindStringSubmatch(text); m != nil {
		want, _ := strconv.Atoi(m[1])
		got, _ := strconv.Atoi(m[2])
		if got > want {
			return HintConsoleNewer
		}
		return HintConsoleOlder
	}
	return ""
}

// hintHandler rewrites library errors that have a known cause into a hint
// and reports the hint through onHint. The raw error is passed on only at
// debug level.
type hintHandler struct {
	next   slog.Handler
	onHint func(string)
}

func newHintHandler(next slog.Handler, onHint func(string)) slog.Handler {
	return &hintHandler{next: next, onHint: onHint}
}

func (h *hintHandler) Enabled(ctx context.Context, l slog.Level) bool {
	return h.next.Enabled(ctx, l)
}

func (h *hintHandler) Handle(ctx context.Context, r slog.Record) error {
	var b strings.Builder
	b.WriteString(r.Message)
	r.Attrs(func(a slog.Attr) bool {
		b.WriteByte(' ')
		b.WriteString(a.Value.String())
		return true
	})
	hint := hintFor(b.String())
	if hint == "" {
		return h.next.Handle(ctx, r)
	}
	if h.onHint != nil {
		h.onHint(hint)
	}
	if err := h.next.Handle(ctx, slog.NewRecord(r.Time, slog.LevelWarn, hint, r.PC)); err != nil {
		return err
	}
	if !h.next.Enabled(ctx, slog.LevelDebug) {
		return nil
	}
	d := slog.NewRecord(r.Time, slog.LevelDebug, "join failed", r.PC)
	d.AddAttrs(slog.String("detail", b.String()))
	return h.next.Handle(ctx, d)
}

func (h *hintHandler) WithAttrs(as []slog.Attr) slog.Handler {
	return &hintHandler{next: h.next.WithAttrs(as), onHint: h.onHint}
}

func (h *hintHandler) WithGroup(name string) slog.Handler {
	return &hintHandler{next: h.next.WithGroup(name), onHint: h.onHint}
}
