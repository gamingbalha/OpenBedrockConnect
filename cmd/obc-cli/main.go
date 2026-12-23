// Command obc-cli makes one or more Bedrock servers appear as LAN worlds on
// this network. It is the console test tool for Open Bedrock Connect.
//
//	obc-cli -s "Creative=play.example.com:19132" -s "Survival=203.0.113.5"
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/gamingbalha/OpenBedrockConnect/core"
)

type serverList []string

func (s *serverList) String() string     { return strings.Join(*s, ", ") }
func (s *serverList) Set(v string) error { *s = append(*s, v); return nil }

// parseServerFlag parses "Name=host[:port]". The port defaults to 19132.
func parseServerFlag(s string) (name, host string, port int, err error) {
	name, addr, ok := strings.Cut(s, "=")
	name, addr = strings.TrimSpace(name), strings.TrimSpace(addr)
	if !ok || name == "" || addr == "" {
		return "", "", 0, fmt.Errorf("%q: expected Name=host:port", s)
	}
	switch {
	case strings.HasPrefix(addr, "[") || strings.Count(addr, ":") == 1:
		h, p, err := net.SplitHostPort(addr)
		if err != nil {
			return "", "", 0, fmt.Errorf("%q: %v", s, err)
		}
		port, err = strconv.Atoi(p)
		if err != nil {
			return "", "", 0, fmt.Errorf("%q: port %q is not a number", s, p)
		}
		return name, h, port, nil
	default: // no port, or a bare IPv6 address
		return name, addr, 19132, nil
	}
}

// loadOrAddFavourites returns a favourite for each "Name=host:port" spec, in
// order. A spec matching a favourite saved in path (same name, host and port)
// reuses it, so its LAN world keeps its network ID and identity key across
// runs. New favourites are saved back to path.
func loadOrAddFavourites(path string, specs []string) ([]core.Favourite, error) {
	var saved []core.Favourite
	if b, err := os.ReadFile(path); err == nil {
		if saved, err = core.ImportFavourites(nil, b); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	out := make([]core.Favourite, 0, len(specs))
	changed := false
	for _, s := range specs {
		name, host, port, err := parseServerFlag(s)
		if err != nil {
			return nil, err
		}
		found := false
		for _, f := range saved {
			if f.Name == name && f.Host == host && f.Port == port {
				out, found = append(out, f), true
				break
			}
		}
		if found {
			continue
		}
		f, err := core.NewFavourite(name, host, port)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", s, err)
		}
		saved, out, changed = append(saved, f), append(out, f), true
	}
	if changed {
		b, err := core.ExportFavourites(saved)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, b, 0o600); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func main() {
	var servers serverList
	flag.Var(&servers, "s", `server to show as a LAN world, as "Name=host:port" (repeatable; port defaults to 19132)`)
	dataDir := flag.String("data", "obc-data", "folder for saved servers and their keys")
	listen := flag.String("listen", ":7551", "LAN discovery address (consoles use UDP port 7551)")
	verbose := flag.Bool("v", false, "show detailed (debug) logs, including every LAN search from a console")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: obc-cli -s \"Name=host:port\" [-s ...] [-data dir] [-v]\n\n")
		fmt.Fprintf(os.Stderr, "Example:\n  obc-cli -s \"Creative=play.example.com:19132\" -s \"Survival=203.0.113.5\"\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if len(servers) == 0 {
		flag.Usage()
		os.Exit(2)
	}

	level := slog.LevelInfo
	if *verbose {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	favs, err := loadOrAddFavourites(filepath.Join(*dataDir, "favourites.json"), servers)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Invalid server: %v\n", err)
		os.Exit(2)
	}

	fmt.Printf("Open Bedrock Connect test tool — supports Minecraft %s\n\n", core.SupportedVersion)
	m := core.NewManager(core.Options{ListenAddr: *listen, KeyDir: filepath.Join(*dataDir, "keys"), Logger: log})
	defer m.StopAll()
	for _, f := range favs {
		if err := m.Start(f); err != nil {
			fmt.Fprintf(os.Stderr, "Could not start %q: %v\n", f.Name, err)
			m.StopAll()
			os.Exit(1)
		}
		fmt.Printf("%-16s → %s\n", f.Name, net.JoinHostPort(f.Host, strconv.Itoa(f.Port)))
	}
	fmt.Printf("\nThis machine's addresses: %s\n", strings.Join(localIPs(), ", "))
	fmt.Println("Open Minecraft on a console on the same network → Play → Friends → LAN Games.")
	fmt.Println("Press Ctrl+C to stop.")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	time.Sleep(time.Second) // let the first status poll finish
	printTable(m.List())
	for {
		select {
		case <-ctx.Done():
			fmt.Println("\nStopping…")
			return
		case <-tick.C:
			printTable(m.List())
		}
	}
}

func printTable(list []core.EmulatorInfo) {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintf(w, "\n%s\nSERVER\tTARGET\tSTATUS\tPLAYERS\tSENT\tNOTE\n", time.Now().Format("15:04:05"))
	for _, e := range list {
		status, players := "offline", "-"
		if e.Online {
			status, players = "online "+e.ServerVersion, fmt.Sprintf("%d/%d", e.Players, e.MaxPlayers)
		}
		note := e.Hint
		if note == "" && e.ConsoleProblem != "" {
			note = "consoles can't join: " + e.ConsoleProblem
		}
		if note == "" && e.LastError != "" {
			note = "status: " + shorten(e.LastError, 50)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\t%s\n", e.Name, e.Target, status, players, e.Transfers, note)
	}
	w.Flush()
}

func shorten(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func localIPs() []string {
	var out []string
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return []string{"unknown (" + err.Error() + ")"}
	}
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil && !ipn.IP.IsLoopback() {
			out = append(out, ipn.IP.String())
		}
	}
	return out
}
