package kit

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

// migrateBudget mirrors the composition root's migration deadline.
const migrateBudget = 30 * time.Second

// containerOnce + sharedURL lazily start ONE Postgres testcontainer per
// process: suite-wide shared container (same economics the old
// testsupport provided), skipped cleanly without Docker.
var (
	containerOnce sync.Once
	sharedURL     string
	sharedErr     error
)

// SharedDatabaseURL returns the connection string of the shared
// testcontainer Postgres, starting it on first use. Tests skip when
// Docker is unavailable (TEST_NO_DOCKER or no docker daemon reachable).
func SharedDatabaseURL(t *testing.T) string {
	t.Helper()
	if os.Getenv("TEST_NO_DOCKER") != "" {
		t.Skip("testcontainers disabled by TEST_NO_DOCKER")
	}
	containerOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		var pgContainer *postgres.PostgresContainer
		pgContainer, sharedErr = postgres.RunContainer(ctx,
			testcontainers.WithImage("postgres:16-alpine"),
		)
		if sharedErr != nil {
			return
		}
		sharedURL, sharedErr = pgContainer.ConnectionString(ctx, "sslmode=disable")
	})
	if sharedErr != nil {
		t.Skipf("testcontainer postgres unavailable: %v", sharedErr)
	}
	return sharedURL
}
