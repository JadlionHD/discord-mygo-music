//go:build windows

package media

import (
	"math"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/saltosystems/winrt-go/windows/foundation"
	"github.com/saltosystems/winrt-go/windows/media/control"

	"github.com/JadlionHD/discord-mygo-music/internal/session"
)

// Now is what MyGo plays: what Windows' media session says, which changes the
// moment a track does, with the queue MyGo writes for the details it alone has,
// such as where the track is, its page and its artwork.
func Now(store *session.Store) *Playback {
	queue := fromSession(store)
	live := mediaSessionNow()

	if live == nil {
		return queue
	}
	if queue == nil {
		return live.playback()
	}
	if live.sameTrack(queue) {
		// The queue has the details, and the media session knows a pause and a
		// seek at once: MyGo writes session.json only every half minute.
		if live.Status != "" {
			queue.Status = live.Status
		}
		if queue.Artist == "" {
			queue.Artist = live.Artist
		}
		if queue.Album == "" {
			queue.Album = live.Album
		}
		// A seek moves the timeline, which only the media session notices.
		if live.UpdatedAt > 0 && live.Status != Paused {
			queue.Position = live.Position
			if live.Duration > 0 {
				queue.Duration = live.Duration
			}
			queue.StartTime = live.UpdatedAt - int64(math.Round(live.Position))
			if queue.Duration > 0 {
				queue.EndTime = queue.StartTime + int64(math.Round(queue.Duration))
			}
		}
		return queue
	}
	// The queue hasn't been written since the track changed: the media session
	// is what plays, and the queue's details arrive by the bridge's retry.
	return live.playback()
}

// mediaSession is what Windows' media session says of MyGo's playback.
type mediaSession struct {
	Title  string
	Artist string
	Album  string
	Status string // Playing or Paused, or "" when the session doesn't say

	// The timeline, which Windows keeps as the player reports it: where the
	// track is, and when it said so. A seek moves both.
	Position  float64 // seconds into the track
	Duration  float64 // seconds long, 0 when the session doesn't say
	UpdatedAt int64   // unix seconds the position was true, 0 when unknown
}

// playback is the media session's track as the presence takes it.
func (m *mediaSession) playback() *Playback {
	title := m.Title
	// MyGo names its session with the artist in front, which a queue item's
	// name doesn't carry.
	if m.Artist != "" {
		if rest, ok := strings.CutPrefix(title, m.Artist+" - "); ok {
			title = rest
		}
	}
	p := &Playback{
		Title:    title,
		Artist:   m.Artist,
		Album:    m.Album,
		Status:   m.Status,
		Position: m.Position,
		Duration: m.Duration,
	}
	// The start is where the track began, which is the moment the position was
	// true less how far in it was: Discord counts on from there, and a seek
	// moves it.
	if m.UpdatedAt > 0 && m.Status != Paused {
		p.StartTime = m.UpdatedAt - int64(math.Round(m.Position))
		if m.Duration > 0 {
			p.EndTime = p.StartTime + int64(math.Round(m.Duration))
		}
	}
	return p
}

// sameTrack is whether the media session is on the queue's track.
func (m *mediaSession) sameTrack(pb *Playback) bool {
	a := strings.ToLower(strings.TrimSpace(m.Title))
	b := strings.ToLower(strings.TrimSpace(pb.Title))
	if a == "" || b == "" {
		return false
	}
	return a == b || strings.Contains(a, b) || strings.Contains(b, a)
}

var (
	mediaSessionOnce sync.Once
	mediaSessionAsk  chan chan *mediaSession
)

// mediaSessionNow is what the system media session says, or nil when none is
// MyGo's, or it doesn't answer in time.
func mediaSessionNow() *mediaSession {
	mediaSessionOnce.Do(func() {
		mediaSessionAsk = make(chan chan *mediaSession, 8)
		go serveMediaSession(mediaSessionAsk)
	})

	reply := make(chan *mediaSession, 1)
	select {
	case mediaSessionAsk <- reply:
	case <-time.After(250 * time.Millisecond):
		return nil
	}
	select {
	case got := <-reply:
		return got
	case <-time.After(2 * time.Second):
		return nil
	}
}

// serveMediaSession answers what the media session says, on one thread for the
// life of the bridge: a WinRT object belongs to the thread that made it, and Go
// moves a goroutine between threads.
func serveMediaSession(ask chan chan *mediaSession) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// Multi-threaded, as there's no window's message loop here. A process that
	// has done this already says so, and goes on: what follows says whether the
	// session can be read.
	_ = ole.RoInitialize(0)

	manager := mediaSessionManager()
	for reply := range ask {
		reply <- mediaSessionRead(manager)
	}
}

// mediaSessionManager is Windows' session manager, or nil when it can't be had.
func mediaSessionManager() *control.GlobalSystemMediaTransportControlsSessionManager {
	op, err := control.GlobalSystemMediaTransportControlsSessionManagerRequestAsync()
	if err != nil {
		return nil
	}
	defer op.Release()

	if !waitAsync(op) {
		return nil
	}
	raw, err := op.GetResults()
	if err != nil || raw == nil {
		return nil
	}
	return (*control.GlobalSystemMediaTransportControlsSessionManager)(raw)
}

// asyncBudget is how long one WinRT operation may take. They answer in a
// fraction of this, and a stalled one must not hold up the presence.
const asyncBudget = 1500 * time.Millisecond

// waitAsync waits for a WinRT operation to finish, and says whether it
// completed. The status is on IAsyncInfo, which an operation answers for and
// doesn't share a vtable with: casting one to the other reads the wrong slot,
// which answers "started" for ever.
func waitAsync(op *foundation.IAsyncOperation) bool {
	qi, err := op.QueryInterface(ole.NewGUID(foundation.GUIDIAsyncInfo))
	if err != nil {
		return false
	}
	info := (*foundation.IAsyncInfo)(unsafe.Pointer(qi))
	defer qi.Release()

	deadline := time.Now().Add(asyncBudget)
	for {
		status, err := info.GetStatus()
		if err != nil {
			return false
		}
		if status != foundation.AsyncStatusStarted {
			return status == foundation.AsyncStatusCompleted
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// mediaSessionRead is what MyGo's media session says, or nil when there's none.
func mediaSessionRead(manager *control.GlobalSystemMediaTransportControlsSessionManager) *mediaSession {
	if manager == nil {
		return nil
	}
	sessions, err := manager.GetSessions()
	if err != nil {
		return nil
	}
	defer sessions.Release()

	size, err := sessions.GetSize()
	if err != nil {
		return nil
	}
	for i := uint32(0); i < size; i++ {
		raw, err := sessions.GetAt(i)
		if err != nil || raw == nil {
			continue
		}
		session := (*control.GlobalSystemMediaTransportControlsSession)(raw)
		if !playsMyGo(session) {
			session.Release()
			continue
		}
		got := mediaSessionOf(session)
		session.Release()
		if got != nil {
			return got
		}
	}
	return nil
}

// playsMyGo is whether a session is the one MyGo Music opened.
func playsMyGo(session *control.GlobalSystemMediaTransportControlsSession) bool {
	aumid, err := session.GetSourceAppUserModelId()
	if err != nil {
		return false
	}
	aumid = strings.ToLower(aumid)
	return strings.Contains(aumid, "mygo") || strings.Contains(aumid, "egoist")
}

// mediaSessionOf reads one session, or answers nil when it says no track.
func mediaSessionOf(session *control.GlobalSystemMediaTransportControlsSession) *mediaSession {
	op, err := session.TryGetMediaPropertiesAsync()
	if err != nil {
		return nil
	}
	defer op.Release()

	if !waitAsync(op) {
		return nil
	}
	raw, err := op.GetResults()
	if err != nil || raw == nil {
		return nil
	}
	props := (*control.GlobalSystemMediaTransportControlsSessionMediaProperties)(raw)
	defer props.Release()

	got := &mediaSession{}
	got.Title, _ = props.GetTitle()
	got.Artist, _ = props.GetArtist()
	got.Album, _ = props.GetAlbumTitle()
	if got.Title == "" {
		return nil
	}

	if info, err := session.GetPlaybackInfo(); err == nil {
		if status, err := info.GetPlaybackStatus(); err == nil {
			got.Status = statusOf(status)
		}
		info.Release()
	}

	// The timeline is what makes a seek show: Windows keeps where the track is
	// and when the player said so.
	if tl, err := session.GetTimelineProperties(); err == nil {
		if pos, err := tl.GetPosition(); err == nil {
			got.Position = float64(pos.Duration) / 1e7
		}
		if end, err := tl.GetEndTime(); err == nil {
			got.Duration = float64(end.Duration) / 1e7
		}
		if upd, err := tl.GetLastUpdatedTime(); err == nil && upd.UniversalTime > 0 {
			// DateTime counts 100ns from 1601, less the 11,644,473,600 seconds
			// to the Unix epoch.
			got.UpdatedAt = upd.UniversalTime/10_000_000 - windowsToUnix
		}
		tl.Release()
	}
	return got
}

// windowsToUnix is the seconds between 1601, where Windows counts from, and
// 1970, where Unix does.
const windowsToUnix = 11_644_473_600

// statusOf reads a session's status. Only playing and paused are answered: a
// session saying anything else isn't one to take the queue's word from.
func statusOf(status control.GlobalSystemMediaTransportControlsSessionPlaybackStatus) string {
	switch status {
	case control.GlobalSystemMediaTransportControlsSessionPlaybackStatusPlaying:
		return Playing
	case control.GlobalSystemMediaTransportControlsSessionPlaybackStatusPaused:
		return Paused
	}
	return ""
}
