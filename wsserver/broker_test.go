package wsserver_test

import (
	"context"
	"github.com/pivotkernel/gothend/internal/testenv"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/pivotkernel/gothend/config"
	"github.com/pivotkernel/gothend/storage/redis"
	"github.com/pivotkernel/gothend/wsserver"
	"go.uber.org/zap"
)

func redisForTest(t *testing.T) (*config.Config, *redis.Redis) {
	t.Helper()
	port := 56379 // the repository docker-compose.yml
	if v, err := strconv.Atoi(os.Getenv("REDIS_PORT")); err == nil {
		port = v
	}
	cfg := &config.Config{
		App:   &config.App{Name: "ws-broker-test-" + strconv.FormatInt(time.Now().UnixNano(), 36)},
		Redis: &config.Redis{Host: "localhost", Port: port, PoolSize: 4},
	}
	r, err := redis.New(cfg, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := r.Connect(ctx); err != nil {
		testenv.Unavailable(t, "no redis available: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return cfg, r
}

// Two brokers stand in for two replicas: a broadcast published through one
// must reach subscribers on both, and nothing outside the service's namespace.
func TestRedisBrokerFansOutAcrossReplicas(t *testing.T) {
	cfg, r := redisForTest(t)
	ctx := context.Background()

	type delivery struct{ room, frame string }
	start := func() (wsserver.Broker, chan delivery) {
		got := make(chan delivery, 4)
		b := wsserver.NewRedisBroker(cfg, r, zap.NewNop())
		if err := b.Start(ctx, func(room string, frame []byte) { got <- delivery{room, string(frame)} }); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = b.Close() })
		return b, got
	}
	a, gotA := start()
	_, gotB := start()

	// Another service on the same Redis must not be heard.
	otherCfg := *cfg
	otherCfg.App = &config.App{Name: cfg.App.Name + "-other"}
	if err := wsserver.NewRedisBroker(&otherCfg, r, zap.NewNop()).Publish(ctx, "news", []byte("foreign")); err != nil {
		t.Fatal(err)
	}

	if err := a.Publish(ctx, "news", []byte(`{"type":"headline"}`)); err != nil {
		t.Fatal(err)
	}
	for name, ch := range map[string]chan delivery{"publisher": gotA, "peer": gotB} {
		select {
		case d := <-ch:
			if d.room != "news" || d.frame != `{"type":"headline"}` {
				t.Errorf("%s got %+v", name, d)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("%s replica did not receive the broadcast", name)
		}
	}
}
