package wsserver

import (
	"context"
	"sync"

	"github.com/coder/websocket"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

// Hub tracks open connections and their rooms, and fans broadcasts out.
//
// Inject it anywhere — an HTTP handler, a gRPC handler, a background job — to
// push to sockets:
//
//	hub.Broadcast(ctx, "todos", "todo.created", todo)
type Hub struct {
	mu    sync.RWMutex
	conns map[string]*Conn
	rooms map[string]map[*Conn]struct{}

	broker Broker
	log    *zap.Logger
}

type HubParams struct {
	fx.In
	Log *zap.Logger

	// Broker carries broadcasts between replicas. Absent, broadcasts are
	// delivered in-process only — correct for a single replica.
	Broker Broker `optional:"true"`
}

func NewHub(p HubParams) *Hub {
	h := &Hub{
		conns: map[string]*Conn{},
		rooms: map[string]map[*Conn]struct{}{},
		log:   p.Log.Named("websocket"),
	}
	h.broker = p.Broker
	if h.broker == nil {
		h.broker = &localBroker{deliver: h.deliver}
	}
	return h
}

// Broadcast sends an event to every connection in room, on every replica the
// Broker reaches. The payload is encoded once.
func (h *Hub) Broadcast(ctx context.Context, room, msgType string, data any) error {
	payload, err := encodeData(data)
	if err != nil {
		return err
	}
	frame, err := encode(Message{Type: msgType, Data: payload})
	if err != nil {
		return err
	}
	return h.broker.Publish(ctx, room, frame)
}

// Send pushes an event to one connection on this replica, by ID.
func (h *Hub) Send(connID, msgType string, data any) error {
	h.mu.RLock()
	c := h.conns[connID]
	h.mu.RUnlock()
	if c == nil {
		return ErrConnClosed
	}
	return c.Send(msgType, data)
}

// Connections reports how many sockets are open on this replica.
func (h *Hub) Connections() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.conns)
}

// deliver fans a pre-encoded frame out to the room's local members. Brokers
// call it for every broadcast, including this replica's own.
func (h *Hub) deliver(room string, frame []byte) {
	h.mu.RLock()
	members := make([]*Conn, 0, len(h.rooms[room]))
	for c := range h.rooms[room] {
		members = append(members, c)
	}
	h.mu.RUnlock()
	for _, c := range members {
		c.enqueue(frame)
	}
}

func (h *Hub) add(c *Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.conns[c.id] = c
}

func (h *Hub) remove(c *Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.conns, c.id)
	c.mu.Lock()
	defer c.mu.Unlock()
	for room := range c.rooms {
		h.dropMember(room, c)
	}
	clear(c.rooms)
}

func (h *Hub) join(c *Conn, room string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.conns[c.id] != c {
		return // already disconnected
	}
	if h.rooms[room] == nil {
		h.rooms[room] = map[*Conn]struct{}{}
	}
	h.rooms[room][c] = struct{}{}
	c.mu.Lock()
	c.rooms[room] = struct{}{}
	c.mu.Unlock()
}

func (h *Hub) leave(c *Conn, room string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.dropMember(room, c)
	c.mu.Lock()
	delete(c.rooms, room)
	c.mu.Unlock()
}

// dropMember requires h.mu held.
func (h *Hub) dropMember(room string, c *Conn) {
	if members := h.rooms[room]; members != nil {
		delete(members, c)
		if len(members) == 0 {
			delete(h.rooms, room)
		}
	}
}

func (h *Hub) start(ctx context.Context) error {
	return h.broker.Start(ctx, h.deliver)
}

// stop closes every socket with 1001 Going Away. http.Server.Shutdown does
// not wait for hijacked connections, so without this a deploy would cut
// sockets off mid-frame instead of telling clients to reconnect.
func (h *Hub) stop(context.Context) error {
	h.mu.RLock()
	conns := make([]*Conn, 0, len(h.conns))
	for _, c := range h.conns {
		conns = append(conns, c)
	}
	h.mu.RUnlock()

	var wg sync.WaitGroup
	for _, c := range conns {
		wg.Go(func() { c.Close(websocket.StatusGoingAway, "server shutting down") })
	}
	wg.Wait()
	return h.broker.Close()
}
