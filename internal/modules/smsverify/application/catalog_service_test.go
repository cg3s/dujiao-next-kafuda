package application

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/dujiao-next/internal/modules/smsverify/contract"
	"github.com/dujiao-next/internal/modules/smsverify/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

type catalogReadStore struct {
	contract.Store
	mu               sync.Mutex
	cache            *domain.CatalogCache
	fullReads        int
	metadataReads    int
	fullReadErr      error
	metadataErr      error
	microsecondTimes bool
}

func (s *catalogReadStore) GetCatalogCache(string) (*domain.CatalogCache, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fullReads++
	return s.cache, s.fullReadErr
}

func (s *catalogReadStore) GetCatalogCacheMetadata(string) (*domain.CatalogCacheMetadata, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.metadataReads++
	if s.metadataErr != nil || s.cache == nil {
		return nil, s.metadataErr
	}
	metadata := cloneCatalogMetadata(&domain.CatalogCacheMetadata{
		Profile: s.cache.Profile, SyncedAt: s.cache.SyncedAt, UpdatedAt: s.cache.UpdatedAt,
	})
	if s.microsecondTimes {
		metadata.UpdatedAt = metadata.UpdatedAt.Truncate(time.Microsecond)
		if metadata.SyncedAt != nil {
			syncedAt := metadata.SyncedAt.Truncate(time.Microsecond)
			metadata.SyncedAt = &syncedAt
		}
	}
	return metadata, nil
}

func catalogFixture(t *testing.T, syncedAt, updatedAt time.Time, price string) *domain.CatalogCache {
	t.Helper()
	items, err := marshalToGenericSlice([]contract.CatalogServiceItem{{
		ServiceCode: "test", ServiceName: "Test service", MinPrice: price, Currency: "USD",
		Countries: []contract.CatalogCountryOffer{{CountryCode: "us", CountryName: "United States", SaleAmount: price, Currency: "USD", Stock: 1}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return &domain.CatalogCache{Profile: domain.DefaultProfile, SyncedAt: &syncedAt, UpdatedAt: updatedAt, ServicesJSON: jsonmap.JSON{"items": items}}
}

func expireCatalogMemory(s *CatalogService) {
	s.memMu.Lock()
	defer s.memMu.Unlock()
	copy := *s.mem
	copy.loadedAt = time.Now().Add(-time.Hour)
	s.mem = &copy
}

func TestCatalogMemoryExpiryChecksMetadataWithoutReloadingJSON(t *testing.T) {
	now := time.Now().UTC()
	store := &catalogReadStore{cache: catalogFixture(t, now, now, "2.00")}
	service := NewCatalogService(store, nil)
	first, err := service.getMemorySnapshot()
	if err != nil || store.fullReads != 1 {
		t.Fatalf("cold load: fullReads=%d err=%v", store.fullReads, err)
	}
	store.fullReadErr = errors.New("unchanged catalog JSON must not be loaded")
	for range 3 {
		expireCatalogMemory(service)
		next, err := service.getMemorySnapshot()
		if err != nil || next.items[0].MinPrice != "2.00" || !next.syncedAt.Equal(*first.syncedAt) {
			t.Fatalf("metadata-only refresh lost the cached catalog: %+v, %v", next, err)
		}
	}
	if store.fullReads != 1 || store.metadataReads != 3 {
		t.Fatalf("unchanged catalog was reloaded: full=%d metadata=%d", store.fullReads, store.metadataReads)
	}
	store.fullReadErr = nil
	service.InvalidateCache()
	if _, err := service.getMemorySnapshot(); err != nil || store.fullReads != 2 {
		t.Fatalf("explicit invalidation did not reload: reads=%d err=%v", store.fullReads, err)
	}
}

func TestCatalogMemoryDetectsPriceChangesWithoutNewUpstreamSync(t *testing.T) {
	now := time.Now().UTC()
	store := &catalogReadStore{cache: catalogFixture(t, now, now, "2.00")}
	service := NewCatalogService(store, nil)
	if _, err := service.getMemorySnapshot(); err != nil {
		t.Fatal(err)
	}
	// Another process recomputes local pricing, retaining the upstream synced_at.
	store.cache = catalogFixture(t, now, now.Add(time.Minute), "3.00")
	expireCatalogMemory(service)
	result, err := service.getMemorySnapshot()
	if err != nil || result.items[0].MinPrice != "3.00" || result.offersByKey["test\x00us"].offer.SaleAmount != "3.00" || !result.syncedAt.Equal(now) {
		t.Fatalf("repriced catalog remained stale: %+v err=%v", result, err)
	}
	if store.fullReads != 2 || store.metadataReads != 1 {
		t.Fatalf("price change reads: full=%d metadata=%d", store.fullReads, store.metadataReads)
	}
	store.cache = catalogFixture(t, now.Add(time.Minute), now.Add(time.Minute), "4.00")
	expireCatalogMemory(service)
	result, err = service.getMemorySnapshot()
	if err != nil || result.items[0].MinPrice != "4.00" || !result.syncedAt.Equal(now.Add(time.Minute)) {
		t.Fatalf("upstream snapshot change was missed: %+v err=%v", result, err)
	}
}

func TestCatalogMemoryHandlesMissingSnapshotsAndReadFailures(t *testing.T) {
	now := time.Now().UTC()
	store := &catalogReadStore{cache: catalogFixture(t, now, now, "2.00")}
	service := NewCatalogService(store, nil)
	if _, err := service.getMemorySnapshot(); err != nil {
		t.Fatal(err)
	}
	expireCatalogMemory(service)
	metadataErr := errors.New("metadata unavailable")
	store.metadataErr = metadataErr
	if _, err := service.getMemorySnapshot(); !errors.Is(err, metadataErr) {
		t.Fatalf("metadata failure was hidden: %v", err)
	}
	if time.Since(service.mem.loadedAt) < service.memTTL {
		t.Fatal("failed metadata check extended the cached price lifetime")
	}
	store.metadataErr = nil
	store.cache = catalogFixture(t, now, now.Add(time.Minute), "3.00")
	store.fullReadErr = errors.New("catalog unavailable")
	if _, err := service.getMemorySnapshot(); !errors.Is(err, store.fullReadErr) {
		t.Fatalf("changed catalog read failure was hidden: %v", err)
	}
	store.fullReadErr = nil
	store.cache = nil
	result, err := service.getMemorySnapshot()
	if err != nil || len(result.items) != 0 || result.syncedAt != nil {
		t.Fatalf("deleted catalog remained available: %+v err=%v", result, err)
	}
	readsBefore := store.fullReads
	expireCatalogMemory(service)
	if _, err := service.getMemorySnapshot(); err != nil || store.fullReads != readsBefore {
		t.Fatalf("missing snapshot unnecessarily fetched JSON: reads=%d err=%v", store.fullReads, err)
	}
	store.cache = catalogFixture(t, now.Add(time.Minute), now.Add(time.Minute), "4.00")
	expireCatalogMemory(service)
	result, err = service.getMemorySnapshot()
	if err != nil || len(result.items) != 1 || result.items[0].MinPrice != "4.00" {
		t.Fatalf("new snapshot after deletion was missed: %+v err=%v", result, err)
	}
}

func TestCatalogMemoryConcurrentExpiryLoadsChangedJSONOnce(t *testing.T) {
	now := time.Now().UTC()
	store := &catalogReadStore{cache: catalogFixture(t, now, now, "2.00")}
	service := NewCatalogService(store, nil)
	if _, err := service.getMemorySnapshot(); err != nil {
		t.Fatal(err)
	}
	store.cache = catalogFixture(t, now, now.Add(time.Minute), "3.00")
	expireCatalogMemory(service)
	start := make(chan struct{})
	var group sync.WaitGroup
	for range 20 {
		group.Go(func() {
			<-start
			snapshot, err := service.getMemorySnapshot()
			if err != nil || snapshot.items[0].MinPrice != "3.00" {
				t.Errorf("concurrent read did not see new prices: %+v err=%v", snapshot, err)
			}
		})
	}
	close(start)
	group.Wait()
	if store.fullReads != 2 || store.metadataReads != 1 {
		t.Fatalf("concurrent expiry duplicated JSON loads: full=%d metadata=%d", store.fullReads, store.metadataReads)
	}
}

func TestCatalogMemoryAcceptsPostgresTimestampPrecision(t *testing.T) {
	now := time.Date(2026, time.January, 1, 0, 0, 0, 123456789, time.UTC)
	store := &catalogReadStore{cache: catalogFixture(t, now, now, "2.00"), microsecondTimes: true}
	service := NewCatalogService(store, nil)
	if _, err := service.getMemorySnapshot(); err != nil {
		t.Fatal(err)
	}
	expireCatalogMemory(service)
	if _, err := service.getMemorySnapshot(); err != nil || store.fullReads != 1 {
		t.Fatalf("PostgreSQL microsecond truncation triggered a full reload: reads=%d err=%v", store.fullReads, err)
	}
}
