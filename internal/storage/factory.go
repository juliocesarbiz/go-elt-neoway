package storage

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// DriverConstructor is a constructor function that returns a Store implementation
// for a given DSN. Drivers register themselves with RegisterDriver.
type DriverConstructor func(ctx context.Context, dsn string) (Store, error)

var (
	drivers   = map[string]DriverConstructor{}
	driversMu sync.RWMutex
)

// RegisterDriver adds a storage driver constructor under a dialect name.
// It can be called from an init() function of the driver implementation.
func RegisterDriver(dialect string, ctor DriverConstructor) {
	if dialect == "" || ctor == nil {
		return
	}
	driversMu.Lock()
	defer driversMu.Unlock()
	drivers[strings.ToLower(dialect)] = ctor
}

// NewStore creates a Store for the provided dialect using a registered driver.
func NewStore(ctx context.Context, dialect, dsn string) (Store, error) {
	driversMu.RLock()
	ctor, ok := drivers[strings.ToLower(dialect)]
	driversMu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("dialeto não suportado: %s", dialect)
	}
	return ctor(ctx, dsn)
}
