// Command obc is the Open Bedrock Connect service for Debian: it shows saved
// Bedrock servers as LAN worlds and is managed through a web page.
//
//	obc serve [-data /var/lib/obc] [-web :8443] [-lan :7551]
//	obc reset-password [-data /var/lib/obc]
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/gamingbalha/OpenBedrockConnect/core"
	"github.com/gamingbalha/OpenBedrockConnect/web"
)

const defaultData = "/var/lib/obc"

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(os.Args[1:], log); err != nil {
		fmt.Fprintln(os.Stderr, "obc:", err)
		os.Exit(1)
	}
}

// run picks the subcommand. A typo must not fall through to serve: run as root,
// that would write root-owned files into the service's data folder.
func run(args []string, log *slog.Logger) error {
	cmd := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "serve":
		return serve(args, log)
	case "reset-password":
		return resetPassword(args)
	}
	return fmt.Errorf("unknown command %q (use serve or reset-password)", cmd)
}

func noExtraArgs(fs *flag.FlagSet) error {
	if fs.NArg() > 0 {
		return fmt.Errorf("unknown argument %q", fs.Arg(0))
	}
	return nil
}

func serve(args []string, log *slog.Logger) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	data := fs.String("data", defaultData, "data folder")
	webAddr := fs.String("web", ":8443", "web page address (HTTPS)")
	lanAddr := fs.String("lan", ":7551", "LAN discovery address (consoles use UDP 7551)")
	fs.Parse(args)
	if err := noExtraArgs(fs); err != nil {
		return err
	}

	hs, m, err := setup(*data, *webAddr, *lanAddr, log)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errc := make(chan error, 1)
	go func() { errc <- hs.ListenAndServeTLS("", "") }()
	log.Info("Open Bedrock Connect is running", "web", *webAddr, "supports", core.SupportedVersion)
	select {
	case err = <-errc:
	case <-ctx.Done():
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		hs.Shutdown(sctx)
		cancel()
	}
	m.StopAll()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// setup prepares everything serve needs. Emulators that fail to start are
// reported on the web page instead of stopping the service.
func setup(dataDir, webAddr, lanAddr string, log *slog.Logger) (*http.Server, *core.Manager, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, nil, err
	}
	statePath := filepath.Join(dataDir, "state.json")
	st, err := core.LoadState(statePath)
	if err != nil {
		return nil, nil, err // never start over an unreadable state: it would be overwritten
	}
	pwPath := filepath.Join(dataDir, "password")
	if _, err := os.Stat(pwPath); errors.Is(err, fs.ErrNotExist) { // don't make one up: it would have to go into the log
		return nil, nil, fmt.Errorf("there is no web password yet, make one with: obc reset-password -data %s", dataDir)
	}
	cert, err := ensureCert(dataDir)
	if err != nil {
		return nil, nil, fmt.Errorf("web certificate: %w", err)
	}
	keyDir := filepath.Join(dataDir, "keys")
	m := core.NewManager(core.Options{ListenAddr: lanAddr, KeyDir: keyDir, Logger: log})
	startErrs := restore(m, st, log)
	srv := web.New(web.Config{Engine: m, StatePath: statePath, KeyDir: keyDir, PasswordPath: pwPath, State: st,
		Updates: core.NewUpdates(filepath.Join(dataDir, "update.json"), ownVersion()), StartErrors: startErrs, Log: log})
	hs := &http.Server{
		Addr:              webAddr,
		Handler:           srv.Handler(),
		TLSConfig:         &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12},
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	return hs, m, nil
}

// ownVersion is the release tag Go wrote into this program. Any other build gives something else.
func ownVersion() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return bi.Main.Version
}

// restore starts the worlds that were running before and returns why any failed.
func restore(eng core.Engine, st core.State, log *slog.Logger) map[string]string {
	errs := map[string]string{}
	for _, id := range st.Running {
		for _, f := range st.Favourites {
			if f.ID != id {
				continue
			}
			if err := eng.Start(f); err != nil {
				log.Error("could not start LAN world", "name", f.Name, "error", err)
				errs[id] = err.Error()
			}
		}
	}
	return errs
}

func resetPassword(args []string) error {
	fs := flag.NewFlagSet("reset-password", flag.ExitOnError)
	data := fs.String("data", defaultData, "data folder")
	fs.Parse(args)
	if err := noExtraArgs(fs); err != nil {
		return err
	}
	if _, err := os.Stat(*data); err != nil {
		return fmt.Errorf("data folder: %w (is Open Bedrock Connect installed?)", err)
	}
	uid, gid := -1, -1
	if os.Geteuid() == 0 { // root: hand the file to the service user that owns the data folder
		var err error
		if uid, gid, err = web.FileOwner(*data); err != nil {
			return err
		}
	}
	pw := web.GeneratePassword()
	h, err := web.HashPassword(pw)
	if err != nil {
		return err
	}
	if err := web.WritePasswordFile(filepath.Join(*data, "password"), h, uid, gid); err != nil {
		return err
	}
	fmt.Println("New web password:", pw)
	return nil
}
