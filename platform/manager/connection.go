package manager

import (
	"context"
	"fmt"

	"github.com/pivotkernel/gothend/platform/database"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	pgsqlConnName string = "postgresql"
	redisConnName string = "redis"
)

func (m *DBManager) Connect() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for name, conn := range m.connections {
		if err := conn.Connect(); err != nil {
			m.log.Error("failed to connect", zap.String("name", name), zap.Error(err))
			return err
		}
	}

	m.log.Info("connected all connections")
	return nil
}

// Close gracefully closes all database connections
func (m *DBManager) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for name, conn := range m.connections {
		if err := conn.Close(); err != nil {
			m.log.Error("failed to close", zap.String("name", name), zap.Error(err))
			return err
		}
	}

	m.connections = make(map[string]database.Database)
	m.log.Info("closed all connections")
	return nil
}

// Ping all databases
func (m *DBManager) Ping(ctx context.Context) error {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for name, db := range m.connections {
		if err := db.Ping(ctx); err != nil {
			m.log.Warn("Database ping failed", zap.String("name", name), zap.Error(err))
			return err
		}
	}

	m.log.Info("All databases are reachable")
	return nil
}

// Postgres returns the GORM handle for the PostgreSQL connection.
//
// Call this at query time, not at construction time: PostgreSQL.Connect
// replaces the embedded handle during the fx start hook, so a value captured
// earlier would be the pre-connect placeholder. repository.New takes this
// method as its resolver for exactly that reason.
func (m *DBManager) Postgres() *gorm.DB {
	conn, err := m.Get(pgsqlConnName)
	if err != nil {
		m.log.Panic("postgresql connection not registered", zap.Error(err))
	}

	pg, ok := conn.(*database.PostgreSQL)
	if !ok {
		m.log.Panic("postgresql connection has unexpected type",
			zap.String("type", fmt.Sprintf("%T", conn)))
	}

	return pg.DB
}

func (m *DBManager) GetPostgreSQLConnName() string {
	return pgsqlConnName
}

func (m *DBManager) GetRedisConnName() string {
	return redisConnName
}
