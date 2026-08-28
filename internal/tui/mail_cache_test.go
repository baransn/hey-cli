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

	"github.com/basecamp/hey-cli/internal/htmlutil"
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

func TestMailReaderInfoShowsTheCurrentMessageThreadIDAndCacheState(t *testing.T) {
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
	if _, _, err := reader.Message(t.Context(), 9, 6, func(context.Context) (*generated.Message, error) {
		return &generated.Message{Id: 6, Content: "<p>cached first message</p>"}, nil
	}); err != nil {
		t.Fatal(err)
	}

	vc := testVC()
	vc.messageReader = reader
	view := newMailView(vc)
	view.Resize(80, 4)
	view.openLoadedTopic(topicLoadedMsg{
		topicID: 12345, accountID: 9, complete: true,
		entries: []mail.Entry{
			{ID: 6, Creator: mail.Contact{Name: "Maria Gonzalez"}, Body: htmlutil.ToMarkdown(strings.Repeat("<p>First message body.</p>", 20))},
			{ID: 7, Creator: mail.Contact{Name: "Sam Rivera"}, Body: htmlutil.ToMarkdown("<p>Second message body.</p>")},
		},
	})

	cmd := view.HandleContentKey(keyPress("I"))
	if cmd == nil || view.Status() != "Thread ID: 12345-6 · Cached: checking…" {
		t.Fatalf("initial info = cmd:%v status:%q", cmd != nil, view.Status())
	}
	view.Update(runCmd(cmd))
	if got := view.Status(); got != "Thread ID: 12345-6 · Cached: yes" {
		t.Errorf("cached message info = %q", got)
	}

	view.topicViewport.SetYOffset(view.entryOffsets[1])
	cmd = view.HandleContentKey(keyPress("I"))
	view.Update(runCmd(cmd))
	if got := view.Status(); got != "Thread ID: 12345-7 · Cached: no" {
		t.Errorf("uncached message info = %q", got)
	}
	view.HandleContentKey(keyPress("k"))
	if strings.Contains(view.Status(), "Thread ID:") {
		t.Errorf("another reader command did not restore position status: %q", view.Status())
	}
}

func TestMailListInfoWorksAcrossMessageBoxes(t *testing.T) {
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
	if _, _, err := reader.Message(t.Context(), 9, 501, func(context.Context) (*generated.Message, error) {
		return &generated.Message{Id: 501, Content: "<p>cached latest message</p>"}, nil
	}); err != nil {
		t.Fatal(err)
	}

	boxes := []mail.Source{
		{ID: 1, Kind: mail.KindBox, BoxKind: hey.BoxKindImbox, Name: "Imbox"},
		{ID: 2, Kind: mail.KindBox, BoxKind: hey.BoxKindSetAside, Name: "Set Aside"},
		{ID: 3, Kind: mail.KindBox, BoxKind: hey.BoxKindLater, Name: "Reply Later"},
	}
	for _, box := range boxes {
		t.Run(box.Name, func(t *testing.T) {
			vc := testVC()
			vc.messageReader = reader
			view := newMailView(vc)
			view.boxes = []mail.Source{box}
			posting := mail.Posting{ID: 10, TopicID: 100, AccountID: 9, VisibleEntryCount: 1}
			view.postingList.setPostings([]mail.Posting{posting})
			view.storeWarmPrefetchedTopic(prefetchFingerprintFor(posting), generated.Topic{
				Id: 100, AccountId: 9, LatestEntry: generated.Entry{Id: 501},
			}, true)

			cmd := view.HandleContentKey(keyPress("I"))
			if cmd == nil || view.Status() != "Thread ID: 100-501 · Cached: checking…" {
				t.Fatalf("initial list info = cmd:%v status:%q", cmd != nil, view.Status())
			}
			view.Update(runCmd(cmd))
			if got := view.Status(); got != "Thread ID: 100-501 · Cached: yes" {
				t.Errorf("list info = %q", got)
			}
			if !hasHelpBinding(view.HelpBindings(), "I") {
				t.Errorf("list help omitted I: %v", view.HelpBindings())
			}
		})
	}
}

func TestColdMailListInfoReadsOnlyTheTopicSummary(t *testing.T) {
	var topicReads atomic.Int64
	var messageReads atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/topics/100.json":
			topicReads.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":100,"account_id":9,"latest_entry":{"id":501}}`))
		default:
			messageReads.Add(1)
			http.Error(w, "message bodies must not be fetched for info", http.StatusInternalServerError)
		}
	}))
	t.Cleanup(server.Close)

	cache, err := messagecache.New(messagecache.Options{
		Root: filepath.Join(t.TempDir(), "messages-v1"), TTL: 30 * 24 * time.Hour, MaxBytes: 1 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	reader, err := cache.ForServer(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := hey.NewClient(&hey.Config{BaseURL: server.URL}, &hey.StaticTokenProvider{Token: "test-token"}, hey.WithMaxRetries(0))
	vc := testVC()
	vc.sdk = client
	vc.messageReader = reader
	view := newMailView(vc)
	view.boxes = []mail.Source{{ID: 1, Kind: mail.KindBox, BoxKind: hey.BoxKindImbox, Name: "Imbox"}}
	view.postingList.setPostings([]mail.Posting{{ID: 10, TopicID: 100, AccountID: 9}})

	cmd := view.HandleContentKey(keyPress("I"))
	if cmd == nil || view.Status() != "Thread ID: 100-… · Cached: checking…" {
		t.Fatalf("cold list info = cmd:%v status:%q", cmd != nil, view.Status())
	}
	view.Update(runCmd(cmd))
	if got := view.Status(); got != "Thread ID: 100-501 · Cached: no" {
		t.Errorf("cold list info = %q", got)
	}
	if topicReads.Load() != 1 || messageReads.Load() != 0 {
		t.Errorf("reads = topics:%d messages:%d", topicReads.Load(), messageReads.Load())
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
