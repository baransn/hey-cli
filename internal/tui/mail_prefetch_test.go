package tui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
	hey "github.com/basecamp/hey-sdk/go/pkg/hey"

	"github.com/basecamp/hey-cli/internal/mail"
	"github.com/basecamp/hey-cli/internal/messagecache"
)

type fakeMessagePrefetchSource struct {
	mu sync.Mutex

	topics       map[int64]generated.Topic
	topicErrors  map[int64]error
	messages     map[int64]generated.Message
	messageErrs  map[int64]error
	cached       map[int64]bool
	topicCalls   []int64
	messageCalls []int64

	topicStarted       chan struct{}
	topicGate          <-chan struct{}
	topicConcurrent    atomic.Int64
	topicMaxConcurrent atomic.Int64
	messageStarted     chan struct{}
	messageGate        <-chan struct{}
	concurrent         atomic.Int64
	maxConcurrent      atomic.Int64
}

func (f *fakeMessagePrefetchSource) Topic(ctx context.Context, topicID int64) (*generated.Topic, error) {
	current := f.topicConcurrent.Add(1)
	for {
		maximum := f.topicMaxConcurrent.Load()
		if current <= maximum || f.topicMaxConcurrent.CompareAndSwap(maximum, current) {
			break
		}
	}
	defer f.topicConcurrent.Add(-1)
	if f.topicStarted != nil {
		f.topicStarted <- struct{}{}
	}
	if f.topicGate != nil {
		select {
		case <-f.topicGate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.topicCalls = append(f.topicCalls, topicID)
	if err := f.topicErrors[topicID]; err != nil {
		return nil, err
	}
	topic, ok := f.topics[topicID]
	if !ok {
		return nil, fmt.Errorf("no topic %d", topicID)
	}
	result := topic
	return &result, nil
}

func (f *fakeMessagePrefetchSource) Message(ctx context.Context, _ int64, messageID int64, beforeFetch func() error, afterFetch func(*generated.Message) error) (*generated.Message, messagecache.Outcome, error) {
	f.mu.Lock()
	if f.cached[messageID] {
		message := f.messages[messageID]
		f.mu.Unlock()
		return &message, messagecache.OutcomeHit, nil
	}
	f.mu.Unlock()
	if err := beforeFetch(); err != nil {
		return nil, messagecache.OutcomeMiss, err
	}

	current := f.concurrent.Add(1)
	for {
		maximum := f.maxConcurrent.Load()
		if current <= maximum || f.maxConcurrent.CompareAndSwap(maximum, current) {
			break
		}
	}
	defer f.concurrent.Add(-1)
	if f.messageStarted != nil {
		f.messageStarted <- struct{}{}
	}
	if f.messageGate != nil {
		select {
		case <-f.messageGate:
		case <-ctx.Done():
			return nil, messagecache.OutcomeMiss, ctx.Err()
		}
	}

	f.mu.Lock()
	f.messageCalls = append(f.messageCalls, messageID)
	err := f.messageErrs[messageID]
	message, ok := f.messages[messageID]
	f.mu.Unlock()
	if err != nil {
		return nil, messagecache.OutcomeMiss, err
	}
	if !ok {
		return nil, messagecache.OutcomeMiss, fmt.Errorf("no message %d", messageID)
	}
	if err := afterFetch(&message); err != nil {
		return nil, messagecache.OutcomeMiss, err
	}
	f.mu.Lock()
	if f.cached == nil {
		f.cached = make(map[int64]bool)
	}
	f.cached[messageID] = true
	f.mu.Unlock()
	return &message, messagecache.OutcomeMiss, nil
}

func newPrefetchTestView(t *testing.T, source messagePrefetchSource, postings []mail.Posting, height int) *mailView {
	t.Helper()
	vc := &viewContext{ctx: t.Context(), width: 80, height: height, styles: newStyles(), prefetchMessages: true}
	view := newMailView(vc)
	view.prefetch.enabled = true
	view.prefetch.visible = true
	view.prefetch.source = source
	view.prefetch.now = func() time.Time { return time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC) }
	view.postingList.hideSeenState = true
	view.postingList.setSize(80, height)
	view.postingList.setPostings(postings)
	return view
}

func posting(id int64, subject string) mail.Posting {
	return mail.Posting{
		ID: id, TopicID: 100 + id, AccountID: 9,
		Name: subject, UpdatedAt: time.Date(2026, 8, 1, 12, int(id), 0, 0, time.UTC),
		VisibleEntryCount: 1,
	}
}

func TestVisiblePrefetchTargetsRenderedProjectionCursorFirst(t *testing.T) {
	view := newPrefetchTestView(t, &fakeMessagePrefetchSource{}, []mail.Posting{
		posting(1, "Invoice one"),
		posting(2, "Invoice two"),
		posting(3, "Newsletter"),
	}, 4)
	view.postingList.moveDown()

	targets := view.visiblePrefetchTargets()
	if len(targets) != 2 || targets[0].postingID != 2 || targets[1].postingID != 1 {
		t.Fatalf("targets = %+v, want cursor 2 then rendered row 1", targets)
	}
	for _, target := range targets {
		if target.postingID == 3 {
			t.Fatal("loaded but offscreen row was prefetched")
		}
	}

	view.postingList.setLimit(listLimit{field: listLimitSubject, query: "newsletter"})
	targets = view.visiblePrefetchTargets()
	if len(targets) != 1 || targets[0].postingID != 3 {
		t.Fatalf("limited targets = %+v", targets)
	}

	view.searchActive = true
	view.searchList.setSize(80, 4)
	view.searchList.setPostings([]mail.Posting{posting(9, "Search result")})
	targets = view.visiblePrefetchTargets()
	if len(targets) != 1 || targets[0].postingID != 9 {
		t.Fatalf("search targets = %+v", targets)
	}
}

func TestVisiblePrefetchUsesResolvedBundleTopicAndSkipsTopiclessRows(t *testing.T) {
	bundle := posting(1, "Bundle")
	bundle.TopicID = 999
	topicless := posting(2, "Not mail")
	topicless.TopicID = 0
	view := newPrefetchTestView(t, &fakeMessagePrefetchSource{}, []mail.Posting{bundle, topicless}, 10)
	targets := view.visiblePrefetchTargets()
	if len(targets) != 1 || targets[0].fingerprint.topicID != 999 {
		t.Fatalf("targets = %+v", targets)
	}
}

func TestVisiblePrefetchExcludesCoveredPreviouslySeenUntilPeeked(t *testing.T) {
	unseen := posting(1, "New")
	seen := posting(2, "Seen")
	seen.Seen = true
	view := newPrefetchTestView(t, &fakeMessagePrefetchSource{}, []mail.Posting{unseen, seen}, 10)
	view.postingList.hideSeenState = false
	view.postingList.setCover(coverWaves)

	targets := view.visiblePrefetchTargets()
	if len(targets) != 1 || targets[0].postingID != 1 {
		t.Fatalf("covered targets = %+v", targets)
	}
	view.postingList.toggleCoverPeek()
	targets = view.visiblePrefetchTargets()
	if len(targets) != 2 {
		t.Fatalf("peeked targets = %+v", targets)
	}
}

func TestVisiblePrefetchWarmsSmallBatchesAndContinues(t *testing.T) {
	source := &fakeMessagePrefetchSource{
		topics:   make(map[int64]generated.Topic),
		messages: make(map[int64]generated.Message),
		cached:   map[int64]bool{1001: true},
	}
	var postings []mail.Posting
	for id := int64(1); id <= 4; id++ {
		postings = append(postings, posting(id, fmt.Sprintf("Thread %d", id)))
		messageID := 1000 + id
		source.topics[100+id] = generated.Topic{Id: 100 + id, AccountId: 9, Entries: []generated.Entry{{Id: messageID}}}
		source.messages[messageID] = generated.Message{Id: messageID, Content: "body"}
	}
	view := newPrefetchTestView(t, source, postings, 20)
	view.boxes = []mail.Source{{Kind: mail.KindBox, ID: 1, Name: "Imbox"}}

	if cmd := view.scheduleVisiblePrefetch(); cmd == nil || !view.prefetch.debouncing {
		t.Fatal("visible targets did not arm the debounce")
	}
	if status := view.Status(); strings.Contains(status, "prefetching") {
		t.Fatalf("debouncing without network activity status = %q", status)
	}
	generation := view.prefetch.generation
	batch, consumed := view.Update(visiblePrefetchDueMsg{generation: generation})
	if !consumed || batch == nil {
		t.Fatal("debounce did not start a batch")
	}
	if status := view.Status(); !strings.Contains(status, "prefetching…") {
		t.Fatalf("active status = %q", status)
	}
	if got := len(view.prefetch.targets); got != 4 {
		t.Fatalf("targets = %d, want 4", got)
	}
	first := batch().(visiblePrefetchBatchMsg)
	if len(first.results) != visiblePrefetchBatchTopics {
		t.Fatalf("first batch = %d topics", len(first.results))
	}
	next, _ := view.Update(first)
	if next == nil {
		t.Fatal("first batch did not continue to the remaining visible topic")
	}
	second := next().(visiblePrefetchBatchMsg)
	if len(second.results) != 1 {
		t.Fatalf("second batch = %d topics", len(second.results))
	}
	if final, _ := view.Update(second); final != nil {
		t.Fatal("fully warmed viewport scheduled another batch")
	}
	if status := view.Status(); strings.Contains(status, "prefetching") {
		t.Fatalf("finished status = %q", status)
	}
	if view.prefetch.metrics.topicsWarmed != 4 || view.prefetch.metrics.messageHits != 1 || view.prefetch.metrics.messageMisses != 3 {
		t.Errorf("metrics = %+v", view.prefetch.metrics)
	}

	view.postingList.moveDown()
	if cmd := view.scheduleVisiblePrefetch(); cmd == nil {
		t.Fatal("cursor-first ordering change did not debounce")
	}
	if status := view.Status(); strings.Contains(status, "prefetching") {
		t.Fatalf("already warm debounce status = %q", status)
	}
	cmd, _ := view.Update(visiblePrefetchDueMsg{generation: view.prefetch.generation})
	if cmd != nil || view.prefetch.active {
		t.Fatal("already warm viewport started another batch")
	}
}

func TestVisiblePrefetchStopsAfterSessionTopicBudget(t *testing.T) {
	view := newPrefetchTestView(t, &fakeMessagePrefetchSource{}, []mail.Posting{posting(1, "One")}, 10)
	view.prefetch.targets = view.visiblePrefetchTargets()
	view.prefetch.topicAttempts = visiblePrefetchSessionTopics
	if cmd := view.startNextVisiblePrefetchBatch(); cmd != nil {
		t.Fatal("topic budget allowed another batch")
	}
	if !view.prefetch.budgetStopped || view.prefetch.metrics.budgetExhausted != 1 {
		t.Errorf("prefetch = %+v", view.prefetch)
	}
	if cmd := view.startNextVisiblePrefetchBatch(); cmd != nil || view.prefetch.metrics.budgetExhausted != 1 {
		t.Error("exhausted budget was repeatedly reported")
	}
}

func TestVisiblePrefetchHonorsEntryAndRequestBudgets(t *testing.T) {
	entries := make([]generated.Entry, 12)
	source := &fakeMessagePrefetchSource{
		topics:   map[int64]generated.Topic{101: {Id: 101, AccountId: 9, Entries: entries}},
		messages: make(map[int64]generated.Message),
	}
	for index := range entries {
		id := int64(index + 1)
		entries[index].Id = id
		source.messages[id] = generated.Message{Id: id, Content: "body"}
	}
	topic := source.topics[101]
	topic.Entries = entries
	source.topics[101] = topic

	result := fetchVisiblePrefetchTopic(t.Context(), source,
		prefetchTarget{fingerprint: prefetchFingerprint{topicID: 101, accountID: 9}},
		make(chan struct{}, visiblePrefetchMessageConcurrency), &atomic.Int64{}, 2, &atomic.Int64{}, 1<<20)
	if result.complete || !result.budgetHit || result.misses != 2 {
		t.Fatalf("result = %+v", result)
	}
	source.mu.Lock()
	calls := len(source.messageCalls)
	source.mu.Unlock()
	if calls != 2 {
		t.Fatalf("network message calls = %d, want 2", calls)
	}
}

func TestVisiblePrefetchHitsDoNotSpendMissOrByteBudget(t *testing.T) {
	entries := []generated.Entry{{Id: 1}, {Id: 2}}
	source := &fakeMessagePrefetchSource{
		topics:   map[int64]generated.Topic{101: {Id: 101, AccountId: 9, Entries: entries}},
		messages: map[int64]generated.Message{1: {Id: 1, Content: "cached"}, 2: {Id: 2, Content: "network"}},
		cached:   map[int64]bool{1: true},
	}
	result := fetchVisiblePrefetchTopic(t.Context(), source,
		prefetchTarget{fingerprint: prefetchFingerprint{topicID: 101, accountID: 9}},
		make(chan struct{}, visiblePrefetchMessageConcurrency), &atomic.Int64{}, 0, &atomic.Int64{}, 0)
	if result.complete || result.hits != 1 || result.misses != 0 || !result.budgetHit {
		t.Fatalf("result = %+v", result)
	}
	source.mu.Lock()
	calls := len(source.messageCalls)
	source.mu.Unlock()
	if calls != 0 {
		t.Errorf("network calls = %d, want 0", calls)
	}
}

func TestVisiblePrefetchRetainedBytesDoNotExceedBudget(t *testing.T) {
	entries := []generated.Entry{{Id: 1}, {Id: 2}, {Id: 3}}
	source := &fakeMessagePrefetchSource{
		topics: map[int64]generated.Topic{101: {Id: 101, AccountId: 9, Entries: entries}},
		messages: map[int64]generated.Message{
			1: {Id: 1, Content: "four"}, 2: {Id: 2, Content: "four"}, 3: {Id: 3, Content: "four"},
		},
	}
	result := fetchVisiblePrefetchTopic(t.Context(), source,
		prefetchTarget{fingerprint: prefetchFingerprint{topicID: 101, accountID: 9}},
		make(chan struct{}, visiblePrefetchMessageConcurrency), &atomic.Int64{}, 3, &atomic.Int64{}, 5)
	if result.complete || !result.budgetHit || result.retained > 5 || result.misses != 3 {
		t.Fatalf("result = %+v", result)
	}
}

func TestVisiblePrefetchTopicConcurrencyIsBounded(t *testing.T) {
	gate := make(chan struct{})
	source := &fakeMessagePrefetchSource{
		topics: map[int64]generated.Topic{
			101: {Id: 101, AccountId: 9},
			102: {Id: 102, AccountId: 9},
			103: {Id: 103, AccountId: 9},
		},
		topicStarted: make(chan struct{}, 3),
		topicGate:    gate,
	}
	targets := []prefetchTarget{
		{fingerprint: prefetchFingerprint{topicID: 101, accountID: 9}},
		{fingerprint: prefetchFingerprint{topicID: 102, accountID: 9}},
		{fingerprint: prefetchFingerprint{topicID: 103, accountID: 9}},
	}
	done := make(chan tea.Msg, 1)
	go func() {
		done <- fetchVisiblePrefetchBatch(t.Context(), 1, source, targets, 20, 1<<20)()
	}()
	for range visiblePrefetchTopicConcurrency {
		<-source.topicStarted
	}
	if got := source.topicMaxConcurrent.Load(); got != visiblePrefetchTopicConcurrency {
		t.Fatalf("topic concurrency = %d, want %d", got, visiblePrefetchTopicConcurrency)
	}
	close(gate)
	<-done
}

func TestVisiblePrefetchMessageConcurrencyIsBounded(t *testing.T) {
	entries := make([]generated.Entry, visiblePrefetchEntriesPerTopic)
	gate := make(chan struct{})
	source := &fakeMessagePrefetchSource{
		topics:         make(map[int64]generated.Topic),
		messages:       make(map[int64]generated.Message),
		messageStarted: make(chan struct{}, len(entries)),
		messageGate:    gate,
	}
	for index := range entries {
		id := int64(index + 1)
		entries[index].Id = id
		source.messages[id] = generated.Message{Id: id, Content: "body"}
	}
	source.topics[101] = generated.Topic{Id: 101, AccountId: 9, Entries: entries}

	done := make(chan visiblePrefetchTopicResult, 1)
	go func() {
		done <- fetchVisiblePrefetchTopic(t.Context(), source,
			prefetchTarget{fingerprint: prefetchFingerprint{topicID: 101, accountID: 9, visibleCount: int32(len(entries))}},
			make(chan struct{}, visiblePrefetchMessageConcurrency), &atomic.Int64{}, 20, &atomic.Int64{}, 1<<20)
	}()
	for range visiblePrefetchMessageConcurrency {
		<-source.messageStarted
	}
	if got := source.maxConcurrent.Load(); got != visiblePrefetchMessageConcurrency {
		t.Fatalf("concurrency = %d, want %d", got, visiblePrefetchMessageConcurrency)
	}
	close(gate)
	result := <-done
	if !result.complete {
		t.Fatalf("result = %+v", result)
	}
}

func TestVisiblePrefetchCancellationLeavesNoWarmStaleResult(t *testing.T) {
	gate := make(chan struct{})
	source := &fakeMessagePrefetchSource{
		topics: map[int64]generated.Topic{101: {
			Id: 101, AccountId: 9, Entries: []generated.Entry{{Id: 1}},
		}},
		messages:       map[int64]generated.Message{1: {Id: 1, Content: "body"}},
		messageStarted: make(chan struct{}, 1),
		messageGate:    gate,
	}
	view := newPrefetchTestView(t, source, []mail.Posting{posting(1, "One")}, 10)
	if view.scheduleVisiblePrefetch() == nil {
		t.Fatal("prefetch did not debounce")
	}
	generation := view.prefetch.generation
	batch, _ := view.Update(visiblePrefetchDueMsg{generation: generation})
	result := make(chan visiblePrefetchBatchMsg, 1)
	go func() { result <- batch().(visiblePrefetchBatchMsg) }()
	<-source.messageStarted
	view.stopVisiblePrefetch()
	msg := <-result
	if !msg.canceled {
		t.Fatal("canceled batch did not report cancellation")
	}
	if cmd := view.finishVisiblePrefetchBatch(msg); cmd != nil || len(view.prefetch.warm) != 0 {
		t.Fatal("canceled stale batch updated warm state")
	}
}

func TestVisiblePrefetchPopulatesTheSharedMessageCache(t *testing.T) {
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/topics/101.json":
			_, _ = fmt.Fprint(w, `{"id":101,"account_id":9,"entries":[{"id":11}]}`)
		case "/messages/11.json":
			_, _ = fmt.Fprint(w, `{"id":11,"content":"<p>prefetched</p>"}`)
		default:
			t.Errorf("unexpected speculative request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	cache, err := messagecache.New(messagecache.Options{
		Root: filepath.Join(t.TempDir(), "messages-v1"), TTL: time.Hour, MaxBytes: 1 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	reader, err := cache.ForServer(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := hey.NewClient(&hey.Config{BaseURL: server.URL}, &hey.StaticTokenProvider{Token: "token"}, hey.WithMaxRetries(0))
	vc := newViewContext(t.Context(), client, client, newStyles(), reader, true)
	view := newMailView(vc)
	view.prefetch.visible = true
	view.postingList.hideSeenState = true
	view.postingList.setSize(80, 10)
	view.postingList.setPostings([]mail.Posting{posting(1, "One")})
	if view.scheduleVisiblePrefetch() == nil {
		t.Fatal("prefetch did not debounce")
	}
	batch, _ := view.Update(visiblePrefetchDueMsg{generation: view.prefetch.generation})
	result := batch().(visiblePrefetchBatchMsg)
	if next, _ := view.Update(result); next != nil {
		t.Fatal("one visible topic scheduled an extra batch")
	}
	message, outcome, err := reader.Message(t.Context(), 9, 11, func(context.Context) (*generated.Message, error) {
		t.Fatal("shared reader missed the prefetched message")
		return nil, nil
	})
	if err != nil || outcome != messagecache.OutcomeHit || message.Content != "<p>prefetched</p>" {
		t.Fatalf("message=%#v outcome=%q err=%v", message, outcome, err)
	}

	requestsBefore := requests.Load()
	cmd := view.requestTopic(1, 101, 1, "One")
	if cmd == nil || !view.inThread || view.requests.loading {
		t.Fatalf("warm open: cmd=%v inThread=%v loading=%v", cmd != nil, view.inThread, view.requests.loading)
	}
	if len(view.entries) != 1 || view.entries[0].Body.String() != "prefetched" {
		t.Fatalf("warm entries = %+v", view.entries)
	}
	if requests.Load() != requestsBefore {
		t.Fatalf("warm open made %d synchronous requests", requests.Load()-requestsBefore)
	}
}

func TestWarmPrefetchedTopicMakesForegroundOpenNetworkFree(t *testing.T) {
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.Error(w, "warm open reached HEY", http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)
	cache, err := messagecache.New(messagecache.Options{
		Root: filepath.Join(t.TempDir(), "messages-v1"), TTL: time.Hour, MaxBytes: 1 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	reader, err := cache.ForServer(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := reader.Message(t.Context(), 9, 11, func(context.Context) (*generated.Message, error) {
		return &generated.Message{Id: 11, Content: "<p>warm</p>"}, nil
	}); err != nil {
		t.Fatal(err)
	}
	client := hey.NewClient(&hey.Config{BaseURL: server.URL}, &hey.StaticTokenProvider{Token: "token"}, hey.WithMaxRetries(0))
	vc := newViewContext(t.Context(), client, client, newStyles(), reader, true)
	view := newMailView(vc)
	p := posting(1, "Warm")
	view.postingList.setSize(80, 10)
	view.postingList.setPostings([]mail.Posting{p})
	topic := generated.Topic{Id: p.TopicID, AccountId: 9, Entries: []generated.Entry{{Id: 11}}}
	entry := mail.NewEntry(topic.Entries[0], generated.Message{Id: 11, Content: "<p>warm</p>"})
	view.storeHydratedPrefetchedTopic(prefetchFingerprintFor(p), topic, []mail.Entry{entry}, nil)

	cmd := view.requestTopic(1, p.TopicID, p.ID, p.Name)
	if cmd == nil || !view.inThread || len(view.entries) != 1 || view.entries[0].Body.String() != "warm" {
		t.Fatalf("warm open = cmd:%v thread:%v entries:%+v", cmd != nil, view.inThread, view.entries)
	}
	if requests.Load() != 0 {
		t.Fatalf("network requests = %d, want 0", requests.Load())
	}
}

func TestWarmPrefetchedTopicFingerprintInvalidatesOnChange(t *testing.T) {
	view := newPrefetchTestView(t, &fakeMessagePrefetchSource{}, nil, 10)
	original := posting(1, "Original")
	view.storeWarmPrefetchedTopic(prefetchFingerprintFor(original), generated.Topic{Id: original.TopicID}, true)
	if view.warmTopicFor(original) == nil {
		t.Fatal("matching warm topic was not found")
	}
	changed := original
	changed.UpdatedAt = changed.UpdatedAt.Add(time.Second)
	if view.warmTopicFor(changed) != nil {
		t.Error("updated posting reused stale warm topic")
	}
	changed = original
	changed.VisibleEntryCount++
	if view.warmTopicFor(changed) != nil {
		t.Error("new entry count reused stale warm topic")
	}
}

func TestWarmPrefetchedTopicsAreBoundedByLRU(t *testing.T) {
	view := newPrefetchTestView(t, &fakeMessagePrefetchSource{}, nil, 10)
	for id := int64(1); id <= visiblePrefetchWarmTopics+1; id++ {
		fingerprint := prefetchFingerprint{topicID: id}
		view.storeWarmPrefetchedTopic(fingerprint, generated.Topic{Id: id}, true)
	}
	if len(view.prefetch.warm) != visiblePrefetchWarmTopics {
		t.Fatalf("warm topics = %d", len(view.prefetch.warm))
	}
	if _, found := view.prefetch.warm[prefetchFingerprint{topicID: 1}]; found {
		t.Error("least recently used topic was not evicted")
	}
}

func TestLeavingMailOrOpeningScreenerPausesPrefetch(t *testing.T) {
	m := newModel()
	m.loading = false
	m.mailView.prefetch.enabled = true
	m.mailView.prefetch.source = &fakeMessagePrefetchSource{}
	m.mailView.prefetch.visible = true

	updated, _ := m.switchSection(sectionContacts)
	m = updated.(model)
	if m.mailView.prefetch.visible {
		t.Error("prefetch remained visible behind Contacts")
	}
	updated, _ = m.switchSection(sectionMail)
	m = updated.(model)
	if !m.mailView.prefetch.visible {
		t.Error("prefetch did not resume on return to Mail")
	}
	updated, _ = m.openScreener()
	m = updated.(model)
	if m.mailView.prefetch.visible {
		t.Error("prefetch remained visible behind The Screener")
	}
	updated, _ = m.closeScreener()
	m = updated.(model)
	if !m.mailView.prefetch.visible {
		t.Error("prefetch did not resume when The Screener closed")
	}
}

func TestVisiblePrefetchRejectsStaleResultsAndCoolsFailures(t *testing.T) {
	now := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	view := newPrefetchTestView(t, &fakeMessagePrefetchSource{}, []mail.Posting{posting(1, "One")}, 10)
	view.prefetch.now = func() time.Time { return now }
	view.prefetch.generation = 4
	target := prefetchTarget{fingerprint: prefetchFingerprintFor(posting(1, "One"))}
	stale := visiblePrefetchBatchMsg{generation: 3, results: []visiblePrefetchTopicResult{{target: target, complete: true}}}
	if cmd := view.finishVisiblePrefetchBatch(stale); cmd != nil || len(view.prefetch.warm) != 0 {
		t.Fatal("stale result changed warm state")
	}

	view.prefetch.targets = []prefetchTarget{target}
	failed := visiblePrefetchBatchMsg{generation: 4, results: []visiblePrefetchTopicResult{{target: target, err: errors.New("offline")}}}
	if cmd := view.finishVisiblePrefetchBatch(failed); cmd != nil {
		t.Fatal("cooled failure immediately retried")
	}
	if retryAt := view.prefetch.cooldown[target.fingerprint]; !retryAt.Equal(now.Add(visiblePrefetchFailureCooldown)) {
		t.Errorf("retry at = %s", retryAt)
	}
}
