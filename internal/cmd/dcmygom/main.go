// dcmygom is the Discord Rich Presence bridge for MyGo Music: it follows what
// MyGo plays and keeps a Discord activity in step, over Discord's local IPC.
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/JadlionHD/discord-mygo-music/internal/ipc"
	"github.com/JadlionHD/discord-mygo-music/internal/media"
	"github.com/JadlionHD/discord-mygo-music/internal/presence"
	"github.com/JadlionHD/discord-mygo-music/internal/session"
)

const defaultClientID = "631447533323026432"

// retryDelays are how long to wait between looks at session.json for the
// artwork and queue details MyGo writes a moment after a track starts.
var retryDelays = []time.Duration{
	200 * time.Millisecond,
	500 * time.Millisecond,
	time.Second,
	2 * time.Second,
	4 * time.Second,
	8 * time.Second,
}

type bridge struct {
	store    *session.Store
	clientID string
	debug    bool

	conn        *ipc.Conn
	connectedTo string
	handshaked  bool
	events      chan event

	lastActivityKey string
	activeTrackKey  string
	activeStartTime int64

	lastMetaKey  string
	lastStartSec int64
	missing      int

	retryAttempt int
	pendingRetry time.Time
	lastTrack    *media.Playback
	current      *media.Playback
}

// event is what the connection's reader saw.
type event struct {
	opcode int32
	body   []byte
	err    error
}

func main() {
	clientID, debug := parseArgs()
	logf := func(format string, args ...any) { writeLog("discord-mygo-music-native", format, args...) }
	debugf := func(format string, args ...any) {
		if debug {
			writeLog("discord-mygo-music-debug", format, args...)
		}
	}

	// A second bridge would fight the first over the presence, so the later one
	// leaves; the one already running keeps following what plays.
	if !claimInstance() {
		logf("Another bridge is already running; leaving the presence to it.")
		return
	}

	pidPath, err := writePIDFile()
	if err != nil {
		logf("could not write the bridge's pid file: %v", err)
	}
	logf("Starting Discord RPC Bridge (Client ID: %s, Debug: %s)", clientID, onOff(debug))

	b := &bridge{
		store:    session.New(),
		clientID: clientID,
		debug:    debug,
		events:   make(chan event, 16),
	}

	stop := make(chan os.Signal, 1)
	notifySignals(stop)
	go func() {
		<-stop
		b.shutdown(logf)
		removePIDFile(pidPath)
		os.Exit(0)
	}()

	b.run(logf, debugf)
}

func (b *bridge) run(logf, debugf func(string, ...any)) {
	logf("Bridge active. Following MyGo Music and Discord IPC...")

	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()

	for {
		if b.conn == nil {
			b.connect(logf, debugf)
		}

		select {
		case ev := <-b.events:
			b.handleEvent(ev, logf, debugf)
		case <-ticker.C:
			b.tick(logf, debugf)
		}
	}
}

// connect opens Discord's local socket and says hello. The session is only
// usable once Discord answers READY.
func (b *bridge) connect(logf, debugf func(string, ...any)) {
	conn, path, err := ipc.Dial()
	if err != nil {
		debugf("Discord IPC is not reachable yet: %v", err)
		return
	}
	b.conn, b.connectedTo, b.handshaked = conn, path, false
	logf("Connected to Discord IPC: %s", path)
	debugf("Dispatching Discord IPC Handshake (Opcode 0, Client ID: %s)", b.clientID)
	if err := conn.Send(ipc.OpHandshake, map[string]any{"v": 1, "client_id": b.clientID}); err != nil {
		logf("Handshake failed: %v", err)
		b.dropConnection()
		return
	}
	go b.read(conn)
}

// read passes on every frame Discord sends, until the socket ends.
func (b *bridge) read(conn *ipc.Conn) {
	for {
		frame, err := conn.Receive()
		if err != nil {
			b.events <- event{err: err}
			return
		}
		b.events <- event{opcode: frame.Opcode, body: frame.Body}
	}
}

func (b *bridge) handleEvent(ev event, logf, debugf func(string, ...any)) {
	if ev.err != nil {
		if b.conn != nil {
			logf("Discord IPC connection ended: %v", ev.err)
		}
		b.dropConnection()
		return
	}

	switch ev.opcode {
	case ipc.OpFrame:
		body := string(ev.body)
		switch {
		case strings.Contains(body, `"READY"`):
			logf("Discord RPC Ready!")
			b.handshaked = true
			// Whatever played before the handshake is sent now.
			b.lastActivityKey = ""
			if b.current != nil {
				debugf("Handshake finished; sending the track found before it")
				b.update(*b.current, logf, debugf)
			}
		case strings.Contains(body, `"evt":"ERROR"`), strings.Contains(body, `"evt": "ERROR"`):
			logf("DISCORD RPC ERROR: %s", body)
		default:
			debugf("Discord frame: %s", body)
		}
	case ipc.OpPing:
		debugf("Received PING, replying PONG")
		var payload any
		if err := decodeJSON(ev.body, &payload); err == nil {
			if err := b.conn.Send(ipc.OpPong, payload); err != nil {
				logf("Could not answer PING: %v", err)
			}
		}
	case ipc.OpClose:
		logf("Discord closed the connection.")
		b.dropConnection()
	}
}

func (b *bridge) dropConnection() {
	if b.conn != nil {
		b.conn.Close()
	}
	b.conn, b.handshaked = nil, false
}

// tick is one look at what plays, once every 300ms.
func (b *bridge) tick(logf, debugf func(string, ...any)) {
	if !b.handshaked {
		// Nothing goes to Discord before READY, but the track found now is kept
		// so that it goes the moment it is.
		if found := media.Now(b.store); found != nil && found.Title != "" {
			b.current = found
		}
		return
	}

	if found := media.Now(b.store); found != nil && found.Title != "" {
		b.missing = 0
		metaKey := strings.Join([]string{found.Title, found.Artist, found.Album, found.Status}, "|")
		seekChanged := absInt64(found.StartTime-b.lastStartSec) >= 2
		if metaKey != b.lastMetaKey || (found.Status == media.Playing && seekChanged) {
			b.lastMetaKey = metaKey
			b.lastStartSec = found.StartTime
			b.retryAttempt = 0
			b.update(*found, logf, debugf)
		}
	} else {
		b.missing++
		if b.missing >= 3 && b.lastMetaKey != "__stopped" {
			b.lastMetaKey = "__stopped"
			b.lastStartSec = 0
			b.retryAttempt = 0
			debugf("No media detected after %d ticks; clearing presence", b.missing)
			b.clear(logf)
		}
	}

	b.retry(logf, debugf)
}

// retry looks again for the queue details and artwork MyGo writes just after a
// track starts, so a slow write still ends up in the presence.
func (b *bridge) retry(logf, debugf func(string, ...any)) {
	if b.pendingRetry.IsZero() || time.Now().Before(b.pendingRetry) {
		return
	}
	b.pendingRetry = time.Time{}
	b.retryAttempt++
	if b.lastTrack == nil || b.lastMetaKey == "__stopped" {
		return
	}
	if details, ok := b.store.Details(b.lastTrack.Title, b.lastTrack.Artist, true); ok {
		logf("Enriched track details and artwork from the session for %q", details.Name)
		b.lastActivityKey = ""
		b.update(*b.lastTrack, logf, debugf)
		return
	}
	if b.retryAttempt < len(retryDelays) {
		delay := retryDelays[b.retryAttempt]
		b.pendingRetry = time.Now().Add(delay)
		debugf("Rescheduled retry stage %d in %s", b.retryAttempt+1, delay)
	}
}

// clear takes the presence down, once, when playback stops.
func (b *bridge) clear(logf func(string, ...any)) {
	if b.lastActivityKey == "__cleared" {
		return
	}
	if err := b.sendActivity(nil); err != nil {
		logf("Could not clear the presence: %v", err)
		return
	}
	b.lastActivityKey = "__cleared"
	b.activeTrackKey = ""
	b.activeStartTime = 0
	b.pendingRetry = time.Time{}
	b.retryAttempt = 0
	b.current = nil
	logf("Presence cleared (playback stopped)")
}

// update sends the activity for what plays, unless it is the one Discord has.
func (b *bridge) update(pb media.Playback, logf, debugf func(string, ...any)) {
	b.current = &pb

	details, matched := b.store.Details(pb.Title, pb.Artist, false)
	activeSource := b.store.ActiveSource(false)
	if matched {
		debugf("Matched session queue item: %q (Source: %s)", details.Name, details.Source)
	} else {
		debugf("No session queue match for %q by %q (Active source: %s)", pb.Title, pb.Artist, activeSource)
	}

	// The timeline's start is pinned to where the track began, not to now, so
	// that Discord's progress bar doesn't jump back to zero every tick.
	if pb.StartTime == 0 && pb.Status != media.Paused {
		trackKey := pb.Title + "|" + pb.Artist
		now := time.Now().Unix()
		if b.activeTrackKey == trackKey && b.activeStartTime > 0 &&
			absInt64(now-int64(pb.Position)-b.activeStartTime) < 3 {
			pb.StartTime = b.activeStartTime
		} else {
			pb.StartTime = now - int64(pb.Position)
		}
	}
	if pb.Status != media.Paused && pb.StartTime > 0 {
		b.activeTrackKey = pb.Title + "|" + pb.Artist
		b.activeStartTime = pb.StartTime
	} else if pb.Status == media.Paused {
		b.activeTrackKey = pb.Title + "|" + pb.Artist
	}

	activity, key, ok := presence.Build(pb, details, matched, activeSource)
	if !ok {
		b.clear(logf)
		return
	}
	if key == b.lastActivityKey {
		return
	}

	cover := activity.Assets.LargeImage
	// Until the queue names the track and its artwork, look again: MyGo writes
	// session.json a moment after playback starts.
	if !matched || !presence.DirectURL(listenURL(activity)) || cover == presence.DefaultIcon {
		if b.retryAttempt < len(retryDelays) {
			b.pendingRetry = time.Now().Add(retryDelays[b.retryAttempt])
			b.lastTrack = &pb
			debugf("Scheduled retry stage %d in %s", b.retryAttempt+1, retryDelays[b.retryAttempt])
		}
	}

	if err := b.sendActivity(&activity); err != nil {
		logf("Could not send the presence: %v", err)
		return
	}
	b.lastActivityKey = key

	buttons := "Download only"
	if len(activity.Buttons) > 1 {
		buttons = activity.Buttons[0].Label + " + Download"
	}
	coverState := "Default"
	if cover != presence.DefaultIcon {
		coverState = "OK"
	}
	by := ""
	if pb.Artist != "" {
		by = "by " + pb.Artist + " "
	}
	logf("Updated Discord Presence: %q %s(Status: %s) [%s] [Cover: %s]",
		activity.Details, by, pb.Status, buttons, coverState)
}

func (b *bridge) sendActivity(activity *presence.Activity) error {
	if b.conn == nil {
		return fmt.Errorf("Discord IPC is not connected")
	}
	frame := map[string]any{
		"cmd": "SET_ACTIVITY",
		"args": map[string]any{
			"pid":      os.Getpid(),
			"activity": activity,
		},
		"nonce": strconv.FormatInt(time.Now().UnixNano(), 10),
	}
	if activity != nil {
		if body, err := jsonOf(frame); err == nil {
			if b.debug {
				writeLog("discord-mygo-music-debug", "Sending SET_ACTIVITY frame: %s", body)
			}
		}
	}
	return b.conn.Send(ipc.OpFrame, frame)
}

// shutdown takes the presence down and hangs up, so Discord doesn't keep
// showing a track nothing plays.
func (b *bridge) shutdown(logf func(string, ...any)) {
	logf("Shutting down the bridge (clearing Discord presence)...")
	if b.conn != nil && b.handshaked {
		if err := b.sendActivity(nil); err != nil {
			logf("Could not clear the presence: %v", err)
		}
		time.Sleep(60 * time.Millisecond)
		b.conn.Close()
		b.conn = nil
	}
	logf("Bridge shutdown complete.")
}

// listenURL is the track's own page, which is the first button when there is
// one: the second is always the download.
func listenURL(a presence.Activity) string {
	if len(a.Buttons) > 1 {
		return a.Buttons[0].URL
	}
	return ""
}

func absInt64(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

func onOff(b bool) string {
	if b {
		return "ENABLED"
	}
	return "DISABLED"
}

// writeLog writes a line the plugin's Debugger page shows.
func writeLog(prefix, format string, args ...any) {
	fmt.Printf("[%s] [%s] %s\n",
		time.Now().UTC().Format(time.RFC3339),
		prefix,
		fmt.Sprintf(format, args...))
}
