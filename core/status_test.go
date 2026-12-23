package core

import (
	"strings"
	"testing"
)

func TestParseStatusFull(t *testing.T) {
	s, err := ParseStatus("MCPE;Dedicated Server;827;1.21.100;3;10;123;Bedrock level;Survival;1;19132;19133;")
	if err != nil {
		t.Fatal(err)
	}
	if s.Players != 3 || s.MaxPlayers != 10 || s.PortV4 != 19132 || s.MOTD2 != "Bedrock level" || s.GUID != 123 {
		t.Fatalf("got %+v", s)
	}
}

func TestParseStatusShort(t *testing.T) {
	s, err := ParseStatus("MCPE;Hi;827;1.21.100;0;20")
	if err != nil {
		t.Fatal(err)
	}
	if s.GameMode != "Survival" || s.GameModeNum != 1 || s.MaxPlayers != 20 {
		t.Fatalf("got %+v", s)
	}
}

func TestParseStatusInvalid(t *testing.T) {
	for _, in := range []string{"MCPE;x", "MCPE;Hi;abc;1.21.100;0;20"} {
		if _, err := ParseStatus(in); err == nil {
			t.Errorf("ParseStatus(%q) accepted", in)
		}
	}
}

func TestStatusStringStripsSemicolons(t *testing.T) {
	s := Status{Edition: "MCPE", MOTD1: "a;b", Protocol: 1, Version: "1.0", MOTD2: "c;", GameMode: "Survival", GameModeNum: 1}
	out := s.String()
	if !strings.Contains(out, ";ab;") {
		t.Errorf("motd not stripped: %q", out)
	}
	if n := strings.Count(out, ";"); n != 12 {
		t.Errorf("%d semicolons in %q, want 12", n, out)
	}
}
