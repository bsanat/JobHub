package services

import (
	"context"
	"errors"
	"time"

	"jobhub-ai/backend/internal/database"
)

type DatabasePinger interface{ Ping(context.Context) error }
type HealthService struct{ database DatabasePinger }

// ErrSchemaOutdated means the code is newer than the database: migrations were not applied.
var ErrSchemaOutdated = errors.New("database schema is older than the code")

// SchemaState is what the health endpoint reports about migrations.
type SchemaState struct {
	Current  int  `json:"current"`
	Expected int  `json:"expected"`
	Dirty    bool `json:"dirty"`
}

func NewHealthService(database DatabasePinger) *HealthService {
	return &HealthService{database: database}
}
func (s *HealthService) Check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return s.database.Ping(ctx)
}

// Schema compares the applied migration with the one this build needs.
func (s *HealthService) Schema(ctx context.Context) (SchemaState, error) {
	db, ok := s.database.(database.RowQuerier)
	if !ok {
		return SchemaState{Expected: database.ExpectedSchemaVersion}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	version, dirty, err := database.SchemaVersion(ctx, db)
	state := SchemaState{Current: version, Expected: database.ExpectedSchemaVersion, Dirty: dirty}
	if err != nil {
		return state, err
	}
	if dirty || version < database.ExpectedSchemaVersion {
		return state, ErrSchemaOutdated
	}
	return state, nil
}
