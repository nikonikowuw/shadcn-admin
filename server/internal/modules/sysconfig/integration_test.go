//go:build integration

package sysconfig

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/platform/database"
	"tianshu/server/migrations"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping real PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := database.MigrateUp(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate test db: %v", err)
	}
	return pool
}

func TestIntegrationSysconfigAndDictCRUD(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	svc := NewService(NewRepo(pool))

	marker := uuid.NewString()[:8]
	cfgKey := "test.key_" + marker
	dictCode := "test_dict_" + marker

	cfg, err := svc.CreateConfig(ctx, &CreateConfigRequest{
		Key:         cfgKey,
		Value:       `{"limit":10}`,
		ValueType:   ValueTypeJSON,
		GroupName:   "test",
		Description: "integration test 100%",
		IsPublic:    true,
	})
	if err != nil {
		t.Fatalf("CreateConfig: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM sys_configs WHERE id = $1", cfg.ID)
	})

	listed, err := svc.ListConfigs(ctx, "test", "100%")
	if err != nil || len(listed) != 1 || listed[0].ID != cfg.ID {
		t.Fatalf("expected LIKE-escaped match for 100%%, got %+v err=%v", listed, err)
	}

	pub, err := svc.ListPublicConfigs(ctx)
	if err != nil {
		t.Fatalf("ListPublicConfigs: %v", err)
	}
	var foundPub bool
	for _, p := range pub {
		if p.Key == cfgKey {
			foundPub = true
		}
	}
	if !foundPub {
		t.Fatalf("expected public config %s in ListPublicConfigs", cfgKey)
	}

	dt, err := svc.CreateDictType(ctx, CreateDictTypeRequest{
		Code: dictCode,
		Name: "Test Dict",
	})
	if err != nil {
		t.Fatalf("CreateDictType: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM dict_types WHERE id = $1", dt.ID)
	})

	itemA, err := svc.CreateDictItem(ctx, dt.ID, &CreateDictItemRequest{
		Label:     "First",
		Value:     "first",
		Color:     "blue",
		SortOrder: 2,
		Status:    StatusActive,
	})
	if err != nil {
		t.Fatalf("CreateDictItem A: %v", err)
	}
	if _, err := svc.CreateDictItem(ctx, dt.ID, &CreateDictItemRequest{
		Label:     "Hidden",
		Value:     "hidden",
		SortOrder: 1,
		Status:    StatusDisabled,
	}); err != nil {
		t.Fatalf("CreateDictItem hidden: %v", err)
	}

	if _, err := svc.CreateDictItem(ctx, dt.ID, &CreateDictItemRequest{
		Label: "Dup",
		Value: "first",
	}); !isAppErrCode(err, CodeDictItemAlreadyExists) {
		t.Fatalf("expected duplicate item conflict, got %v", err)
	}

	active, err := svc.LookupActiveDictItems(ctx, dictCode)
	if err != nil || len(active) != 1 || active[0].ID != itemA.ID {
		t.Fatalf("expected only active itemA, got %+v err=%v", active, err)
	}

	if err := svc.DeleteDictType(ctx, dt.ID); err != nil {
		t.Fatalf("DeleteDictType cascade: %v", err)
	}
}
