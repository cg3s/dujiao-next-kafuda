package gormstore_test

import (
	"testing"
	"time"

	"github.com/dujiao-next/internal/modules/smsverify/domain"
	"github.com/dujiao-next/internal/modules/smsverify/infrastructure/gormstore"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func catalogTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	if err := db.AutoMigrate(&domain.CatalogCache{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestCatalogMetadataDoesNotLoadOrDecodeJSON(t *testing.T) {
	db := catalogTestDB(t)
	store := gormstore.New(db)
	if metadata, err := store.GetCatalogCacheMetadata("missing"); err != nil || metadata != nil {
		t.Fatalf("missing metadata = %+v, %v", metadata, err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	// An invalid JSON payload makes any accidental full-row scan fail. The
	// metadata path must still succeed because it never selects services_json.
	if err := db.Exec("INSERT INTO sms_verify_catalog_cache (profile, services_json, synced_at, updated_at) VALUES (?, ?, ?, ?)", domain.DefaultProfile, "invalid-json", now, now).Error; err != nil {
		t.Fatal(err)
	}
	metadata, err := store.GetCatalogCacheMetadata(domain.DefaultProfile)
	if err != nil || metadata == nil || metadata.Profile != domain.DefaultProfile || metadata.SyncedAt == nil || !metadata.SyncedAt.Equal(now) || !metadata.UpdatedAt.Equal(now) {
		t.Fatalf("metadata query read payload or lost timestamps: %+v, %v", metadata, err)
	}
	if _, err := store.GetCatalogCache(domain.DefaultProfile); err == nil {
		t.Fatal("fixture must reject a full JSON scan")
	}
}

func TestCatalogSaveReturnsThePersistedVersionOnInsertAndUpdate(t *testing.T) {
	db := catalogTestDB(t)
	// Make an implicit GORM auto-update timestamp observably different from
	// the version assigned by SaveCatalogCache, independent of clock resolution.
	db.NowFunc = func() time.Time { return time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC) }
	store := gormstore.New(db)
	for _, name := range []string{"insert", "update"} {
		t.Run(name, func(t *testing.T) {
			syncedAt := time.Now().UTC()
			cache := &domain.CatalogCache{Profile: domain.DefaultProfile, SyncedAt: &syncedAt}
			if err := store.SaveCatalogCache(cache); err != nil {
				t.Fatal(err)
			}
			metadata, err := store.GetCatalogCacheMetadata(domain.DefaultProfile)
			if err != nil || metadata == nil || !metadata.UpdatedAt.Equal(cache.UpdatedAt) || metadata.SyncedAt == nil || !metadata.SyncedAt.Equal(syncedAt) {
				t.Fatalf("saved version differs from persisted metadata: saved=%+v metadata=%+v err=%v", cache, metadata, err)
			}
		})
	}
}
