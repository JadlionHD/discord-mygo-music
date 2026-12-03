//go:build windows || darwin

package media

import "github.com/JadlionHD/discord-mygo-music/internal/session"

// Now is the track session.json has the queue on. Windows and macOS report a
// system media session through APIs this build doesn't bind, so the queue MyGo
// writes is what says what plays.
func Now(store *session.Store) *Playback {
	return fromSession(store)
}
