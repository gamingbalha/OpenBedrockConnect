package core

import (
	"fmt"
	"strconv"
	"strings"
)

// Status is a parsed Bedrock server status string:
// MCPE;motd1;protocol;version;players;max;guid;motd2;gamemode;gamemodeNum;portV4;portV6;
type Status struct {
	Edition     string
	MOTD1       string
	Protocol    int
	Version     string
	Players     int
	MaxPlayers  int
	GUID        int64
	MOTD2       string
	GameMode    string
	GameModeNum int
	PortV4      int
	PortV6      int
}

// ParseStatus parses a status string. The first six fields are required;
// later fields are optional and lenient, because real servers vary.
func ParseStatus(s string) (Status, error) {
	f := strings.Split(s, ";")
	if len(f) < 6 {
		return Status{}, fmt.Errorf("status has %d fields, need at least 6", len(f))
	}
	st := Status{Edition: f[0], MOTD1: f[1], Version: f[3], GameMode: "Survival", GameModeNum: 1}
	var err error
	if st.Protocol, err = strconv.Atoi(f[2]); err != nil {
		return Status{}, fmt.Errorf("bad protocol %q", f[2])
	}
	if st.Players, err = strconv.Atoi(f[4]); err != nil {
		return Status{}, fmt.Errorf("bad player count %q", f[4])
	}
	if st.MaxPlayers, err = strconv.Atoi(f[5]); err != nil {
		return Status{}, fmt.Errorf("bad max players %q", f[5])
	}
	get := func(i int) string {
		if i < len(f) {
			return f[i]
		}
		return ""
	}
	if g := get(6); g != "" {
		if v, err := strconv.ParseInt(g, 10, 64); err == nil {
			st.GUID = v
		} else if u, err := strconv.ParseUint(g, 10, 64); err == nil {
			st.GUID = int64(u)
		}
	}
	st.MOTD2 = get(7)
	if g := get(8); g != "" {
		st.GameMode = g
	}
	if v, err := strconv.Atoi(get(9)); err == nil {
		st.GameModeNum = v
	}
	st.PortV4, _ = strconv.Atoi(get(10))
	st.PortV6, _ = strconv.Atoi(get(11))
	return st, nil
}

func clean(s string) string { return strings.ReplaceAll(s, ";", "") }

// String builds a well-formed 12-field status string with a trailing ';'.
func (s Status) String() string {
	return strings.Join([]string{
		clean(s.Edition), clean(s.MOTD1), strconv.Itoa(s.Protocol), clean(s.Version),
		strconv.Itoa(s.Players), strconv.Itoa(s.MaxPlayers), strconv.FormatInt(s.GUID, 10),
		clean(s.MOTD2), clean(s.GameMode), strconv.Itoa(s.GameModeNum),
		strconv.Itoa(s.PortV4), strconv.Itoa(s.PortV6),
	}, ";") + ";"
}
