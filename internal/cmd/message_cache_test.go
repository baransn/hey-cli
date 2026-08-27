package cmd

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/basecamp/hey-sdk/go/pkg/generated"

	"github.com/basecamp/hey-cli/internal/config"
	"github.com/basecamp/hey-cli/internal/messagecache"
)

func cacheCheck(t *testing.T, checks []map[string]string) map[string]string {
	t.Helper()
	for _, check := range checks {
		if check["name"] == "Message Cache" {
			return check
		}
	}
	t.Fatalf("no Message Cache check in %v", checks)
	return nil
}

func TestConfigureMessageCachePrefetchPolicy(t *testing.T) {
	previousCfg := cfg
	previousCache, previousReader, previousPrefetch := messageCache, messageReader, messagePrefetch
	t.Cleanup(func() {
		cfg = previousCfg
		messageCache, messageReader, messagePrefetch = previousCache, previousReader, previousPrefetch
	})
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	cfg = config.Defaults()
	if err := configureMessageCache(); err != nil {
		t.Fatal(err)
	}
	if messageReader == nil || !messagePrefetch {
		t.Fatalf("default policy: reader=%v prefetch=%v", messageReader != nil, messagePrefetch)
	}

	cfg.MessageCache.Prefetch = "off"
	if err := configureMessageCache(); err != nil {
		t.Fatal(err)
	}
	if messageReader == nil || messagePrefetch {
		t.Fatalf("off policy: reader=%v prefetch=%v", messageReader != nil, messagePrefetch)
	}

	cfg.MessageCache.MaxSize = "0"
	cfg.MessageCache.Prefetch = "visible"
	if err := configureMessageCache(); err != nil {
		t.Fatal(err)
	}
	if messageReader != nil || messagePrefetch {
		t.Fatalf("disabled cache: reader=%v prefetch=%v", messageReader != nil, messagePrefetch)
	}
}

func TestCacheStatusUsesDefaultsWithoutAuthentication(t *testing.T) {
	server := quietServer(t)
	home := t.TempDir()
	_, response, err := runAuthCommand(t, home, server.URL, "", true, "cache", "status")
	if err != nil {
		t.Fatal(err)
	}
	data, ok := response.Data.(map[string]any)
	if !ok {
		t.Fatalf("data = %T", response.Data)
	}
	if data["enabled"] != true || data["ttl"] != "30d" || data["max_size"] != "256MiB" || data["prefetch"] != "visible" || data["entries"] != float64(0) {
		t.Errorf("status = %#v", data)
	}
	if got := data["path"].(string); got != filepath.Join(home, "hey-cli", messageCacheDirectory) {
		t.Errorf("path = %q", got)
	}
}

func TestConfigSetControlsAndDisablesMessageCache(t *testing.T) {
	server := quietServer(t)
	home := t.TempDir()
	for _, setting := range [][]string{
		{"message_cache.ttl", "7d"},
		{"message_cache.max_size", "0"},
		{"message_cache.prefetch", "off"},
	} {
		if _, _, err := runAuthCommand(t, home, server.URL, "", true, "config", "set", setting[0], setting[1]); err != nil {
			t.Fatalf("set %s: %v", setting[0], err)
		}
	}
	_, response, err := runAuthCommand(t, home, server.URL, "", true, "cache", "status")
	if err != nil {
		t.Fatal(err)
	}
	data := response.Data.(map[string]any)
	if data["enabled"] != false || data["ttl"] != "7d" || data["max_size"] != "0" || data["prefetch"] != "off" {
		t.Errorf("status = %#v", data)
	}
	if _, err := os.Stat(filepath.Join(home, "hey-cli", messageCacheDirectory)); !os.IsNotExist(err) {
		t.Errorf("disabled status created cache storage: %v", err)
	}
}

func TestCacheClearDeletesAllAccountAndServerEntries(t *testing.T) {
	home := t.TempDir()
	server := quietServer(t)
	root := filepath.Join(home, "hey-cli", messageCacheDirectory)
	cache, err := messagecache.New(messagecache.Options{Root: root, TTL: 30 * 24 * time.Hour, MaxBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	for _, identity := range []struct {
		server  string
		account int64
		id      int64
	}{{server.URL, 1, 11}, {server.URL, 2, 12}, {"https://app.hey.com", 1, 13}} {
		reader, err := cache.ForServer(identity.server)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := reader.Message(t.Context(), identity.account, identity.id, func(context.Context) (*generated.Message, error) {
			return &generated.Message{Id: identity.id, Content: "private mail"}, nil
		}); err != nil {
			t.Fatal(err)
		}
	}

	_, response, err := runAuthCommand(t, home, server.URL, "", true, "cache", "clear")
	if err != nil {
		t.Fatal(err)
	}
	data := response.Data.(map[string]any)
	if data["entries_removed"] != float64(3) {
		t.Errorf("clear = %#v", data)
	}
	info, err := cache.Inspect()
	if err != nil {
		t.Fatal(err)
	}
	if info.Entries != 0 || info.SizeBytes != 0 {
		t.Errorf("after clear = %+v", info)
	}
}

func TestLogoutRetainsCacheUntilExplicitClear(t *testing.T) {
	home := t.TempDir()
	server := quietServer(t)
	if _, _, err := runAuthCommand(t, home, server.URL, "", true, "auth", "login", "--token", "stored-token"); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(home, "hey-cli", messageCacheDirectory)
	cache, err := messagecache.New(messagecache.Options{Root: root, TTL: time.Hour, MaxBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	reader, err := cache.ForServer(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := reader.Message(t.Context(), 1, 11, func(context.Context) (*generated.Message, error) {
		return &generated.Message{Id: 11, Content: "private mail"}, nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runAuthCommand(t, home, server.URL, "", true, "auth", "logout"); err != nil {
		t.Fatal(err)
	}
	info, err := cache.Inspect()
	if err != nil {
		t.Fatal(err)
	}
	if info.Entries != 1 {
		t.Fatalf("logout removed cached mail without saying so: %+v", info)
	}
	if _, _, err := runAuthCommand(t, home, server.URL, "", true, "cache", "clear"); err != nil {
		t.Fatal(err)
	}
	info, err = cache.Inspect()
	if err != nil || info.Entries != 0 {
		t.Fatalf("explicit clear: info=%+v err=%v", info, err)
	}
}

func TestMalformedCachePolicyOnlyStopsCacheAwareCommands(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "hey-cli")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"message_cache":{"ttl":30,"max_size":"huge"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	server := quietServer(t)

	if _, _, err := runAuthCommand(t, home, server.URL, "", true, "config", "show"); err != nil {
		t.Fatalf("unrelated config command: %v", err)
	}
	if _, _, err := runAuthCommand(t, home, server.URL, "", true, "cache", "status"); err == nil || !strings.Contains(err.Error(), "invalid message cache configuration") {
		t.Fatalf("cache status error = %v", err)
	}
	if _, _, err := runAuthCommand(t, home, server.URL, "test-token", true, "thread", "read", "7"); err == nil || !strings.Contains(err.Error(), "invalid message cache configuration") {
		t.Fatalf("thread read error = %v", err)
	}
}

func TestDoctorReportsCachePolicyAndUsage(t *testing.T) {
	previousCfg := cfg
	t.Cleanup(func() { cfg = previousCfg })
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	cfg = config.Defaults()

	check := cacheCheck(t, doctorChecks(t))
	if check["status"] != "ok" || !strings.Contains(check["message"], "TTL 30d") || !strings.Contains(check["message"], "0 entries") {
		t.Errorf("check = %v", check)
	}

	cfg.MessageCache = config.MessageCacheConfig{TTL: "never", MaxSize: "256MiB"}
	check = cacheCheck(t, doctorChecks(t))
	if check["status"] != "error" || !strings.Contains(check["message"], "invalid message cache ttl") {
		t.Errorf("invalid check = %v", check)
	}
}

func TestStatsExposeMessageCacheHits(t *testing.T) {
	server, reads := threadEntriesServer(t, [][]int64{{11}}, map[int64]string{11: "<p>cached</p>"})
	home := t.TempDir()
	for invocation := range 2 {
		_, response, err := runAuthCommand(t, home, server.URL, "test-token", true, "--stats", "thread", "read", "7")
		if err != nil {
			t.Fatal(err)
		}
		if invocation == 1 {
			stats := response.Meta["stats"].(map[string]any)
			cacheStats := stats["message_cache"].(map[string]any)
			if cacheStats["hits"] != float64(1) || cacheStats["fetches"] != float64(0) {
				t.Errorf("cache stats = %#v", cacheStats)
			}
		}
	}
	_, messageReads := reads.counts()
	if messageReads != 1 {
		t.Errorf("message reads = %d, want 1", messageReads)
	}
}

func TestCacheStatusJSONIsStable(t *testing.T) {
	// Keep the command's documented machine shape pinned independently from output.Response's
	// map conversion used by the integration tests above.
	status := messageCacheStatus{Enabled: true, TTL: "30d", MaxSize: "256MiB"}
	data, err := json.Marshal(status)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"enabled"`, `"path"`, `"ttl"`, `"max_size"`, `"prefetch"`, `"max_bytes"`, `"size_bytes"`, `"entries"`, `"metrics"`} {
		if !strings.Contains(string(data), field) {
			t.Errorf("status JSON %s lacks %s", data, field)
		}
	}
}
