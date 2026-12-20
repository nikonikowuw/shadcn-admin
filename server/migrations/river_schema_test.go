package migrations

import (
	"regexp"
	"strconv"
	"testing"

	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
)

// TestRiverMigrationVersionsMatchLibrary guards against upgrading riverqueue/river
// without re-exporting the pinned schema in 00005_create_river_tables.sql.
// Failing here means the SQL migration and the library's expected schema versions drifted.
func TestRiverMigrationVersionsMatchLibrary(t *testing.T) {
	sqlBytes, err := FS.ReadFile("00005_create_river_tables.sql")
	if err != nil {
		t.Fatalf("read 00005_create_river_tables.sql: %v", err)
	}

	versionPattern := regexp.MustCompile(`\('main', (\d+)\)`)
	matches := versionPattern.FindAllSubmatch(sqlBytes, -1)
	if len(matches) == 0 {
		t.Fatal("expected river_migration seed rows in 00005_create_river_tables.sql")
	}

	sqlVersions := make(map[int]struct{}, len(matches))
	for _, match := range matches {
		version, convErr := strconv.Atoi(string(match[1]))
		if convErr != nil {
			t.Fatalf("parse river migration version %q: %v", match[1], convErr)
		}
		sqlVersions[version] = struct{}{}
	}

	// The driver pool is unused by AllVersions; nil only avoids opening a connection.
	migrator, err := rivermigrate.New(riverpgxv5.New(nil), nil)
	if err != nil {
		t.Fatalf("create river migrator: %v", err)
	}

	libraryVersions := migrator.AllVersions()
	for _, migration := range libraryVersions {
		if _, ok := sqlVersions[migration.Version]; !ok {
			t.Errorf("river library migration version %d is missing from 00005_create_river_tables.sql", migration.Version)
		}
		delete(sqlVersions, migration.Version)
	}
	for version := range sqlVersions {
		t.Errorf("00005_create_river_tables.sql seeds river version %d that the pinned library does not provide", version)
	}
}
