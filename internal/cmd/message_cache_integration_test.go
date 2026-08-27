package cmd

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/basecamp/hey-cli/internal/config"
	"github.com/basecamp/hey-cli/internal/messagecache"
)

func TestCLIThreadHydrationReusesCachedMessages(t *testing.T) {
	server, reads := threadEntriesServer(t,
		[][]int64{{12, 11}},
		map[int64]string{11: "<p>first</p>", 12: "<p>second</p>"},
	)
	withSDKPointedAt(t, server)

	cache, err := messagecache.New(messagecache.Options{
		Root:     filepath.Join(t.TempDir(), "messages-v1"),
		TTL:      30 * 24 * time.Hour,
		MaxBytes: 1 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	reader, err := cache.ForServer(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	previousCfg, previousCache, previousReader, previousPrefetch := cfg, messageCache, messageReader, messagePrefetch
	cfg = &config.Config{BaseURL: server.URL, AccountID: config.AllAccounts}
	messageCache, messageReader = cache, reader
	t.Cleanup(func() {
		cfg, messageCache, messageReader, messagePrefetch = previousCfg, previousCache, previousReader, previousPrefetch
	})

	for range 2 {
		thread, err := loadThread(t.Context(), 7, true)
		if err != nil {
			t.Fatal(err)
		}
		if len(thread.Entries) != 2 || thread.Entries[0].Message.Content != "<p>first</p>" {
			t.Fatalf("thread = %+v", thread)
		}
	}
	entryReads, messageReads := reads.counts()
	if entryReads != 2 || messageReads != 2 {
		t.Fatalf("entry pages=%d message reads=%d, want 2 and 2", entryReads, messageReads)
	}
	metrics := cache.Metrics()
	if metrics.Misses != 2 || metrics.Hits != 2 || metrics.Fetches != 2 {
		t.Errorf("metrics = %+v", metrics)
	}
}
