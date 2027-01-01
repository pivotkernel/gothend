package wsserver

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/coder/websocket"
	appctx "github.com/pivotkernel/gothend/appctx"
	"github.com/pivotkernel/gothend/apperror"
)

// Connection tuning. Variables rather than constants so tests can shorten them.
var (
	// pingInterval keeps idle connections alive through proxies and detects
	// peers that vanished without a close frame.
	pingInterval = 30 * time.Second
	// pongTimeout bounds how long a ping may wait for its pong.
	pongTimeout = 10 * time.Second
	// writeTimeout bounds a single frame write to a slow peer.
	writeTimeout = 10 * time.Second
)

const (
	// MaxMessageBytes caps an inbound frame, matching the GraphQL body cap.
	MaxMessageBytes = 1 << 20

	// sendBuffer is how many outbound frames may queue per connection. A peer
	// that falls this far behind is disconnected rather than allowed to hold
	// memory or stall broadcasts to everyone else.
	sendBuffer = 64
)

// ErrConnClosed is returned when sending to a connection that has closed.
var ErrConnClosed = errors.New("wsserver: connection closed")

// Conn is one open socket.
type Conn struct {
	id   string
	ws   *websocket.Conn
	hub  *Hub
	info appctx.RequestInfo

	// ctx is the upgrade request's context — policies already applied — and is
	// cancelled when the connection closes.
	ctx    context.Context
	cancel context.CancelFunc

	send chan []byte

	mu     sync.Mutex
	rooms  map[string]struct{}
	values map[any]any

	closeOnce sync.Once
}

func newConn(ctx context.Context, ws *websocket.Conn, hub *Hub, info appctx.RequestInfo) *Conn {
	ctx, cancel := context.WithCancel(ctx)
	return &Conn{
		id:     appctx.RequestID(ctx),
		ws:     ws,
		hub:    hub,
		info:   info,
		ctx:    ctx,
		cancel: cancel,
		send:   make(chan []byte, sendBuffer),
		rooms:  map[string]struct{}{},
		values: map[any]any{},
	}
}

// ID identifies the connection. It is the request ID of the upgrade, so the
// connection's own log line and its messages can be correlated.
func (c *Conn) ID() string { return c.id }

// Context is the connection's context: whatever the upgrade's policies put
// there (an authenticated identity, say), cancelled when the socket closes.
func (c *Conn) Context() context.Context { return c.ctx }

// Set stores per-connection state, such as the user a socket belongs to.
func (c *Conn) Set(key, value any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.values[key] = value
}

// Get reads per-connection state stored with Set.
func (c *Conn) Get(key any) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.values[key]
	return v, ok
}

// Send pushes an event to this connection only.
func (c *Conn) Send(msgType string, data any) error {
	payload, err := encodeData(data)
	if err != nil {
		return err
	}
	frame, err := encode(Message{Type: msgType, Data: payload})
	if err != nil {
		return err
	}
	if !c.enqueue(frame) {
		return ErrConnClosed
	}
	return nil
}

// Join adds the connection to a room, for Hub.Broadcast.
func (c *Conn) Join(room string) { c.hub.join(c, room) }

// Leave removes the connection from a room.
func (c *Conn) Leave(room string) { c.hub.leave(c, room) }

// Rooms lists the rooms the connection is in.
func (c *Conn) Rooms() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	rooms := make([]string, 0, len(c.rooms))
	for room := range c.rooms {
		rooms = append(rooms, room)
	}
	return rooms
}

// Close closes the connection with a status code and reason.
func (c *Conn) Close(code websocket.StatusCode, reason string) {
	c.closeOnce.Do(func() {
		// Close before cancelling: cancelling first would make the pending
		// Read tear the socket down without the close handshake.
		_ = c.ws.Close(code, reason)
		c.cancel()
	})
}

// enqueue queues a frame without blocking. A full buffer means the peer is not
// keeping up; it is disconnected so it cannot stall broadcasts to others.
func (c *Conn) enqueue(frame []byte) bool {
	if c.ctx.Err() != nil {
		return false
	}
	select {
	case c.send <- frame:
		return true
	default:
		go c.Close(websocket.StatusPolicyViolation, "slow consumer")
		return false
	}
}

func (c *Conn) reply(id, msgType string, out any) {
	payload, err := encodeData(out)
	if err != nil {
		c.replyError(id, msgType, apperror.Resolve(err))
		return
	}
	if frame, err := encode(Message{ID: id, Type: msgType, Data: payload}); err == nil {
		c.enqueue(frame)
	}
}

func (c *Conn) replyError(id, msgType string, perr *apperror.Error) {
	if msgType == "" {
		msgType = "error"
	}
	frame, err := encode(Message{ID: id, Type: msgType, Error: &Error{Code: perr.ErrorCode, Message: perr.Error()}})
	if err == nil {
		c.enqueue(frame)
	}
}

// writeLoop is the connection's only writer: queued frames and keepalive pings.
func (c *Conn) writeLoop() {
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-c.ctx.Done():
			return
		case frame := <-c.send:
			ctx, cancel := context.WithTimeout(c.ctx, writeTimeout)
			err := c.ws.Write(ctx, websocket.MessageText, frame)
			cancel()
			if err != nil {
				c.Close(websocket.StatusGoingAway, "write failed")
				return
			}
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(c.ctx, pongTimeout)
			err := c.ws.Ping(ctx)
			cancel()
			if err != nil {
				c.Close(websocket.StatusGoingAway, "ping timeout")
				return
			}
		}
	}
}
