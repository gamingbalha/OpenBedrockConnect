package core

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/df-mc/go-nethernet/discovery"
	"github.com/pion/webrtc/v4"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

// SupportedVersion is the Minecraft version consoles must run to join.
const SupportedVersion = protocol.CurrentVersion

// statusInterval is how often the real server is pinged for player counts.
var statusInterval = 5 * time.Second

// offlineMaxPlayers is shown on the card while the real server's counts are unknown.
const offlineMaxPlayers = 10

// EmulatorInfo is a snapshot of one running emulator, for UIs.
type EmulatorInfo struct {
	FavouriteID   string
	Name          string
	Target        string // host:port of the real server
	Online        bool   // it answered the last status ping or CheckConsoles
	Players       int
	MaxPlayers    int
	ServerVersion string
	Transfers     int    // consoles sent to the server since the emulator started
	LastError     string // last status ping error
	Hint          string // latest plain-language join hint

	ConsoleChecked bool   // the first CheckConsoles is done
	ConsoleProblem string // why consoles can't join the real server, "" if they can
}

// Emulator is one favourite shown as a LAN world: a world on the shared LAN
// socket, its stand-in server, and a status poller for the card.
//
// Lock rule: mu guards only the info fields below it.
type Emulator struct {
	fav    Favourite
	world  *lanWorld
	stand  *standIn
	nonce  string
	log    *slog.Logger
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu        sync.Mutex
	online    bool
	players   int
	max       int
	version   string
	transfers int
	lastErr   string
	hint      string

	consoleChecked bool
	consoleProblem string
	joinStatus     *Status // from the last CheckConsoles, nil if it had none
}

func startEmulator(fav Favourite, lan *lanMux, keyDir string, api *webrtc.API, log *slog.Logger) (*Emulator, error) {
	key, err := LoadOrCreateIdentityKey(keyDir, fav.ID)
	if err != nil {
		return nil, err
	}
	world, err := lan.addWorld(uint64(fav.GUID))
	if err != nil {
		return nil, err
	}
	var n [8]byte
	rand.Read(n[:])
	e := &Emulator{fav: fav, world: world, nonce: hex.EncodeToString(n[:]), log: log}
	e.publish() // the world appears right away, before the first ping

	e.stand, err = startStandIn(fav, world, key, api, log, standInEvents{
		Transferred: e.noteTransfer,
		Hint:        e.noteHint,
	})
	if err != nil {
		world.remove()
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	e.cancel = cancel
	e.wg.Go(func() { every(ctx, statusInterval, e.refresh) })
	e.wg.Go(func() { every(ctx, consoleInterval, e.checkConsoles) })
	return e, nil
}

func (e *Emulator) target() string {
	return net.JoinHostPort(e.fav.Host, strconv.Itoa(e.fav.Port))
}

// publish updates the LAN card from the current info.
func (e *Emulator) publish() {
	e.mu.Lock()
	players, max := 0, offlineMaxPlayers
	if e.online {
		players, max = e.players, e.max
	}
	e.mu.Unlock()
	e.world.setServerData(&discovery.ServerData{
		ServerName:            e.fav.Name,
		LevelName:             e.fav.Name,
		Protocol:              protocol.CurrentProtocol,
		Version:               protocol.CurrentVersion,
		GameType:              discovery.GameTypeSurvival,
		PlayerCount:           int32(players),
		MaxPlayerCount:        int32(max),
		AcceptsOnlineAuth:     true,
		AcceptsSelfSignedAuth: true,
		Nonce:                 e.nonce,
		ConnectionType:        4,
	})
}

// every runs f now and then once per interval, until ctx ends.
func every(ctx context.Context, interval time.Duration, f func(context.Context)) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		f(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (e *Emulator) refresh(ctx context.Context) {
	qctx, cancel := context.WithTimeout(ctx, queryTimeout)
	st, err := QueryStatus(qctx, e.target())
	cancel()
	if ctx.Err() != nil {
		return
	}
	e.mu.Lock()
	if err != nil && e.joinStatus != nil {
		// Newer servers may offer NetherNet only and ignore the RakNet ping.
		st, err = *e.joinStatus, nil
	}
	if err != nil {
		e.online, e.lastErr = false, err.Error()
	} else {
		e.online, e.lastErr = true, ""
		e.players, e.max, e.version = st.Players, st.MaxPlayers, st.Version
	}
	e.mu.Unlock()
	e.publish()
}

func (e *Emulator) checkConsoles(ctx context.Context) {
	problem, st := CheckConsoles(ctx, e.target())
	if ctx.Err() != nil {
		return
	}
	e.mu.Lock()
	e.consoleChecked, e.consoleProblem, e.joinStatus = true, problem, st
	e.mu.Unlock()
}

func (e *Emulator) noteTransfer() {
	e.mu.Lock()
	e.transfers++
	e.hint = "" // a console just got through, so an old hint is stale
	e.mu.Unlock()
}

func (e *Emulator) noteHint(h string) {
	e.mu.Lock()
	e.hint = h
	e.mu.Unlock()
}

// Info returns a snapshot for UIs.
func (e *Emulator) Info() EmulatorInfo {
	e.mu.Lock()
	defer e.mu.Unlock()
	return EmulatorInfo{
		FavouriteID: e.fav.ID, Name: e.fav.Name, Target: e.target(),
		Online: e.online, Players: e.players, MaxPlayers: e.max, ServerVersion: e.version,
		Transfers: e.transfers, LastError: e.lastErr, Hint: e.hint,
		ConsoleChecked: e.consoleChecked, ConsoleProblem: e.consoleProblem,
	}
}

// stop takes the world off the LAN and hangs up on joining consoles.
func (e *Emulator) stop() {
	e.cancel()
	e.world.remove()
	e.stand.close()
	e.wg.Wait()
}
