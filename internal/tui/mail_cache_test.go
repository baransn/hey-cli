package tui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
	hey "github.com/basecamp/hey-sdk/go/pkg/hey"

	"github.com/basecamp/hey-cli/internal/mail"
	"github.com/basecamp/hey-cli/internal/messagecache"
)

func TestMailViewReusesAMessageCachedByTheSharedReader(t *testing.T) {
	var networkReads atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		networkReads.Add(1)
		http.Error(w, "the cached TUI read must not reach HEY", http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)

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

	// This is the same Reader seam the CLI's sdkThreadSource uses. The cache key has
	// no box, posting, or source component, so a later TUI read after the thread moved
	// from Imbox to Paper Trail reaches this entry.
	if _, outcome, err := reader.Message(t.Context(), 9, 11, func(context.Context) (*generated.Message, error) {
		return &generated.Message{Id: 11, Content: "<p>cached once</p>"}, nil
	}); err != nil || outcome != messagecache.OutcomeMiss {
		t.Fatalf("prime cache: outcome=%q err=%v", outcome, err)
	}

	client := hey.NewClient(&hey.Config{BaseURL: server.URL}, &hey.StaticTokenProvider{Token: "test-token"}, hey.WithMaxRetries(0))
	vc := newViewContext(context.Background(), client, client, newStyles(), reader, false)
	view := newMailView(vc)
	message, err := view.readMessage(t.Context(), 9, 11)
	if err != nil {
		t.Fatal(err)
	}
	if message.Content != "<p>cached once</p>" {
		t.Errorf("content = %q", message.Content)
	}
	if networkReads.Load() != 0 {
		t.Errorf("network reads = %d, want 0", networkReads.Load())
	}
	if cache.Metrics().Hits != 1 {
		t.Errorf("metrics = %+v", cache.Metrics())
	}
}

func TestCachedMessageStillPassesThroughBodySafety(t *testing.T) {
	cache, err := messagecache.New(messagecache.Options{
		Root:     filepath.Join(t.TempDir(), "messages-v1"),
		TTL:      30 * 24 * time.Hour,
		MaxBytes: 1 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	reader, err := cache.ForServer("https://app.hey.com")
	if err != nil {
		t.Fatal(err)
	}
	message, _, err := reader.Message(t.Context(), 9, 12, func(context.Context) (*generated.Message, error) {
		return &generated.Message{Id: 12, Content: "<p>&#27;[31mnot red</p>"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	entry := mail.NewEntry(generated.Entry{Id: 12}, *message)
	body := entry.Body.String()
	if strings.ContainsRune(body, '\x1b') {
		t.Fatalf("cached body bypassed terminal safety: %q", body)
	}
	if !strings.Contains(body, "not red") {
		t.Errorf("body = %q", body)
	}
}
