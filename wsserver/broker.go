package wsserver

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/pivotkernel/gothend/config"
	"github.com/pivotkernel/gothend/storage/redis"
	goredis "github.com/redis/go-redis/v9"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

// Broker carries broadcasts to every replica's Hub. Publish sends a
// pre-encoded frame for a room; each replica's subscription hands it to
// deliver, which fans it out to that replica's local room members — the
// publishing replica included.
type Broker interface {
	Start(ctx context.Context, deliver func(room string, frame []byte)) error
	Publish(ctx context.Context, room string, frame []byte) error
	Close() error
}

// localBroker delivers in-process. It is the default, and correct whenever a
// service runs as a single replica.
type localBroker struct {
	deliver func(room string, frame []byte)
}

func (b *localBroker) Start(context.Context, func(string, []byte)) error { return nil }
func (b *localBroker) Close() error                                      { return nil }

func (b *localBroker) Publish(_ context.Context, room string, frame []byte) error {
	b.deliver(room, frame)
	return nil
}

// RedisBroker carries broadcasts between replicas over Redis pub/sub, so a
// client connected to any replica receives events published on any other.
// Requires gothend.Redis():
//
//	gothend.WebSocket(), gothend.Redis(), wsserver.RedisBroker(),
//
// Delivery is at-most-once, as with Redis pub/sub itself: a replica that is
// disconnected from Redis misses broadcasts sent meanwhile.
func RedisBroker() fx.Option {
	return fx.Provide(fx.Annotate(NewRedisBroker, fx.As(new(Broker))))
}

type redisBroker struct {
	redis  *redis.Redis
	prefix string
	log    *zap.Logger

	mu     sync.Mutex
	pubsub *goredis.PubSub
	done   chan struct{}
}

// NewRedisBroker namespaces channels by APP_NAME, so services sharing a Redis
// never see each other's rooms.
func NewRedisBroker(cfg *config.Config, r *redis.Redis, log *zap.Logger) *redisBroker {
	name := "service"
	if cfg.App != nil && cfg.App.Name != "" {
		name = cfg.App.Name
	}
	return &redisBroker{redis: r, prefix: "gothend:ws:" + name + ":", log: log.Named("websocket.redis")}
}

func (b *redisBroker) Start(ctx context.Context, deliver func(room string, frame []byte)) error {
	client := b.redis.Client()
	if client == nil {
		return errors.New("wsserver: redis broker needs gothend.Redis()")
	}
	ps := client.PSubscribe(ctx, b.prefix+"*")
	// Wait for the subscription to be confirmed, so broadcasts published right
	// after startup are not lost.
	if _, err := ps.Receive(ctx); err != nil {
		_ = ps.Close()
		return err
	}
	done := make(chan struct{})
	b.mu.Lock()
	b.pubsub, b.done = ps, done
	b.mu.Unlock()

	go func() {
		defer close(done)
		for msg := range ps.Channel() {
			deliver(strings.TrimPrefix(msg.Channel, b.prefix), []byte(msg.Payload))
		}
	}()
	return nil
}

func (b *redisBroker) Publish(ctx context.Context, room string, frame []byte) error {
	client := b.redis.Client()
	if client == nil {
		return errors.New("wsserver: redis is not connected")
	}
	return client.Publish(ctx, b.prefix+room, frame).Err()
}

func (b *redisBroker) Close() error {
	b.mu.Lock()
	ps, done := b.pubsub, b.done
	b.pubsub = nil
	b.mu.Unlock()
	if ps == nil {
		return nil
	}
	err := ps.Close()
	<-done
	return err
}
