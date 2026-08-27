package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/sync/errgroup"

	"github.com/basecamp/hey-sdk/go/pkg/generated"

	"github.com/basecamp/hey-cli/internal/mail"
	"github.com/basecamp/hey-cli/internal/messagecache"
)

const (
	visiblePrefetchDelay              = 250 * time.Millisecond
	visiblePrefetchBatchTopics        = 3
	visiblePrefetchTopicConcurrency   = 2
	visiblePrefetchMessageConcurrency = 4
	visiblePrefetchEntriesPerTopic    = 10
	visiblePrefetchSessionTopics      = 100
	visiblePrefetchSessionMessages    = 200
	visiblePrefetchSessionBytes       = int64(64 << 20)
	visiblePrefetchWarmTopics         = 64
	visiblePrefetchFailureCooldown    = 5 * time.Minute
)

var errVisiblePrefetchBudget = errors.New("visible message prefetch budget exhausted")

// messagePrefetchSource is the read-only HEY edge used by speculative work. The concrete
// source uses the SDK and message cache; tests use a bounded fake.
type messagePrefetchSource interface {
	Topic(context.Context, int64) (*generated.Topic, error)
	Message(context.Context, int64, int64, func() error, func(*generated.Message) error) (*generated.Message, messagecache.Outcome, error)
}

type sdkMessagePrefetchSource struct {
	vc *viewContext
}

func (s sdkMessagePrefetchSource) Topic(ctx context.Context, topicID int64) (*generated.Topic, error) {
	return s.vc.sdk.Topics().Get(ctx, topicID)
}

func (s sdkMessagePrefetchSource) Message(ctx context.Context, accountID, messageID int64, beforeFetch func() error, afterFetch func(*generated.Message) error) (*generated.Message, messagecache.Outcome, error) {
	return s.vc.messageReader.Message(ctx, accountID, messageID, func(ctx context.Context) (*generated.Message, error) {
		if err := beforeFetch(); err != nil {
			return nil, err
		}
		message, err := s.vc.sdk.Messages().Get(ctx, messageID)
		if err == nil && message != nil {
			err = afterFetch(message)
		}
		return message, err
	})
}

type prefetchFingerprint struct {
	topicID      int64
	accountID    int64
	updatedAt    int64
	visibleCount int32
}

type prefetchTarget struct {
	fingerprint prefetchFingerprint
	postingID   int64
}

type warmPrefetchedTopic struct {
	topic       generated.Topic
	entries     []mail.Entry
	attachments []messageAttachment
	complete    bool
	hydrated    bool
	used        uint64
}

type visiblePrefetchMetrics struct {
	batchesStarted  int
	batchesFinished int
	batchesCanceled int
	topicsAttempted int
	topicsWarmed    int
	topicsFailed    int
	messageHits     int
	messageMisses   int
	messagesFailed  int
	budgetExhausted int
}

type visibleMessagePrefetch struct {
	enabled bool
	visible bool
	source  messagePrefetchSource
	now     func() time.Time

	generation uint64
	targets    []prefetchTarget
	debouncing bool
	active     bool
	cancel     context.CancelFunc

	warm      map[prefetchFingerprint]warmPrefetchedTopic
	cooldown  map[prefetchFingerprint]time.Time
	useSerial uint64

	topicAttempts int
	messageMisses int
	retainedBytes int64
	budgetStopped bool
	metrics       visiblePrefetchMetrics
}

func newVisibleMessagePrefetch(vc *viewContext) visibleMessagePrefetch {
	prefetch := visibleMessagePrefetch{
		enabled:  vc.prefetchMessages && vc.messageReader != nil,
		now:      time.Now,
		warm:     make(map[prefetchFingerprint]warmPrefetchedTopic),
		cooldown: make(map[prefetchFingerprint]time.Time),
	}
	if prefetch.enabled {
		prefetch.source = sdkMessagePrefetchSource{vc: vc}
	}
	return prefetch
}

func prefetchFingerprintFor(posting mail.Posting) prefetchFingerprint {
	return prefetchFingerprint{
		topicID:      posting.TopicID,
		accountID:    posting.AccountID,
		updatedAt:    posting.UpdatedAt.UnixNano(),
		visibleCount: posting.VisibleEntryCount,
	}
}

func (v *mailView) setPrefetchVisible(visible bool) tea.Cmd {
	v.prefetch.visible = visible
	if !visible {
		v.stopVisiblePrefetch()
		return nil
	}
	return v.scheduleVisiblePrefetch()
}

func (v *mailView) stopVisiblePrefetch() {
	v.prefetch.generation++
	v.prefetch.targets = nil
	v.prefetch.debouncing = false
	if v.prefetch.cancel != nil {
		v.prefetch.cancel()
		v.prefetch.metrics.batchesCanceled++
	}
	v.prefetch.cancel = nil
	v.prefetch.active = false
}

func (v *mailView) visiblePrefetchEligible() bool {
	return v.prefetch.enabled && v.prefetch.visible && v.prefetch.source != nil &&
		!v.inThread && v.modal == nil && !v.jump.active && !v.requests.loading && v.pendingMutations == 0 &&
		v.pendingUnseenReturnPlace.openedPostingID == 0
}

func (v *mailView) visiblePrefetchTargets() []prefetchTarget {
	if !v.visiblePrefetchEligible() {
		return nil
	}
	list := &v.postingList
	if v.searchActive {
		list = &v.searchList
	}
	postings := list.renderedPostings()
	if len(postings) == 0 {
		return nil
	}

	targets := make([]prefetchTarget, 0, len(postings))
	add := func(posting mail.Posting) {
		if posting.TopicID <= 0 {
			return
		}
		target := prefetchTarget{fingerprint: prefetchFingerprintFor(posting), postingID: posting.ID}
		for _, existing := range targets {
			if existing.fingerprint == target.fingerprint {
				return
			}
		}
		targets = append(targets, target)
	}
	if selected := list.selectedPosting(); selected != nil {
		for _, posting := range postings {
			if posting.ID == selected.ID {
				add(posting)
				break
			}
		}
	}
	for _, posting := range postings {
		add(posting)
	}
	return targets
}

func (v *mailView) scheduleVisiblePrefetch() tea.Cmd {
	if !v.visiblePrefetchEligible() {
		// A foreground topic read may already share a message request with the active
		// batch. Let that useful request settle rather than canceling its single-flight
		// closure out from under the reader. Section/account changes call stop directly.
		if v.requests.kind != mailRequestTopic {
			v.stopVisiblePrefetch()
		}
		return nil
	}
	targets := v.visiblePrefetchTargets()
	if slices.Equal(v.prefetch.targets, targets) {
		if !v.prefetch.active && !v.prefetch.debouncing {
			return v.startNextVisiblePrefetchBatch()
		}
		return nil
	}
	v.stopVisiblePrefetch()
	v.prefetch.targets = targets
	if len(targets) == 0 {
		return nil
	}
	v.prefetch.generation++
	generation := v.prefetch.generation
	v.prefetch.debouncing = true
	return tea.Tick(visiblePrefetchDelay, func(time.Time) tea.Msg {
		return visiblePrefetchDueMsg{generation: generation}
	})
}

type visiblePrefetchDueMsg struct{ generation uint64 }

type visiblePrefetchTopicResult struct {
	target      prefetchTarget
	topic       *generated.Topic
	entries     []mail.Entry
	attachments []messageAttachment
	complete    bool
	hits        int
	misses      int
	failed      int
	retained    int64
	budgetHit   bool
	err         error
}

type visiblePrefetchBatchMsg struct {
	generation uint64
	results    []visiblePrefetchTopicResult
	canceled   bool
}

func (v *mailView) startNextVisiblePrefetchBatch() tea.Cmd {
	if !v.visiblePrefetchEligible() || v.prefetch.active || v.prefetch.debouncing || v.prefetch.budgetStopped {
		return nil
	}
	if v.prefetch.topicAttempts >= visiblePrefetchSessionTopics ||
		v.prefetch.messageMisses >= visiblePrefetchSessionMessages ||
		v.prefetch.retainedBytes >= visiblePrefetchSessionBytes {
		v.prefetch.budgetStopped = true
		v.prefetch.metrics.budgetExhausted++
		return nil
	}

	now := v.prefetch.now()
	batch := make([]prefetchTarget, 0, visiblePrefetchBatchTopics)
	for _, target := range v.prefetch.targets {
		if warm, ok := v.prefetch.warm[target.fingerprint]; ok && warm.complete {
			continue
		}
		if retryAt, failed := v.prefetch.cooldown[target.fingerprint]; failed && now.Before(retryAt) {
			continue
		}
		batch = append(batch, target)
		if len(batch) == visiblePrefetchBatchTopics || v.prefetch.topicAttempts+len(batch) >= visiblePrefetchSessionTopics {
			break
		}
	}
	if len(batch) == 0 {
		return nil
	}

	v.prefetch.active = true
	v.prefetch.topicAttempts += len(batch)
	v.prefetch.metrics.batchesStarted++
	v.prefetch.metrics.topicsAttempted += len(batch)
	generation := v.prefetch.generation
	ctx, cancel := context.WithCancel(v.vc.ctx) //nolint:gosec // G118: cancel is stored and called when the target is invalidated
	v.prefetch.cancel = cancel
	messageAllowance := visiblePrefetchSessionMessages - v.prefetch.messageMisses
	byteAllowance := visiblePrefetchSessionBytes - v.prefetch.retainedBytes
	source := v.prefetch.source
	return fetchVisiblePrefetchBatch(ctx, generation, source, batch, messageAllowance, byteAllowance)
}

func fetchVisiblePrefetchBatch(ctx context.Context, generation uint64, source messagePrefetchSource, targets []prefetchTarget, messageAllowance int, byteAllowance int64) tea.Cmd {
	return func() tea.Msg {
		results := make([]visiblePrefetchTopicResult, len(targets))
		messageSlots := make(chan struct{}, visiblePrefetchMessageConcurrency)
		var misses atomic.Int64
		var retained atomic.Int64
		group, groupCtx := errgroup.WithContext(ctx)
		group.SetLimit(visiblePrefetchTopicConcurrency)
		for index, target := range targets {
			group.Go(func() error {
				results[index] = fetchVisiblePrefetchTopic(groupCtx, source, target, messageSlots, &misses, int64(messageAllowance), &retained, byteAllowance)
				return nil
			})
		}
		_ = group.Wait()
		return visiblePrefetchBatchMsg{generation: generation, results: results, canceled: ctx.Err() != nil}
	}
}

func fetchVisiblePrefetchTopic(ctx context.Context, source messagePrefetchSource, target prefetchTarget, messageSlots chan struct{}, misses *atomic.Int64, messageAllowance int64, retained *atomic.Int64, byteAllowance int64) visiblePrefetchTopicResult {
	result := visiblePrefetchTopicResult{target: target}
	topic, err := source.Topic(ctx, target.fingerprint.topicID)
	if err != nil {
		result.err = err
		return result
	}
	if topic == nil {
		result.err = fmt.Errorf("topic %d returned no data", target.fingerprint.topicID)
		return result
	}
	result.topic = topic
	accountID := topic.AccountId
	if accountID <= 0 {
		accountID = target.fingerprint.accountID
	}
	if accountID <= 0 {
		result.err = fmt.Errorf("topic %d did not identify its mail account", topic.Id)
		return result
	}

	entries := topic.Entries
	if len(entries) > visiblePrefetchEntriesPerTopic {
		entries = entries[:visiblePrefetchEntriesPerTopic]
	}
	entryErrors := make([]error, len(entries))
	messages := make([]generated.Message, len(entries))
	outcomes := make([]messagecache.Outcome, len(entries))
	attempted := make([]bool, len(entries))
	sizes := make([]int64, len(entries))
	group, groupCtx := errgroup.WithContext(ctx)
	for index, entry := range entries {
		if entry.Id <= 0 {
			entryErrors[index] = errors.New("entry did not identify its message")
			continue
		}
		group.Go(func() error {
			select {
			case messageSlots <- struct{}{}:
				defer func() { <-messageSlots }()
			case <-groupCtx.Done():
				entryErrors[index] = groupCtx.Err()
				return nil
			}
			message, outcome, messageErr := source.Message(groupCtx, accountID, entry.Id, func() error {
				if !reservePrefetchUnit(misses, messageAllowance) {
					return errVisiblePrefetchBudget
				}
				attempted[index] = true
				return nil
			}, func(message *generated.Message) error {
				size := int64(len(message.Content))
				if !reservePrefetchBytes(retained, byteAllowance, size) {
					return errVisiblePrefetchBudget
				}
				sizes[index] = size
				return nil
			})
			outcomes[index] = outcome
			if messageErr != nil {
				entryErrors[index] = messageErr
				return nil
			}
			if message == nil {
				entryErrors[index] = errors.New("message returned no data")
				return nil
			}
			if attempted[index] {
				outcomes[index] = messagecache.OutcomeMiss
			}
			messages[index] = *message
			return nil
		})
	}
	_ = group.Wait()

	result.complete = target.fingerprint.visibleCount > 0 &&
		int(target.fingerprint.visibleCount) == len(topic.Entries) &&
		len(topic.Entries) <= visiblePrefetchEntriesPerTopic
	for index, entryErr := range entryErrors {
		switch outcomes[index] {
		case messagecache.OutcomeHit:
			result.hits++
		case messagecache.OutcomeMiss, messagecache.OutcomeExpired, messagecache.OutcomeCorrupt, messagecache.OutcomeOversized, messagecache.OutcomeDisabled:
			if attempted[index] {
				result.misses++
			}
		}
		result.retained += sizes[index]
		if entryErr != nil {
			result.complete = false
			result.failed++
			if result.err == nil {
				result.err = entryErr
			}
			if errors.Is(entryErr, errVisiblePrefetchBudget) {
				result.budgetHit = true
			}
		}
	}
	if result.complete {
		result.entries, result.attachments = hydrateTopicMessages(*topic, messages)
	}
	return result
}

func reservePrefetchUnit(used *atomic.Int64, maximum int64) bool {
	for {
		current := used.Load()
		if current >= maximum {
			return false
		}
		if used.CompareAndSwap(current, current+1) {
			return true
		}
	}
}

func reservePrefetchBytes(used *atomic.Int64, maximum, size int64) bool {
	if size < 0 {
		return false
	}
	for {
		current := used.Load()
		if size > maximum-current {
			return false
		}
		if used.CompareAndSwap(current, current+size) {
			return true
		}
	}
}

func (v *mailView) finishVisiblePrefetchBatch(msg visiblePrefetchBatchMsg) tea.Cmd {
	if msg.generation != v.prefetch.generation {
		return nil
	}
	v.prefetch.active = false
	v.prefetch.cancel = nil
	if msg.canceled {
		v.prefetch.metrics.batchesCanceled++
		return nil
	}
	v.prefetch.metrics.batchesFinished++
	now := v.prefetch.now()
	for _, result := range msg.results {
		v.prefetch.messageMisses += result.misses
		v.prefetch.retainedBytes += result.retained
		v.prefetch.metrics.messageHits += result.hits
		v.prefetch.metrics.messageMisses += result.misses
		v.prefetch.metrics.messagesFailed += result.failed
		if result.budgetHit && !v.prefetch.budgetStopped {
			v.prefetch.budgetStopped = true
			v.prefetch.metrics.budgetExhausted++
		}
		if result.topic != nil {
			if result.complete {
				v.storeHydratedPrefetchedTopic(result.target.fingerprint, *result.topic, result.entries, result.attachments)
			} else {
				v.storeWarmPrefetchedTopic(result.target.fingerprint, *result.topic, false)
			}
		}
		if result.complete {
			delete(v.prefetch.cooldown, result.target.fingerprint)
			v.prefetch.metrics.topicsWarmed++
		} else {
			v.prefetch.cooldown[result.target.fingerprint] = now.Add(visiblePrefetchFailureCooldown)
			v.prefetch.metrics.topicsFailed++
		}
	}
	return v.startNextVisiblePrefetchBatch()
}

func (v *mailView) storeWarmPrefetchedTopic(fingerprint prefetchFingerprint, topic generated.Topic, complete bool) {
	v.putWarmPrefetchedTopic(fingerprint, warmPrefetchedTopic{topic: topic, complete: complete})
}

func (v *mailView) storeHydratedPrefetchedTopic(fingerprint prefetchFingerprint, topic generated.Topic, entries []mail.Entry, attachments []messageAttachment) {
	v.putWarmPrefetchedTopic(fingerprint, warmPrefetchedTopic{
		topic: topic, entries: entries, attachments: attachments, complete: true, hydrated: true,
	})
}

func (v *mailView) putWarmPrefetchedTopic(fingerprint prefetchFingerprint, warmTopic warmPrefetchedTopic) {
	v.prefetch.useSerial++
	warmTopic.used = v.prefetch.useSerial
	v.prefetch.warm[fingerprint] = warmTopic
	for len(v.prefetch.warm) > visiblePrefetchWarmTopics {
		var (
			oldestFingerprint prefetchFingerprint
			oldest            warmPrefetchedTopic
			haveOldest        bool
		)
		for candidate, warm := range v.prefetch.warm {
			if !haveOldest || warm.used < oldest.used || (warm.used == oldest.used && candidate.topicID < oldestFingerprint.topicID) {
				oldestFingerprint, oldest, haveOldest = candidate, warm, true
			}
		}
		delete(v.prefetch.warm, oldestFingerprint)
	}
}

func (v *mailView) warmPrefetchFor(posting mail.Posting) *warmPrefetchedTopic {
	fingerprint := prefetchFingerprintFor(posting)
	warm, ok := v.prefetch.warm[fingerprint]
	if !ok {
		return nil
	}
	v.prefetch.useSerial++
	warm.used = v.prefetch.useSerial
	v.prefetch.warm[fingerprint] = warm
	return &warm
}

func (v *mailView) warmTopicFor(posting mail.Posting) *generated.Topic {
	warm := v.warmPrefetchFor(posting)
	if warm == nil {
		return nil
	}
	topic := warm.topic
	return &topic
}
