package postgres

import (
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pivotkernel/gothend/config"
)

// Credentials with DSN metacharacters must survive the round trip through pgx's
// own parser — that is the reason PostgresDSN builds a URL.
func TestPostgresDSNEscapesCredentials(t *testing.T) {
	cfg := &config.PostgreSQL{
		Host:     "db.internal",
		Port:     5432,
		User:     "svc user",
		Password: `p@ss w/'rd"?#`,
		Database: "billing",
		SSLMode:  "disable",
	}

	parsed, err := pgx.ParseConfig(DSN(cfg))
	if err != nil {
		t.Fatalf("pgx rejected DSN: %v", err)
	}

	if parsed.Host != cfg.Host || parsed.Port != uint16(cfg.Port) {
		t.Errorf("host = %s:%d, want %s:%d", parsed.Host, parsed.Port, cfg.Host, cfg.Port)
	}
	if parsed.User != cfg.User {
		t.Errorf("user = %q, want %q", parsed.User, cfg.User)
	}
	if parsed.Password != cfg.Password {
		t.Errorf("password = %q, want %q", parsed.Password, cfg.Password)
	}
	if parsed.Database != cfg.Database {
		t.Errorf("database = %q, want %q", parsed.Database, cfg.Database)
	}
	if parsed.TLSConfig != nil {
		t.Errorf("sslmode=disable should leave TLS off")
	}
}
