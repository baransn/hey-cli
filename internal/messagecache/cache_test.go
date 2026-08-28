package messagecache

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(duration time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(duration)
	c.mu.Unlock()
}

func newTestCache(t *testing.T, clock *fakeClock, maxBytes int64) *Cache {
	t.Helper()
	cache, err := New(Options{
		Root:     filepath.Join(t.TempDir(), "messages-v1"),
		TTL:      30 * 24 * time.Hour,
		MaxBytes: maxBytes,
		Now:      clock.Now,
	})
	if err != nil {
		t.Fatal(err)
	}
	return cache
}

func namespace(t *testing.T, server string, accountID int64) Namespace {
	t.Helper()
	namespace, err := NewNamespace(server, accountID)
	if err != nil {
		t.Fatal(err)
	}
	return namespace
}

func fetchedMessage(id int64, content string) *generated.Message {
	return &generated.Message{Id: id, Subject: "Quarterly update", Content: content}
}

func TestMessageHitAvoidsASecondFetchAcrossSources(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	cache := newTestCache(t, clock, 1<<20)
	ns := namespace(t, "https://app.hey.com", 42)
	var fetches int
	fetch := func(context.Context) (*generated.Message, error) {
		fetches++
		return fetchedMessage(7, "Hello from Imbox"), nil
	}

	first, outcome, err := cache.Message(t.Context(), ns, 7, fetch)
	if err != nil {
		t.Fatal(err)
	}
	if outcome != OutcomeMiss || first.Content != "Hello from Imbox" {
		t.Fatalf("first read = %#v, %q", first, outcome)
	}

	// A source/box is deliberately absent from the key. Reading the same account and
	// message after a move to Paper Trail reaches this same namespace.
	second, outcome, err := cache.Message(t.Context(), ns, 7, fetch)
	if err != nil {
		t.Fatal(err)
	}
	if outcome != OutcomeHit || second.Content != first.Content {
		t.Fatalf("second read = %#v, %q", second, outcome)
	}
	if fetches != 1 {
		t.Fatalf("fetches = %d, want 1", fetches)
	}
	metrics := cache.Metrics()
	if metrics.Hits != 1 || metrics.Misses != 1 || metrics.Fetches != 1 {
		t.Errorf("metrics = %+v", metrics)
	}
}

func TestCachedInspectsAnEntryWithoutFetchingIt(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	cache := newTestCache(t, clock, 1<<20)
	ns := namespace(t, "https://app.hey.com", 42)

	if cached, err := cache.Cached(ns, 7); err != nil || cached {
		t.Fatalf("empty cache = cached:%v err:%v", cached, err)
	}
	if _, _, err := cache.Message(t.Context(), ns, 7, func(context.Context) (*generated.Message, error) {
		return fetchedMessage(7, "cached body"), nil
	}); err != nil {
		t.Fatal(err)
	}
	if cached, err := cache.Cached(ns, 7); err != nil || !cached {
		t.Fatalf("filled cache = cached:%v err:%v", cached, err)
	}

	clock.Advance(30*24*time.Hour + time.Nanosecond)
	if cached, err := cache.Cached(ns, 7); err != nil || cached {
		t.Fatalf("expired cache = cached:%v err:%v", cached, err)
	}
	if cache.Metrics().Fetches != 1 {
		t.Errorf("inspection fetched a message: metrics=%+v", cache.Metrics())
	}
}

func TestNamespaceIsolatesAccountsAndServers(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	cache := newTestCache(t, clock, 1<<20)
	namespaces := []Namespace{
		namespace(t, "https://app.hey.com", 1),
		namespace(t, "https://app.hey.com", 2),
		namespace(t, "http://app.hey.localhost:3003", 1),
	}
	var fetches int
	for index, ns := range namespaces {
		message, outcome, err := cache.Message(t.Context(), ns, 9, func(context.Context) (*generated.Message, error) {
			fetches++
			return fetchedMessage(9, string(rune('A'+index))), nil
		})
		if err != nil || outcome != OutcomeMiss || message.Content != string(rune('A'+index)) {
			t.Fatalf("namespace %d: message=%#v outcome=%q err=%v", index, message, outcome, err)
		}
	}
	if fetches != len(namespaces) {
		t.Fatalf("fetches = %d, want %d", fetches, len(namespaces))
	}
}

func TestExpiredEntryIsMissAndReplacement(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	root := filepath.Join(t.TempDir(), "messages-v1")
	cache, err := New(Options{Root: root, TTL: time.Hour, MaxBytes: 1 << 20, Now: clock.Now})
	if err != nil {
		t.Fatal(err)
	}
	ns := namespace(t, "https://app.hey.com", 42)
	fetches := 0
	fetch := func(context.Context) (*generated.Message, error) {
		fetches++
		return fetchedMessage(12, "version "+string(rune('0'+fetches))), nil
	}
	if _, _, err := cache.Message(t.Context(), ns, 12, fetch); err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Hour + time.Nanosecond)
	message, outcome, err := cache.Message(t.Context(), ns, 12, fetch)
	if err != nil {
		t.Fatal(err)
	}
	if outcome != OutcomeExpired || message.Content != "version 2" || fetches != 2 {
		t.Fatalf("message=%#v outcome=%q fetches=%d", message, outcome, fetches)
	}
	if cache.Metrics().Expired != 1 {
		t.Errorf("metrics = %+v", cache.Metrics())
	}
}

func TestEvictionUsesLeastTimeRemainingAndDeterministicNames(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	root := filepath.Join(t.TempDir(), "messages-v1")
	seed, err := New(Options{Root: root, TTL: 30 * 24 * time.Hour, MaxBytes: 1 << 20, Now: clock.Now})
	if err != nil {
		t.Fatal(err)
	}
	ns := namespace(t, "https://app.hey.com", 42)
	read := func(id int64) {
		t.Helper()
		if _, _, err := seed.Message(t.Context(), ns, id, func(context.Context) (*generated.Message, error) {
			return fetchedMessage(id, "same-sized-body"), nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	read(1)
	clock.Advance(time.Hour)
	read(2)

	entrySize := func(id int64) int64 {
		t.Helper()
		info, err := os.Stat(filepath.Join(root, seed.entryName(ns, id)))
		if err != nil {
			t.Fatal(err)
		}
		return info.Size()
	}
	maximum := entrySize(1) + entrySize(2)
	limited, err := New(Options{Root: root, TTL: 30 * 24 * time.Hour, MaxBytes: maximum, Now: clock.Now})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := limited.Message(t.Context(), ns, 3, func(context.Context) (*generated.Message, error) {
		return fetchedMessage(3, "same-sized-body"), nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, limited.entryName(ns, 1))); !os.IsNotExist(err) {
		t.Fatalf("oldest expiration was not evicted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, limited.entryName(ns, 2))); err != nil {
		t.Fatalf("newer entry was evicted: %v", err)
	}
	if limited.Metrics().Evictions != 1 {
		t.Errorf("metrics = %+v", limited.Metrics())
	}

	// Give entries 2 and 3 equal expirations, then force one more eviction. The
	// filename is the tie-breaker, so 2 leaves before 3 whichever was inserted first.
	if _, _, err := limited.Message(t.Context(), ns, 2, func(context.Context) (*generated.Message, error) {
		return fetchedMessage(2, "same-sized-body"), nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := limited.Message(t.Context(), ns, 4, func(context.Context) (*generated.Message, error) {
		return fetchedMessage(4, "same-sized-body"), nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, limited.entryName(ns, 2))); !os.IsNotExist(err) {
		t.Fatalf("deterministic tie did not evict entry 2: %v", err)
	}
}

func TestExpiredEntriesLeaveBeforeLiveEviction(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	root := filepath.Join(t.TempDir(), "messages-v1")
	seed, err := New(Options{Root: root, TTL: time.Hour, MaxBytes: 1 << 20, Now: clock.Now})
	if err != nil {
		t.Fatal(err)
	}
	ns := namespace(t, "https://app.hey.com", 42)
	for _, id := range []int64{1, 2} {
		if _, _, err := seed.Message(t.Context(), ns, id, func(context.Context) (*generated.Message, error) {
			return fetchedMessage(id, "same-sized-body"), nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	info, err := seed.Inspect()
	if err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Hour + time.Nanosecond)
	limited, err := New(Options{Root: root, TTL: time.Hour, MaxBytes: info.SizeBytes, Now: clock.Now})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := limited.Message(t.Context(), ns, 3, func(context.Context) (*generated.Message, error) {
		return fetchedMessage(3, "same-sized-body"), nil
	}); err != nil {
		t.Fatal(err)
	}
	metrics := limited.Metrics()
	if metrics.Expired != 2 || metrics.Evictions != 0 {
		t.Fatalf("expired entries were treated as live evictions: %+v", metrics)
	}
}

func TestOversizedEntryIsReturnedButNotCached(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	cache := newTestCache(t, clock, 256)
	ns := namespace(t, "https://app.hey.com", 42)
	fetches := 0
	fetch := func(context.Context) (*generated.Message, error) {
		fetches++
		return fetchedMessage(1, string(make([]byte, 1024))), nil
	}
	for range 2 {
		message, outcome, err := cache.Message(t.Context(), ns, 1, fetch)
		if err != nil || outcome != OutcomeOversized || len(message.Content) != 1024 {
			t.Fatalf("message=%#v outcome=%q err=%v", message, outcome, err)
		}
	}
	if fetches != 2 || cache.Metrics().Oversized != 2 {
		t.Fatalf("fetches=%d metrics=%+v", fetches, cache.Metrics())
	}
}

func TestCorruptionIsRemovedAndBecomesAMiss(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	cache := newTestCache(t, clock, 1<<20)
	ns := namespace(t, "https://app.hey.com", 42)
	fetches := 0
	fetch := func(context.Context) (*generated.Message, error) {
		fetches++
		return fetchedMessage(5, "safe body"), nil
	}
	if _, _, err := cache.Message(t.Context(), ns, 5, fetch); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(cache.root, cache.entryName(ns, 5))
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	message, outcome, err := cache.Message(t.Context(), ns, 5, fetch)
	if err != nil || outcome != OutcomeCorrupt || message.Content != "safe body" {
		t.Fatalf("message=%#v outcome=%q err=%v", message, outcome, err)
	}
	if fetches != 2 || cache.Metrics().Corrupt != 1 {
		t.Fatalf("fetches=%d metrics=%+v", fetches, cache.Metrics())
	}
}

func TestCacheWriteFailureDoesNotLoseFetchedMail(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	parent := t.TempDir()
	root := filepath.Join(parent, "not-a-directory")
	if err := os.WriteFile(root, []byte("occupied"), 0o600); err != nil {
		t.Fatal(err)
	}
	cache, err := New(Options{Root: root, TTL: time.Hour, MaxBytes: 1 << 20, Now: clock.Now})
	if err != nil {
		t.Fatal(err)
	}
	ns := namespace(t, "https://app.hey.com", 42)
	message, outcome, err := cache.Message(t.Context(), ns, 8, func(context.Context) (*generated.Message, error) {
		return fetchedMessage(8, "network still wins"), nil
	})
	if err != nil || outcome != OutcomeMiss || message.Content != "network still wins" {
		t.Fatalf("message=%#v outcome=%q err=%v", message, outcome, err)
	}
	if cache.Metrics().WriteErrors != 1 {
		t.Errorf("metrics = %+v", cache.Metrics())
	}
}

func TestDisabledCacheAlwaysFetchesAndCreatesNothing(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	cache := newTestCache(t, clock, 0)
	ns := namespace(t, "https://app.hey.com", 42)
	fetches := 0
	for range 2 {
		_, outcome, err := cache.Message(t.Context(), ns, 1, func(context.Context) (*generated.Message, error) {
			fetches++
			return fetchedMessage(1, "body"), nil
		})
		if err != nil || outcome != OutcomeDisabled {
			t.Fatalf("outcome=%q err=%v", outcome, err)
		}
	}
	if fetches != 2 || cache.Metrics().Disabled != 2 {
		t.Fatalf("fetches=%d metrics=%+v", fetches, cache.Metrics())
	}
	if _, err := os.Stat(cache.Path()); !os.IsNotExist(err) {
		t.Fatalf("disabled cache created its directory: %v", err)
	}
}

func TestConcurrentMissesShareOneFetch(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	cache := newTestCache(t, clock, 1<<20)
	ns := namespace(t, "https://app.hey.com", 42)
	const readers = 20
	start := make(chan struct{})
	releaseFetch := make(chan struct{})
	var fetches atomic.Int64
	var wg sync.WaitGroup
	wg.Add(readers)
	for range readers {
		go func() {
			defer wg.Done()
			<-start
			message, _, err := cache.Message(t.Context(), ns, 77, func(context.Context) (*generated.Message, error) {
				fetches.Add(1)
				<-releaseFetch
				return fetchedMessage(77, "shared"), nil
			})
			if err != nil || message.Content != "shared" {
				t.Errorf("message=%#v err=%v", message, err)
			}
		}()
	}
	close(start)
	for attempts := 0; attempts < 10_000 && cache.Metrics().Misses < readers; attempts++ {
		runtime.Gosched()
	}
	close(releaseFetch)
	wg.Wait()
	if fetches.Load() != 1 {
		t.Fatalf("fetches = %d, want 1", fetches.Load())
	}
}

func TestLiveWaiterRetriesASharedFetchCanceledByAnotherCaller(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	cache := newTestCache(t, clock, 1<<20)
	ns := namespace(t, "https://app.hey.com", 42)
	ownerCtx, cancelOwner := context.WithCancel(t.Context())
	ownerStarted := make(chan struct{})
	ownerDone := make(chan error, 1)
	go func() {
		_, _, err := cache.Message(ownerCtx, ns, 7, func(ctx context.Context) (*generated.Message, error) {
			close(ownerStarted)
			<-ctx.Done()
			return nil, ctx.Err()
		})
		ownerDone <- err
	}()
	<-ownerStarted

	waiterDone := make(chan struct {
		message *generated.Message
		err     error
	}, 1)
	go func() {
		message, _, err := cache.Message(t.Context(), ns, 7, func(context.Context) (*generated.Message, error) {
			return fetchedMessage(7, "foreground"), nil
		})
		waiterDone <- struct {
			message *generated.Message
			err     error
		}{message: message, err: err}
	}()
	for attempts := 0; attempts < 10_000 && cache.Metrics().Misses < 2; attempts++ {
		runtime.Gosched()
	}
	if cache.Metrics().Misses < 2 {
		t.Fatal("foreground waiter did not join the shared miss")
	}
	cancelOwner()
	if err := <-ownerDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("owner error = %v", err)
	}
	waiter := <-waiterDone
	if waiter.err != nil || waiter.message == nil || waiter.message.Content != "foreground" {
		t.Fatalf("waiter = %#v, %v", waiter.message, waiter.err)
	}
	if cache.Metrics().Fetches != 2 {
		t.Errorf("metrics = %+v", cache.Metrics())
	}
}

func TestInspectUsesActualBytesAndClearRemovesEntries(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	cache := newTestCache(t, clock, 1<<20)
	ns := namespace(t, "https://app.hey.com", 42)
	for _, id := range []int64{1, 2} {
		if _, _, err := cache.Message(t.Context(), ns, id, func(context.Context) (*generated.Message, error) {
			return fetchedMessage(id, "body"), nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	info, err := cache.Inspect()
	if err != nil {
		t.Fatal(err)
	}
	var actual int64
	for _, id := range []int64{1, 2} {
		stat, err := os.Stat(filepath.Join(cache.root, cache.entryName(ns, id)))
		if err != nil {
			t.Fatal(err)
		}
		actual += stat.Size()
	}
	if info.Entries != 2 || info.SizeBytes != actual || info.SizeBytes > info.MaxBytes {
		t.Fatalf("info = %+v, actual=%d", info, actual)
	}
	if err := cache.Clear(); err != nil {
		t.Fatal(err)
	}
	info, err = cache.Inspect()
	if err != nil {
		t.Fatal(err)
	}
	if info.Entries != 0 || info.SizeBytes != 0 {
		t.Fatalf("after clear: %+v", info)
	}
}

func TestInspectEnforcesALoweredMaximum(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	root := filepath.Join(t.TempDir(), "messages-v1")
	seed, err := New(Options{Root: root, TTL: time.Hour, MaxBytes: 1 << 20, Now: clock.Now})
	if err != nil {
		t.Fatal(err)
	}
	ns := namespace(t, "https://app.hey.com", 42)
	for _, id := range []int64{1, 2} {
		if _, _, err := seed.Message(t.Context(), ns, id, func(context.Context) (*generated.Message, error) {
			return fetchedMessage(id, "same-sized-body"), nil
		}); err != nil {
			t.Fatal(err)
		}
		clock.Advance(time.Minute)
	}
	first, err := os.Stat(filepath.Join(root, seed.entryName(ns, 1)))
	if err != nil {
		t.Fatal(err)
	}
	limited, err := New(Options{Root: root, TTL: time.Hour, MaxBytes: first.Size(), Now: clock.Now})
	if err != nil {
		t.Fatal(err)
	}
	info, err := limited.Inspect()
	if err != nil {
		t.Fatal(err)
	}
	if info.Entries != 1 || info.SizeBytes > info.MaxBytes || limited.Metrics().Evictions != 1 {
		t.Fatalf("info=%+v metrics=%+v", info, limited.Metrics())
	}
	if _, err := os.Stat(filepath.Join(root, limited.entryName(ns, 1))); !os.IsNotExist(err) {
		t.Errorf("least-lived entry survived lowered maximum: %v", err)
	}
}

func TestConcurrentCacheInstancesNeverExposePartialFiles(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	root := filepath.Join(t.TempDir(), "messages-v1")
	first, err := New(Options{Root: root, TTL: time.Hour, MaxBytes: 1 << 20, Now: clock.Now})
	if err != nil {
		t.Fatal(err)
	}
	second, err := New(Options{Root: root, TTL: time.Hour, MaxBytes: 1 << 20, Now: clock.Now})
	if err != nil {
		t.Fatal(err)
	}
	ns := namespace(t, "https://app.hey.com", 42)
	var wg sync.WaitGroup
	for index, cache := range []*Cache{first, second} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id := int64(index + 1)
			if _, _, err := cache.Message(t.Context(), ns, id, func(context.Context) (*generated.Message, error) {
				return fetchedMessage(id, strings.Repeat("body", 1_000)), nil
			}); err != nil {
				t.Errorf("cache %d: %v", index, err)
			}
		}()
	}
	wg.Wait()
	info, err := first.Inspect()
	if err != nil {
		t.Fatal(err)
	}
	if info.Entries != 2 {
		t.Fatalf("info = %+v", info)
	}
	for _, id := range []int64{1, 2} {
		if _, outcome, err := first.Message(t.Context(), ns, id, func(context.Context) (*generated.Message, error) {
			t.Fatalf("entry %d was not atomically readable", id)
			return nil, nil
		}); err != nil || outcome != OutcomeHit {
			t.Errorf("entry %d: outcome=%q err=%v", id, outcome, err)
		}
	}
}

func TestDirectoryScanIsBounded(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	cache := newTestCache(t, clock, 1<<20)
	cache.scanLimit = 2
	if err := secureDirectory(cache.root); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one.json", "two.json", "three.json"} {
		if err := os.WriteFile(filepath.Join(cache.root, name), []byte("bad"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := cache.Inspect(); err == nil || !strings.Contains(err.Error(), "more than 2 entries") {
		t.Fatalf("scan error = %v", err)
	}
}

func TestCacheFilesArePrivateAndWritesAreAtomic(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not expose Unix permission bits")
	}
	clock := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	cache := newTestCache(t, clock, 1<<20)
	ns := namespace(t, "https://app.hey.com", 42)
	if _, _, err := cache.Message(t.Context(), ns, 1, func(context.Context) (*generated.Message, error) {
		return fetchedMessage(1, "body"), nil
	}); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Stat(cache.root)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := os.Stat(filepath.Join(cache.root, cache.entryName(ns, 1)))
	if err != nil {
		t.Fatal(err)
	}
	if got := directory.Mode().Perm(); got != 0o700 {
		t.Errorf("directory mode = %o, want 700", got)
	}
	if got := entry.Mode().Perm(); got != 0o600 {
		t.Errorf("entry mode = %o, want 600", got)
	}
	if err := os.Chmod(cache.root, 0o755); err != nil {
		t.Fatal(err)
	}
	entryPath := filepath.Join(cache.root, cache.entryName(ns, 1))
	if err := os.Chmod(entryPath, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Inspect(); err != nil {
		t.Fatal(err)
	}
	directory, err = os.Stat(cache.root)
	if err != nil {
		t.Fatal(err)
	}
	entry, err = os.Stat(entryPath)
	if err != nil {
		t.Fatal(err)
	}
	if directory.Mode().Perm() != 0o700 || entry.Mode().Perm() != 0o600 {
		t.Errorf("inspection did not restore private modes: directory=%o entry=%o", directory.Mode().Perm(), entry.Mode().Perm())
	}
	matches, err := filepath.Glob(filepath.Join(cache.root, ".entry-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Errorf("temporary entries remain: %v", matches)
	}
}
