// Package ipc speaks Discord's local IPC protocol: an 8-byte header of opcode
// and payload length, little-endian, then a UTF-8 JSON body.
package ipc

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"
)

// The opcodes Discord's local socket uses.
const (
	OpHandshake int32 = 0
	OpFrame     int32 = 1
	OpClose     int32 = 2
	OpPing      int32 = 3
	OpPong      int32 = 4
)

// maxBody is more than any frame Discord sends, and keeps a corrupt length
// from asking for a huge allocation.
const maxBody = 8 << 20

// writeTimeout bounds a frame's write. A pipe whose reader has stopped taking
// what it is sent blocks the writer forever otherwise, which is how a shutdown
// comes to hang after the presence was built but before the process exits.
const writeTimeout = 2 * time.Second

// Frame is one message from Discord.
type Frame struct {
	Opcode int32
	Body   []byte
}

// Conn is a connection to the local Discord client.
type Conn struct {
	rw io.ReadWriteCloser
	mu sync.Mutex
}

func newConn(rw io.ReadWriteCloser) *Conn { return &Conn{rw: rw} }

// Dial connects to the first discord-ipc-N endpoint that answers, and says
// which one it was.
func Dial() (*Conn, string, error) {
	var lastErr error
	for _, path := range candidates() {
		rw, err := open(path)
		if err != nil {
			lastErr = err
			continue
		}
		return newConn(rw), path, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no discord-ipc endpoint to connect to")
	}
	return nil, "", lastErr
}

// deadliner is a connection that can bound how long a write may take. A named
// pipe in overlapped mode answers it, so a Discord that stopped reading can't
// hold the bridge; a connection that doesn't is written to as before.
type deadliner interface{ SetWriteDeadline(time.Time) error }

// Send writes a frame whose payload is marshalled as compact JSON.
func (c *Conn) Send(opcode int32, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	var header [8]byte
	binary.LittleEndian.PutUint32(header[0:4], uint32(opcode))
	binary.LittleEndian.PutUint32(header[4:8], uint32(len(body)))
	c.mu.Lock()
	defer c.mu.Unlock()
	if d, ok := c.rw.(deadliner); ok {
		if err := d.SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
			return err
		}
		defer d.SetWriteDeadline(time.Time{})
	}
	if _, err := c.rw.Write(header[:]); err != nil {
		return err
	}
	_, err = c.rw.Write(body)
	return err
}

// Receive reads the next frame, waiting for it to arrive.
func (c *Conn) Receive() (Frame, error) {
	var header [8]byte
	if _, err := io.ReadFull(c.rw, header[:]); err != nil {
		return Frame{}, err
	}
	opcode := int32(binary.LittleEndian.Uint32(header[0:4]))
	length := binary.LittleEndian.Uint32(header[4:8])
	if length > maxBody {
		return Frame{}, fmt.Errorf("frame body of %d bytes is more than Discord sends", length)
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(c.rw, body); err != nil {
		return Frame{}, err
	}
	return Frame{Opcode: opcode, Body: body}, nil
}

// Close hangs up.
func (c *Conn) Close() error { return c.rw.Close() }
