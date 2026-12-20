//go:build integration

package sysconfig

import (
	"context"
	"os"
	"strconv"
	"sync"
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

	// Case-insensitive unique code constraint.
	if _, err := svc.CreateDictType(ctx, CreateDictTypeRequest{
		Code: "TEST_DICT_" + marker,
		Name: "Dup Dict",
	}); !isAppErrCode(err, CodeDictTypeAlreadyExists) {
		t.Fatalf("expected duplicate dict type conflict, got %v", err)
	}

	itemA, err := svc.CreateDictItem(ctx, dt.ID, &CreateDictItemRequest{
		Label:     "First",
		Value:     "first",
		Color:     "blue",
		SortOrder: 2,
		Status:    StatusActive,
		Remark:    "primary option",
	})
	if err != nil {
		t.Fatalf("CreateDictItem A: %v", err)
	}
	itemB, err := svc.CreateDictItem(ctx, dt.ID, &CreateDictItemRequest{
		Label:     "Hidden",
		Value:     "hidden",
		SortOrder: 1,
		Status:    StatusDisabled,
	})
	if err != nil {
		t.Fatalf("CreateDictItem hidden: %v", err)
	}

	// UpdateDictType must return the accurate item_count.
	updatedType, err := svc.UpdateDictType(ctx, dt.ID, UpdateDictTypeRequest{
		Name:        "Test Dict Renamed",
		Description: "updated",
		Status:      StatusActive,
	})
	if err != nil || updatedType.ItemCount != 2 {
		t.Fatalf("expected UpdateDictType item_count=2, got %+v err=%v", updatedType, err)
	}

	if _, err := svc.CreateDictItem(ctx, dt.ID, &CreateDictItemRequest{
		Label: "Dup",
		Value: "first",
	}); !isAppErrCode(err, CodeDictItemAlreadyExists) {
		t.Fatalf("expected duplicate item conflict, got %v", err)
	}
	if _, err := svc.UpdateDictItem(ctx, itemB.ID, &UpdateDictItemRequest{
		Label:  "Hidden",
		Value:  "first",
		Status: StatusDisabled,
	}); !isAppErrCode(err, CodeDictItemAlreadyExists) {
		t.Fatalf("expected duplicate item conflict on update, got %v", err)
	}
	if _, err := svc.CreateDictItem(ctx, uuid.Must(uuid.NewV7()), &CreateDictItemRequest{
		Label: "Orphan",
		Value: "orphan",
	}); !isAppErrCode(err, CodeDictTypeNotFound) {
		t.Fatalf("expected DICT_TYPE_NOT_FOUND for missing parent, got %v", err)
	}

	active, err := svc.LookupActiveDictItems(ctx, dictCode)
	if err != nil || len(active) != 1 || active[0].Value != itemA.Value || active[0].Remark != itemA.Remark {
		t.Fatalf("expected only active itemA lookup DTO, got %+v err=%v", active, err)
	}

	// Verify real PostgreSQL is_system SQL guards on both dict_types and dict_items.
	if _, err := pool.Exec(ctx, "UPDATE dict_types SET is_system = TRUE WHERE id = $1", dt.ID); err != nil {
		t.Fatalf("mark dict type system: %v", err)
	}
	if _, err := pool.Exec(ctx, "UPDATE dict_items SET is_system = TRUE WHERE id = $1", itemA.ID); err != nil {
		t.Fatalf("mark dict item system: %v", err)
	}
	if _, err := svc.UpdateDictType(ctx, dt.ID, UpdateDictTypeRequest{Name: "Test Dict", Status: StatusDisabled}); !isAppErrCode(err, CodeDictTypeSystemImmutable) {
		t.Fatalf("expected system dict type immutable on disable, got %v", err)
	}
	if err := svc.DeleteDictType(ctx, dt.ID); !isAppErrCode(err, CodeDictTypeSystemImmutable) {
		t.Fatalf("expected system dict type immutable on delete, got %v", err)
	}
	if _, err := svc.UpdateDictItem(ctx, itemA.ID, &UpdateDictItemRequest{Label: "First", Value: "renamed", Status: StatusActive}); !isAppErrCode(err, CodeDictItemSystemImmutable) {
		t.Fatalf("expected system dict item immutable on rename, got %v", err)
	}
	if _, err := svc.UpdateDictItem(ctx, itemA.ID, &UpdateDictItemRequest{Label: "First", Value: "first", Status: StatusDisabled}); !isAppErrCode(err, CodeDictItemSystemImmutable) {
		t.Fatalf("expected system dict item immutable on disable, got %v", err)
	}
	if err := svc.DeleteDictItem(ctx, itemA.ID); !isAppErrCode(err, CodeDictItemSystemImmutable) {
		t.Fatalf("expected system dict item immutable on delete, got %v", err)
	}
	if _, err := pool.Exec(ctx, "UPDATE dict_types SET is_system = FALSE WHERE id = $1", dt.ID); err != nil {
		t.Fatalf("unmark dict type system: %v", err)
	}

	if err := svc.DeleteDictType(ctx, dt.ID); err != nil {
		t.Fatalf("DeleteDictType cascade: %v", err)
	}
}

func TestIntegrationBatchUpsertRollbackAndConcurrentLock(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	svc := NewService(NewRepo(pool))

	keys := []string{"storage.max_upload_bytes", "storage.max_avatar_bytes", "retention.notification_days"}
	type snapshot struct {
		existed bool
		value   string
	}
	orig := make(map[string]snapshot, len(keys))
	for _, k := range keys {
		row, err := svc.GetConfigByKey(ctx, k)
		if err == nil {
			orig[k] = snapshot{existed: true, value: row.Value}
		} else {
			orig[k] = snapshot{existed: false}
		}
	}
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		for _, k := range keys {
			s := orig[k]
			if !s.existed {
				_, _ = pool.Exec(cleanupCtx, "DELETE FROM sys_configs WHERE lower(config_key) = lower($1)", k)
				continue
			}
			_, _ = pool.Exec(cleanupCtx, "UPDATE sys_configs SET config_value = $2 WHERE lower(config_key) = lower($1)", k, s.value)
		}
	})

	setBaseline := func() {
		if _, err := svc.BatchUpsertConfigs(ctx, &BatchUpsertConfigsRequest{
			Items: []BatchUpsertConfigItem{
				{Key: "storage.max_upload_bytes", Value: "20480", ValueType: ValueTypeNumber, GroupName: "storage"},
				{Key: "storage.max_avatar_bytes", Value: "2048", ValueType: ValueTypeNumber, GroupName: "storage"},
				{Key: "retention.notification_days", Value: "90", ValueType: ValueTypeNumber, GroupName: "retention"},
			},
		}); err != nil {
			t.Fatalf("set baseline batch: %v", err)
		}
	}
	setBaseline()

	// 1. Atomic rollback: invalid cross-field pair must roll back earlier writes in the same batch.
	_, err := svc.BatchUpsertConfigs(ctx, &BatchUpsertConfigsRequest{
		Items: []BatchUpsertConfigItem{
			{Key: "retention.notification_days", Value: "30", ValueType: ValueTypeNumber, GroupName: "retention"},
			{Key: "storage.max_upload_bytes", Value: "4096", ValueType: ValueTypeNumber, GroupName: "storage"},
			{Key: "storage.max_avatar_bytes", Value: "8192", ValueType: ValueTypeNumber, GroupName: "storage"},
		},
	})
	if !isAppErrCode(err, CodeConfigValueInvalid) {
		t.Fatalf("expected CONFIG_VALUE_INVALID for invalid batch pair, got %v", err)
	}
	for k, want := range map[string]string{
		"retention.notification_days": "90",
		"storage.max_upload_bytes":    "20480",
		"storage.max_avatar_bytes":    "2048",
	} {
		got, getErr := svc.GetConfigByKey(ctx, k)
		if getErr != nil || got.Value != want {
			t.Fatalf("rollback check failed for %s: got=%q want=%q err=%v", k, got.Value, want, getErr)
		}
	}

	// 2. Atomic paired update succeeds regardless of item order.
	if _, err = svc.BatchUpsertConfigs(ctx, &BatchUpsertConfigsRequest{
		Items: []BatchUpsertConfigItem{
			{Key: "storage.max_upload_bytes", Value: "4096", ValueType: ValueTypeNumber, GroupName: "storage"},
			{Key: "storage.max_avatar_bytes", Value: "4096", ValueType: ValueTypeNumber, GroupName: "storage"},
			{Key: "retention.notification_days", Value: "45", ValueType: ValueTypeNumber, GroupName: "retention"},
		},
	}); err != nil {
		t.Fatalf("expected valid paired batch to commit, got %v", err)
	}

	// 3. Concurrent cross-field updates serialized by WithConfigLock never leave avatar > upload.
	for round := range 20 {
		setBaseline()
		uploadRow, getErr := svc.GetConfigByKey(ctx, "storage.max_upload_bytes")
		if getErr != nil {
			t.Fatalf("round %d get upload: %v", round, getErr)
		}
		avatarRow, getErr := svc.GetConfigByKey(ctx, "storage.max_avatar_bytes")
		if getErr != nil {
			t.Fatalf("round %d get avatar: %v", round, getErr)
		}

		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_, _ = svc.UpdateConfig(ctx, uploadRow.ID, &UpdateConfigRequest{
				Value:     "2048",
				ValueType: ValueTypeNumber,
				GroupName: "storage",
			})
		}()
		go func() {
			defer wg.Done()
			<-start
			_, _ = svc.UpdateConfig(ctx, avatarRow.ID, &UpdateConfigRequest{
				Value:     "10240",
				ValueType: ValueTypeNumber,
				GroupName: "storage",
			})
		}()
		close(start)
		wg.Wait()

		afterUpload, errU := svc.GetConfigByKey(ctx, "storage.max_upload_bytes")
		afterAvatar, errA := svc.GetConfigByKey(ctx, "storage.max_avatar_bytes")
		if errU != nil || errA != nil {
			t.Fatalf("round %d read after race: errU=%v errA=%v", round, errU, errA)
		}
		uVal, errU := strconv.ParseInt(afterUpload.Value, 10, 64)
		aVal, errA := strconv.ParseInt(afterAvatar.Value, 10, 64)
		if errU != nil || errA != nil {
			t.Fatalf("round %d parse after race: errU=%v errA=%v", round, errU, errA)
		}
		if aVal > uVal {
			t.Fatalf("round %d cross-field invariant broken: avatar=%d > upload=%d", round, aVal, uVal)
		}
	}
}
