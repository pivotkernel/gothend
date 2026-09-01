package manager

import (
	"fmt"
	"sync"

	"github.com/pivotkernel/gothend/internal/config"
	"github.com/pivotkernel/gothend/platform/database"
	"go.uber.org/zap"
)

// Centralized database connection manager
type DBManager struct {
	mu          sync.RWMutex
	connections map[string]database.Database

	cfg *config.Config
	log *zap.Logger
}

func NewDBManager(
	cfg *config.Config,
	log *zap.Logger,
) *DBManager {
	pdb, err := database.NewPostgreSQL(cfg, log)
	if err != nil {
		log.Fatal("Failed to create PostgreSQL connection", zap.Error(err))
	}

	rdb, err := database.NewRedis(cfg, log)
	if err != nil {
		log.Fatal("Failed to create Redis connection", zap.Error(err))
	}

	m := &DBManager{
		connections: make(map[string]database.Database),
		cfg:         cfg,
		log:         log.Named("DBManager"),
	}

	m.Register("postgresql", pdb)
	m.Register("redis", rdb)
	return m
}

func (m *DBManager) Register(name string, db database.Database) database.Database {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.connections[name]; exists {
		m.log.Warn("connection already registered", zap.String("name", name))
		return nil
	}

	m.connections[name] = db
	m.log.Info("connection registered", zap.String("name", name))
	return m.connections[name]
}

func (m *DBManager) Get(name string) (database.Database, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	conn, exists := m.connections[name]
	if !exists {
		return nil, fmt.Errorf("connection not found: %s", name)
	}

	return conn, nil
}

func (m *DBManager) Must(name string) database.Database {
	conn, err := m.Get(name)
	if err != nil {
		panic(err)
	}

	if err := conn.Connect(); err != nil {
		panic(fmt.Sprintf("failed to connect database: %v", err))
	}

	return conn
}
