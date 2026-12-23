package core

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/sandertv/go-raknet"
)

func ctxFor(t *testing.T, d time.Duration) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), d)
	t.Cleanup(cancel)
	return ctx
}

func TestQueryStatusReadsPong(t *testing.T) {
	l, err := raknet.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	l.PongData([]byte("MCPE;Real MOTD;2225;1.26.60;7;50;123;Sub;Survival;1;19132;19133;"))

	st, err := QueryStatus(ctxFor(t, 2*time.Second), l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if st.Players != 7 || st.MaxPlayers != 50 || st.Version != "1.26.60" || st.MOTD1 != "Real MOTD" {
		t.Fatalf("got %+v", st)
	}
}

func TestQueryStatusTimesOut(t *testing.T) {
	silent, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { silent.Close() })
	start := time.Now()
	if _, err := QueryStatus(ctxFor(t, 300*time.Millisecond), silent.LocalAddr().String()); err == nil {
		t.Fatal("expected an error from a server that never answers")
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("took %v, want < 1s", d)
	}
}

func TestQueryStatusBadHost(t *testing.T) {
	if _, err := QueryStatus(ctxFor(t, 2*time.Second), "no-such-host.invalid:19132"); err == nil {
		t.Fatal("expected an error for an unresolvable host")
	}
}
