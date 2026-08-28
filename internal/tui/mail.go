package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
	hey "github.com/basecamp/hey-sdk/go/pkg/hey"

	"github.com/basecamp/hey-cli/internal/apierr"
	attachmentfiles "github.com/basecamp/hey-cli/internal/attachments"
	internalfolders "github.com/basecamp/hey-cli/internal/folders"
	"github.com/basecamp/hey-cli/internal/htmlutil"
	"github.com/basecamp/hey-cli/internal/mail"
	"github.com/basecamp/hey-cli/internal/markdown"
	"github.com/basecamp/hey-cli/internal/terminal"
	"github.com/basecamp/hey-cli/internal/threadload"
	"github.com/basecamp/hey-cli/internal/tuikeymap"
)

// --- Mail messages ---

const maxConcurrentMessageFetches = 6

type mailRequestKind int

const (
	mailRequestNone mailRequestKind = iota
	mailRequestPostings
	mailRequestTopic
	mailRequestReply
	mailRequestForward
	mailRequestSearch
	mailRequestBundle
	mailRequestSeen
	mailRequestBulkReply
)

type boxesLoadedMsg []mail.Source

type mailSourcesLoadedMsg struct {
	requestID uint64
	sources   []mail.Source
	// screenerCount is what The Screener holds, and screenerStream is the signed stream
	// name to follow to be told when that changes. HEY serves both from the one read.
	screenerCount  int
	screenerStream string
	folderErr      error
	collectionErr  error
}

type postingsLoadedMsg struct {
	requestID  uint64
	boxID      int64
	sourceKind mail.Kind
	nextPage   string
	postings   []mail.Posting
	err        error
}

// postingsAppendedMsg is the page below the one on screen, read because the reader
// scrolled towards the bottom of the list. It has its own lane so it can never be mistaken
// for the read the user is waiting on, and so it lands under the cursor rather than
// carrying it back to the top.
type postingsAppendedMsg struct {
	requestID  uint64
	boxID      int64
	sourceKind mail.Kind
	nextPage   string
	postings   []mail.Posting
	err        error
}

// postingsRefreshedMsg is a box re-read after it changed underneath the reader. It has
// its own lane so it can never be mistaken for a read the user asked for, and so a list
// that is on screen is updated in place rather than replaced.
type postingsRefreshedMsg struct {
	requestID  uint64
	boxID      int64
	sourceKind mail.Kind
	nextPage   string
	postings   []mail.Posting
	err        error
}

type topicLoadedMsg struct {
	requestID     uint64
	boxID         int64
	topicID       int64
	topic         *generated.Topic
	postingID     int64
	targetEntryID int64
	accountID     int64
	title         string
	entries       []mail.Entry
	attachments   []messageAttachment
	images        [][]byte
	// notice says what the read did not get, or is empty; complete is whether it got
	// everything — every entry in the index, every body within the limits.
	notice   string
	complete bool
	err      error
}

type topicImagesLoadedMsg struct {
	topicID int64
	images  [][]byte
}

type messageInfoLoadedMsg struct {
	topicID int64
	entryID int64
	cached  bool
	err     error
}

type listMessageInfoLoadedMsg struct {
	postingID int64
	topicID   int64
	entryID   int64
	cached    bool
	err       error
}

type readerMessageInfo struct {
	entryID  int64
	checking bool
	cached   bool
	err      error
}

type listMessageInfo struct {
	postingID int64
	topicID   int64
	entryID   int64
	checking  bool
	cached    bool
	err       error
}

type searchResultsLoadedMsg struct {
	requestID uint64
	query     string
	nextPage  int
	postings  []mail.Posting
	err       error
}

// searchResultsAppendedMsg is the page of matches below the ones on screen, read because
// the reader scrolled towards the bottom of the results. Its own lane, like a box's.
type searchResultsAppendedMsg struct {
	requestID uint64
	query     string
	nextPage  int
	postings  []mail.Posting
	err       error
}

// bundleLoadedMsg is the first page of what a bundle row opens: the unseen threads
// inside an unread bundle, or — for a bundle that has been read through — every thread
// with its contact, which is where the web app sends a read bundle. contactID says
// which; zero is the unseen list for postingID's bundle.
type bundleLoadedMsg struct {
	requestID uint64
	boxID     int64
	postingID int64
	contactID int64
	title     string
	nextPage  string
	postings  []mail.Posting
	err       error
}

// bundleAppendedMsg is the page of a bundle's threads below the ones on screen, read
// because the reader scrolled towards the bottom. Its own lane, like a box's.
type bundleAppendedMsg struct {
	requestID uint64
	postingID int64
	contactID int64
	nextPage  string
	postings  []mail.Posting
	err       error
}

// seenLoadedMsg is the first page of the Imbox's Previously Seen threads, read on
// their own route when the reader jumps to the seen screen. The screen is never
// re-read live — the box underneath still refreshes through its own lane, and
// reopening reads the list fresh.
type seenLoadedMsg struct {
	requestID uint64
	nextPage  string
	postings  []mail.Posting
	err       error
}

// seenAppendedMsg is the page of seen threads below the ones on screen, read because
// the reader scrolled towards the bottom. Its own lane, like a box's.
type seenAppendedMsg struct {
	requestID uint64
	nextPage  string
	postings  []mail.Posting
	err       error
}

type moreRequestReason int

const (
	moreRequestNone moreRequestReason = iota
	moreRequestAutomatic
	moreRequestLoadedBottom
	moreRequestJump
	moreRequestUnseenReturn
	moreRequestCoverDiscovery
)

type attachmentSavedMsg struct {
	topicID      int64
	attachmentID string
	path         string
	err          error
}

type attachmentOpenedMsg struct {
	topicID      int64
	attachmentID string
	filename     string
	err          error
}

type postingActionEffect int

const (
	postingActionNone postingActionEffect = iota
	postingActionRemove
	postingActionSeen
	postingActionUnseen
	postingActionIgnore
	postingActionStopIgnoring
)

type postingActionDoneMsg struct {
	action        string
	boxID         int64
	sourceKind    mail.Kind
	postingID     int64
	effect        postingActionEffect
	seen          bool // the action was taken on the Previously Seen screen
	returnToImbox bool
	err           error
}

type postingsSeenMsg struct {
	boxID      int64
	sourceKind mail.Kind
	postingIDs []int64
	err        error
}

type postingsActionDoneMsg struct {
	action     string
	boxID      int64
	sourceKind mail.Kind
	postingIDs []int64
	effect     postingActionEffect
	err        error
}

// postingSeenMsg reports the mark-seen that opening a thread triggers on its
// own, as the web app does out of band once it has rendered the topic.
type postingSeenMsg struct {
	boxID      int64
	sourceKind mail.Kind
	postingID  int64
	err        error
}

type postingUnseenMsg struct {
	boxID      int64
	sourceKind mail.Kind
	postingID  int64
	err        error
}

type unseenRequest struct {
	boxID      int64
	sourceKind mail.Kind
	postingID  int64
}

type threadReturnPlace struct {
	sourceID           int64
	sourceKind         mail.Kind
	openedPostingID    int64
	anchorPostingID    int64
	fallback           int
	afterAutomaticSeen bool
}

// screenerCountLoadedMsg is the Screener's count read again, and with it the signed
// stream name HEY serves alongside it. Carrying the name is what lets a closed stream be
// opened again: this read is reachable from ctrl+r and from the doorbell, and the read
// that discovers the mail sources is not.
type screenerCountLoadedMsg struct {
	count          int
	screenerStream string
	err            error
}

type folderChangeResult struct {
	change folderChange
	err    error
}

type folderChangesDoneMsg struct {
	sourceID   int64
	sourceKind mail.Kind
	targets    int
	results    []folderChangeResult
}

type folderCreatedMsg struct {
	picker       *folderPicker
	sourceID     int64
	sourceKind   mail.Kind
	name         string
	postingIDs   []int64
	knownIDs     map[int64]struct{}
	folders      []mail.Source
	createErr    error
	discoveryErr error
	mutation     bool
}

type collectionActionDoneMsg struct {
	action     string
	sourceID   int64
	sourceKind mail.Kind
	postingID  int64
	collection mail.Collection
	added      bool
	seen       bool // the action was taken on the Previously Seen screen
	err        error
}

// --- Mail section view ---

type mailView struct {
	vc *viewContext

	boxes    []mail.Source
	boxIndex int

	postingPaging            listPaging
	postingList              contentList
	topicViewport            viewport.Model
	topicContent             string
	topicID                  int64
	topicPostingID           int64
	topicAccountID           int64
	topicName                string
	topicFolders             []mail.Folder
	openedThreadReturnPlace  threadReturnPlace
	pendingUnseenReturnPlace threadReturnPlace
	unseenReturnPages        int
	entries                  []mail.Entry
	attachments              []messageAttachment
	attachmentCursor         int
	imageContent             string
	entryOffsets             []int // line where each message starts in the thread content
	inThread                 bool
	threadNotice             string // what the open thread's read did not get; stays until the thread is left
	contentHeight            int    // the rows the section has, which the thread's notices and viewport share
	readerDocument           readerDocument
	readerQuery              string
	readerMatches            []readerMatch
	readerMatchIndex         int
	readerInfo               readerMessageInfo
	listInfo                 listMessageInfo

	modal                  modal                          // the form or picker over the list, and the only one there can be
	jump                   listJump                       // the bounded index fetch, which captures input until it lands or stops
	jumpStatus             string                         // compact outcome kept in the list status until the next key
	jumpStatusTarget       int                            // requested index retained while that outcome is shown
	listStates             map[listStateKey]listViewState // session-only limit and cursor state per source/search
	cover                  coverPreset                    // the session's cover; HEY does not serve one to read
	searchList             contentList
	searchActive           bool
	searchQuery            string
	searchNextPage         int  // the page of matches after the ones on screen, zero at the last
	searchLoadingMore      bool // a page of matches is already on its way
	bundleList             contentList
	bundleActive           bool
	bundlePostingID        int64  // the bundle row the open list belongs to
	bundleContactID        int64  // set when the list is the contact's threads instead of the bundle's unseen
	bundleTitle            string // what the list is, sanitized: "New from X" or "All threads with X"
	bundleNextPage         string // the cursor for the page below, empty at the last
	bundleLoadingMore      bool   // a page of the bundle is already on its way
	seenList               contentList
	seenActive             bool
	seenNextPage           string                  // the cursor for the page below, empty at the last
	seenLoadingMore        bool                    // a page of seen threads is already on its way
	screenerCount          int                     // senders waiting in The Screener
	lastBulkReplyID        int64                   // delayed delivery currently available for undo
	pendingMutations       int                     // writes that must finish before changing the account context
	openingSeen            map[int64]struct{}      // automatic mark-seen requests still in flight, by posting
	pendingUnseen          map[int64]unseenRequest // unseen requests held until each posting's automatic mark-seen finishes
	notice                 string                  // one-shot confirmation shown above the posting list
	requests               requestLane[mailRequestKind]
	sourceRequestID        uint64
	folderDiscoveryErr     string
	collectionDiscoveryErr string
	prefetch               visibleMessagePrefetch

	liveRequestID       uint64             // identifies the only live re-read allowed to update the list
	liveRefreshDue      bool               // a re-read is already on its way
	liveUpdatesOver     bool               // the changes stream closed, so the list is a snapshot again
	moreRequestID       uint64             // identifies the only page-below read allowed to grow the list
	moreReason          moreRequestReason  // why that page was requested; G must stop after exactly one
	moreCancel          context.CancelFunc // cancels that read when a jump or source switch invalidates it
	coverDiscoveryPages int                // bounded pages read ahead to find the covered Previously Seen fold
	searchMoreID        uint64             // the same, for the search results
	searchMoreReason    moreRequestReason
	searchMoreCancel    context.CancelFunc
	bundleMoreID        uint64 // the same, for an open bundle's threads
	seenMoreID          uint64 // the same, for the Previously Seen screen
}

func newMailView(vc *viewContext) *mailView {
	view := &mailView{
		vc:            vc,
		topicViewport: viewport.New(viewport.WithWidth(0), viewport.WithHeight(0)),
		searchList:    contentList{hideSeenState: true},
		bundleList:    contentList{hideSeenState: true},
		seenList:      contentList{hideSeenState: true},
	}
	view.prefetch = newVisibleMessagePrefetch(vc)
	if vc.loadCover != nil {
		view.cover = parseCoverPreset(vc.loadCover())
	}
	return view
}

func (v *mailView) Init() tea.Cmd {
	if len(v.boxes) == 0 {
		return v.requestSources()
	}
	if v.boxIndex < len(v.boxes) {
		return v.requestPostings(v.boxes[v.boxIndex])
	}
	return nil
}

func (v *mailView) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case visiblePrefetchDueMsg:
		if msg.generation != v.prefetch.generation {
			return nil, true
		}
		v.prefetch.debouncing = false
		if current := v.visiblePrefetchTargets(); !slices.Equal(current, v.prefetch.targets) {
			return v.scheduleVisiblePrefetch(), true
		}
		return v.startNextVisiblePrefetchBatch(), true

	case visiblePrefetchBatchMsg:
		return v.finishVisiblePrefetchBatch(msg), true

	case mailSourcesLoadedMsg:
		if msg.requestID != v.sourceRequestID {
			return nil, true
		}
		v.screenerCount = msg.screenerCount
		sources := msg.sources
		if msg.folderErr != nil {
			v.folderDiscoveryErr = msg.folderErr.Error()
			for _, source := range v.boxes {
				if source.Kind == mail.KindFolder {
					sources = append(sources, source)
				}
			}
		} else {
			v.folderDiscoveryErr = ""
		}
		if msg.collectionErr != nil {
			v.collectionDiscoveryErr = msg.collectionErr.Error()
			for _, source := range v.boxes {
				if source.Kind == mail.KindCollection {
					sources = append(sources, source)
				}
			}
		} else {
			v.collectionDiscoveryErr = ""
		}
		v.updateSourceDiscoveryNotice()
		return v.applySources(sources), true

	case boxesLoadedMsg:
		return v.applySources([]mail.Source(msg)), true

	case screenerCountLoadedMsg:
		if msg.err == nil {
			v.screenerCount = msg.count
		}
		return nil, true

	case postingsLoadedMsg:
		if !v.acceptsPostingsLoaded(msg) {
			return nil, true
		}
		v.requests.finish(msg.requestID)
		if msg.err != nil {
			return func() tea.Msg { return errMsg{msg.err} }, true
		}
		// Only the Imbox separates New for You from Previously Seen and marks
		// unread threads with the dot; every other source is one flat list. The
		// Imbox is also the only box HEY lets you cover.
		isImbox := v.showsImbox()
		v.postingList.hideSeenState = !isImbox
		if isImbox {
			v.postingList.setCover(v.cover)
		} else {
			v.postingList.setCover(coverNone)
		}
		if source := v.currentSource(); source != nil {
			v.replaceListFromState(&v.postingList, sourceListStateKey(*source), msg.postings)
		} else {
			v.postingList.setPostings(msg.postings)
		}
		v.postingPaging.read(postingIDs(msg.postings), msg.nextPage)
		if v.pendingUnseenReturnPlace.openedPostingID != 0 {
			return v.continueUnseenReturnRestore(), true
		}
		v.coverDiscoveryPages = 1
		if v.needsCoverDiscovery() {
			v.postingList.coverSearching = true
			v.postingList.settleCover()
			return v.loadOneMorePostings(moreRequestCoverDiscovery), true
		}
		v.coverDiscoveryPages = 0
		return tea.Batch(v.loadMorePostings(), v.scheduleVisiblePrefetch()), true

	case postingsAppendedMsg:
		if msg.requestID != v.moreRequestID || msg.boxID != v.currentBoxID() || msg.sourceKind != v.currentSourceKind() {
			return nil, true
		}
		reason := v.moreReason
		v.moreReason = moreRequestNone
		v.stopMorePostingsRequest()
		v.postingPaging.loading = false
		if msg.err != nil {
			if reason == moreRequestJump {
				v.failJump(msg.err)
			} else {
				if reason == moreRequestUnseenReturn {
					v.clearUnseenReturnRestore()
				}
				if reason == moreRequestCoverDiscovery {
					v.finishCoverDiscovery()
				}
				v.noteFailure("Could not load more mail", msg.err)
			}
			return nil, true
		}
		v.postingList.growPostings(msg.postings)
		v.postingPaging.grew(len(msg.postings), msg.nextPage)
		if reason == moreRequestJump {
			v.jump.pages++
			return v.continueJump(), true
		}
		if reason == moreRequestUnseenReturn {
			v.unseenReturnPages++
			return v.continueUnseenReturnRestore(), true
		}
		if reason == moreRequestCoverDiscovery {
			v.coverDiscoveryPages++
			if v.needsCoverDiscovery() && v.coverDiscoveryPages < maxJumpPages {
				return v.loadOneMorePostings(moreRequestCoverDiscovery), true
			}
			v.finishCoverDiscovery()
			return v.scheduleVisiblePrefetch(), true
		}
		if reason == moreRequestLoadedBottom {
			return v.scheduleVisiblePrefetch(), true
		}
		return tea.Batch(v.loadMorePostings(), v.scheduleVisiblePrefetch()), true

	case mailRefreshDueMsg:
		return v.refreshBox(msg.boxID), true

	case postingsRefreshedMsg:
		if msg.requestID != v.liveRequestID || msg.boxID != v.currentBoxID() || msg.sourceKind != v.currentSourceKind() {
			return nil, true
		}
		if v.jump.active || v.listJumpOpen() || v.listLimitOpen() {
			v.liveRefreshDue = true
			return refreshMailLaterCmd(msg.boxID, liveRetryDelay), true
		}
		if msg.err != nil {
			v.noteFailure("Could not refresh mail", msg.err)
			return nil, true
		}
		v.postingList.refreshHead(msg.postings, v.postingPaging.headIDs)
		v.postingPaging.refreshed(postingIDs(msg.postings), msg.nextPage)
		return v.scheduleVisiblePrefetch(), true

	case searchResultsLoadedMsg:
		if cmd, ok := v.requests.settle(newRequestResult(msg.requestID, msg.err)); !ok {
			return cmd, true
		}
		v.searchActive = true
		v.searchQuery = msg.query
		v.searchNextPage = msg.nextPage
		v.searchLoadingMore = false
		v.replaceListFromState(&v.searchList, searchListStateKey(msg.query), msg.postings)
		return tea.Batch(v.loadMoreSearchResults(), v.scheduleVisiblePrefetch()), true

	case searchResultsAppendedMsg:
		if msg.requestID != v.searchMoreID || !v.searchActive || msg.query != v.searchQuery {
			return nil, true
		}
		reason := v.searchMoreReason
		v.searchMoreReason = moreRequestNone
		v.stopMoreSearchRequest()
		v.searchLoadingMore = false
		if msg.err != nil {
			if reason == moreRequestJump {
				v.failJump(msg.err)
			} else {
				v.noteFailure("Could not load more results", msg.err)
			}
			return nil, true
		}
		v.searchList.growPostings(msg.postings)
		if len(msg.postings) == 0 {
			v.searchNextPage = 0
		} else {
			v.searchNextPage = msg.nextPage
		}
		if reason == moreRequestJump {
			v.jump.pages++
			return v.continueJump(), true
		}
		if reason == moreRequestLoadedBottom {
			return v.scheduleVisiblePrefetch(), true
		}
		return tea.Batch(v.loadMoreSearchResults(), v.scheduleVisiblePrefetch()), true

	case bundleLoadedMsg:
		if msg.boxID != v.currentBoxID() {
			return nil, true
		}
		if cmd, ok := v.requests.settle(newRequestResult(msg.requestID, msg.err)); !ok {
			return cmd, true
		}
		v.bundleActive = true
		v.bundlePostingID = msg.postingID
		v.bundleContactID = msg.contactID
		v.bundleTitle = msg.title
		v.bundleNextPage = msg.nextPage
		v.bundleLoadingMore = false
		v.bundleList.setPostings(msg.postings)
		return v.loadMoreBundlePostings(), true

	case bundleAppendedMsg:
		if msg.requestID != v.bundleMoreID || !v.bundleActive || msg.postingID != v.bundlePostingID || msg.contactID != v.bundleContactID {
			return nil, true
		}
		v.bundleLoadingMore = false
		if msg.err != nil {
			v.noteFailure("Could not load more mail", msg.err)
			return nil, true
		}
		v.bundleList.growPostings(msg.postings)
		if len(msg.postings) == 0 {
			v.bundleNextPage = ""
		} else {
			v.bundleNextPage = msg.nextPage
		}
		return v.loadMoreBundlePostings(), true

	case seenLoadedMsg:
		if cmd, ok := v.requests.settle(newRequestResult(msg.requestID, msg.err)); !ok {
			return cmd, true
		}
		if !v.seenActive {
			return nil, true
		}
		v.seenNextPage = msg.nextPage
		v.seenLoadingMore = false
		v.seenList.setPostings(msg.postings)
		return v.loadMoreSeenPostings(), true

	case seenAppendedMsg:
		if msg.requestID != v.seenMoreID || !v.seenActive {
			return nil, true
		}
		v.seenLoadingMore = false
		if msg.err != nil {
			v.noteFailure("Could not load more mail", msg.err)
			return nil, true
		}
		v.seenList.growPostings(msg.postings)
		if len(msg.postings) == 0 {
			v.seenNextPage = ""
		} else {
			v.seenNextPage = msg.nextPage
		}
		return v.loadMoreSeenPostings(), true

	case topicLoadedMsg:
		// A zero box identifies a topic opened directly rather than selected from
		// the current list. It remains valid while sources load or another section
		// is on screen.
		if (msg.boxID != 0 && msg.boxID != v.currentBoxID()) || !v.requests.accepts(newRequestResult(msg.requestID, msg.err)) {
			return nil, true
		}
		v.requests.finish(msg.requestID)
		if msg.err != nil {
			v.inThread = false
			v.noteFailure("Could not open thread", msg.err)
			return nil, true
		}
		if msg.topic != nil {
			if posting := v.openedPosting(msg.postingID); posting != nil && posting.TopicID == msg.topicID {
				v.storeHydratedPrefetchedTopic(prefetchFingerprintFor(*posting), *msg.topic, msg.entries, msg.attachments)
			}
		}
		return v.openLoadedTopic(msg), true

	case topicImagesLoadedMsg:
		if !v.inThread || msg.topicID != v.topicID {
			return nil, true
		}
		return v.appendTopicImages(msg.images), true

	case messageInfoLoadedMsg:
		if !v.inThread || msg.topicID != v.topicID || msg.entryID != v.readerInfo.entryID {
			return nil, true
		}
		v.readerInfo.checking = false
		v.readerInfo.cached = msg.cached
		v.readerInfo.err = msg.err
		return nil, true

	case listMessageInfoLoadedMsg:
		selected := v.currentListPosting()
		if v.inThread || selected == nil || selected.ID != msg.postingID ||
			msg.postingID != v.listInfo.postingID || msg.topicID != v.listInfo.topicID {
			return nil, true
		}
		v.listInfo.entryID = msg.entryID
		v.listInfo.checking = false
		v.listInfo.cached = msg.cached
		v.listInfo.err = msg.err
		return nil, true

	case replyContextLoadedMsg:
		if msg.boxID != v.currentBoxID() {
			return nil, true
		}
		if cmd, ok := v.requests.settle(newRequestResult(msg.requestID, msg.err)); !ok {
			return cmd, true
		}
		form := newReplyForm(msg, v.vc.styles)
		v.openModal(form)
		return form.init(), true

	case forwardContextLoadedMsg:
		if msg.boxID != v.currentBoxID() {
			return nil, true
		}
		if cmd, ok := v.requests.settle(newRequestResult(msg.requestID, msg.err)); !ok {
			return cmd, true
		}
		form := newForwardForm(msg, v.vc.styles)
		v.openModal(form)
		return form.init(), true

	case bulkReplyDraftLoadedMsg:
		if !v.requests.accepts(newRequestResult(msg.requestID, msg.err)) || msg.boxID != v.currentBoxID() || msg.seen != v.seenActive {
			return nil, true
		}
		v.requests.finish(msg.requestID)
		if msg.err != nil {
			v.noteFailure("Could not preview bulk reply", msg.err)
			return nil, true
		}
		if msg.draft == nil || len(msg.draft.Entries) == 0 {
			return notify("No replyable threads found; nothing was sent"), true
		}
		form := newBulkReplyForm(msg.postingIDs, msg.draft, msg.seen, v.vc.styles)
		v.openModal(form)
		return form.init(), true

	case bulkReplySentMsg:
		form := modalOf[*bulkReplyForm](v)
		if form == nil {
			return nil, true
		}
		if msg.err != nil {
			form.sending = false
			form.status = errorNotice("Send failed", msg.err)
			form.isError = true
			return nil, true
		}
		if msg.delivery == nil {
			form.sending = false
			form.status = "Send failed: HEY returned no delivery"
			form.isError = true
			return nil, true
		}
		v.modal = nil
		if msg.seen {
			v.seenList.clearSelected()
		} else {
			v.postingList.clearSelected()
		}
		count := int(msg.delivery.EntriesCount)
		sent := fmt.Sprintf("%d bulk %s sent", count, replyNoun(count))
		v.lastBulkReplyID = 0
		if msg.delivery.Delayed {
			sent = fmt.Sprintf("%d bulk %s queued with undo available", count, replyNoun(count))
			// The undo stands in the help bar for as long as it is available, so the
			// toast can say so and go.
			if msg.delivery.Id > 0 {
				v.lastBulkReplyID = msg.delivery.Id
				if key := v.vc.keys.Primary(tuikeymap.ActionMailListUndo); key != "" {
					sent += " — press " + key + " to undo"
				}
			}
		}
		if msg.skipped > 0 {
			sent += fmt.Sprintf("; %d skipped", msg.skipped)
		}
		return notify(sent), true

	case bulkReplyUndoneMsg:
		v.finishMutation()
		if msg.id != v.lastBulkReplyID {
			return nil, true
		}
		if msg.err != nil {
			v.noteFailure("Could not undo bulk reply", msg.err)
			return nil, true
		}
		v.lastBulkReplyID = 0
		return notify("Bulk reply recalled"), true

	case snippetsLoadedMsg:
		form := modalOf[*composeForm](v)
		if form == nil || form != msg.form || form.snippetRequestID != msg.requestID {
			return nil, true
		}
		if msg.err == nil {
			form.availableSnippets = msg.snippets
			form.snippetsLoaded = true
		}
		if form.snippetPicker != nil {
			form.snippetPicker.loaded(msg.snippets, msg.err)
		}
		return nil, true

	case composeSentMsg:
		form := modalOf[*composeForm](v)
		if form == nil {
			return nil, true
		}
		if msg.err != nil {
			form.sending = false
			form.setStatus(errorNotice("Send failed", msg.err), true)
			return nil, true
		}
		v.modal = nil
		return notify(msg.label), true

	case attachmentSavedMsg:
		if !v.currentAttachmentAction(msg.topicID, msg.attachmentID) {
			return nil, true
		}
		if msg.err != nil {
			saveErr := apierr.AsError(msg.err)
			if saveErr.Code == "usage" && strings.HasPrefix(saveErr.Message, "destination already exists:") {
				return notify("Attachment already exists: " + msg.path), true
			}
			v.noteFailure("Could not save attachment", msg.err)
			return nil, true
		}
		return notify("Saved attachment to " + msg.path), true

	case attachmentOpenedMsg:
		if !v.currentAttachmentAction(msg.topicID, msg.attachmentID) {
			return nil, true
		}
		if msg.err != nil {
			v.noteFailure("Could not open attachment", msg.err)
			return nil, true
		}
		return notify("Opened attachment " + msg.filename), true

	case postingActionDoneMsg:
		v.finishMutation()
		if msg.seen {
			return v.applySeenPostingAction(msg), true
		}
		if msg.boxID != v.currentBoxID() || (msg.sourceKind != "" && msg.sourceKind != v.currentSourceKind()) {
			return nil, true
		}
		if msg.err != nil {
			return func() tea.Msg { return errMsg{msg.err} }, true
		}
		done := notify(msg.action)
		returnToCurrentImbox := msg.returnToImbox && !v.searchActive && v.showsImbox()
		if msg.returnToImbox && !returnToCurrentImbox {
			return tea.Batch(done, v.returnToImbox()), true
		}
		if returnToCurrentImbox {
			v.restoreThreadReturnPlace(msg.postingID)
		}
		idx := v.postingIndex(msg.postingID)
		if idx >= 0 {
			switch msg.effect {
			case postingActionNone:
			case postingActionRemove:
				v.removePostingAt(idx)
			case postingActionSeen:
				v.postingList.markSeen(idx)
			case postingActionUnseen:
				v.postingList.markUnseen(idx)
			case postingActionIgnore:
				v.postingList.postings[idx].Muted = true
			case postingActionStopIgnoring:
				v.postingList.postings[idx].Muted = false
			}
		}
		if returnToCurrentImbox {
			v.ExitThread()
			v.saveCurrentListState()
			return tea.Batch(done, v.loadMorePostingsAfterNavigation(), v.scheduleVisiblePrefetch()), true
		}
		if v.requests.kind == mailRequestPostings {
			if source := v.currentSource(); source != nil {
				return tea.Batch(done, v.requestPostings(*source)), true
			}
		}
		// A thread leaving the list can uncover the bottom of it, so what is below comes up
		// to fill the gap rather than leaving a short list with more waiting behind it.
		return tea.Batch(done, v.loadMorePostings(), v.scheduleVisiblePrefetch()), true

	case postingsActionDoneMsg:
		v.finishMutation()
		if msg.boxID != v.currentBoxID() || msg.sourceKind != v.currentSourceKind() {
			return nil, true
		}
		if msg.err != nil {
			v.noteFailure("Could not update selected threads", msg.err)
			return nil, true
		}
		switch msg.effect {
		case postingActionNone:
		case postingActionRemove:
			v.postingList.removeIDs(msg.postingIDs)
		case postingActionSeen:
			v.postingList.markSeenIDs(msg.postingIDs)
		case postingActionUnseen:
			v.postingList.markUnseenIDs(msg.postingIDs)
		case postingActionIgnore:
			v.postingList.setMutedIDs(msg.postingIDs, true)
		case postingActionStopIgnoring:
			v.postingList.setMutedIDs(msg.postingIDs, false)
		}
		v.postingList.clearSelected()
		v.notice = fmt.Sprintf("%d selected %s %s", len(msg.postingIDs), tuiThreadNoun(len(msg.postingIDs)), msg.action)
		return tea.Batch(v.loadMorePostings(), v.scheduleVisiblePrefetch()), true

	case postingsSeenMsg:
		v.finishMutation()
		if msg.boxID != v.currentBoxID() || msg.sourceKind != v.currentSourceKind() {
			return nil, true
		}
		if msg.err != nil {
			v.noteFailure("Could not mark selected threads as seen", msg.err)
			return nil, true
		}
		v.postingList.markSeenIDs(msg.postingIDs)
		v.postingList.clearSelected()
		v.notice = fmt.Sprintf("%d selected %s marked as seen", len(msg.postingIDs), tuiThreadNoun(len(msg.postingIDs)))
		return tea.Batch(v.loadMorePostings(), v.scheduleVisiblePrefetch()), true

	case postingSeenMsg:
		v.finishMutation()
		var unseenCmd tea.Cmd
		if _, opening := v.openingSeen[msg.postingID]; opening {
			delete(v.openingSeen, msg.postingID)
			if request, pending := v.pendingUnseen[msg.postingID]; pending {
				delete(v.pendingUnseen, msg.postingID)
				unseenCmd = v.markPostingUnseen(request)
			}
		}
		if msg.err != nil {
			if v.openedThreadReturnPlace.openedPostingID == msg.postingID {
				v.openedThreadReturnPlace.afterAutomaticSeen = false
			}
			v.noteFailure("Could not mark thread as seen", msg.err)
			return unseenCmd, true
		}
		if msg.boxID == v.currentBoxID() && msg.sourceKind == v.currentSourceKind() {
			if idx := v.postingIndex(msg.postingID); idx >= 0 {
				v.postingList.markSeen(idx)
			}
		}
		return tea.Batch(unseenCmd, v.scheduleVisiblePrefetch()), true

	case postingUnseenMsg:
		v.finishMutation()
		if msg.err != nil {
			return func() tea.Msg { return errMsg{msg.err} }, true
		}
		if msg.boxID != v.currentBoxID() || msg.sourceKind != v.currentSourceKind() {
			return nil, true
		}
		v.restoreUnseenReturnPlace(msg.postingID)
		return v.returnToImbox(), true

	case folderCreatedMsg:
		if msg.mutation {
			v.finishMutation()
		}
		picker := modalOf[*folderPicker](v)
		active := picker != nil && picker == msg.picker
		if msg.createErr != nil {
			if active {
				picker.creationFailed(msg.createErr)
			} else {
				v.noteFailure("Could not create label", msg.createErr)
			}
			return nil, true
		}
		if msg.discoveryErr != nil {
			if active {
				picker.discoveryFailed(msg.discoveryErr)
			}
			v.notice = terminal.SanitizeLine(errorNotice("Label created; could not refresh labels", msg.discoveryErr))
			return nil, true
		}
		created, err := newlyCreatedFolder(msg.folders, msg.knownIDs, msg.name)
		if err != nil {
			if active {
				picker.discoveryFailed(err)
			}
			v.notice = terminal.SanitizeLine(errorNotice("Label created; could not refresh labels", err))
			return nil, true
		}
		v.replaceFolderSources(msg.folders)
		if msg.sourceID == v.currentBoxID() && msg.sourceKind == v.currentSourceKind() {
			v.applyFolderChange(folderChange{kind: folderChangeAdd, folder: created, name: created.Name, postingIDs: msg.postingIDs})
		}
		if active {
			picker.reconciled(v.boxes, created)
		}
		v.notice = "Created label " + terminal.SanitizeLine(created.Name)
		return v.scheduleVisiblePrefetch(), true

	case folderChangesDoneMsg:
		v.finishMutation()
		if msg.sourceID != v.currentBoxID() || msg.sourceKind != v.currentSourceKind() {
			return nil, true
		}
		succeeded := 0
		var failed []string
		var firstErr error
		for _, result := range msg.results {
			if result.err != nil {
				failed = append(failed, terminal.SanitizeLine(result.change.name))
				if firstErr == nil {
					firstErr = result.err
				}
				continue
			}
			succeeded++
			v.applyFolderChange(result.change)
		}
		switch {
		case succeeded == 0 && firstErr != nil:
			v.noteFailure("Could not update labels", firstErr)
		case len(failed) > 0:
			v.notice = truncateToWidth(fmt.Sprintf("Labels partly updated for %d %s · failed: %s", msg.targets, tuiThreadNoun(msg.targets), strings.Join(failed, ", ")), max(v.vc.width-2, 40))
		default:
			v.notice = fmt.Sprintf("Labels updated for %d %s", msg.targets, tuiThreadNoun(msg.targets))
		}
		if succeeded > 0 && v.currentSourceKind() == mail.KindFolder {
			if source := v.currentSource(); source != nil {
				return v.requestPostings(*source), true
			}
		}
		return v.scheduleVisiblePrefetch(), true

	case collectionActionDoneMsg:
		v.finishMutation()
		if msg.seen {
			if !v.seenActive {
				return nil, true
			}
			if msg.err != nil {
				v.notice = terminal.SanitizeLine(errorNotice("Could not update collections", msg.err))
				return nil, true
			}
			if index := postingIndexIn(v.seenList.postings, msg.postingID); index >= 0 {
				updatePostingCollection(&v.seenList, index, msg.collection, msg.added)
			}
			return notify(msg.action), true
		}
		if msg.sourceID != v.currentBoxID() || msg.sourceKind != v.currentSourceKind() {
			return nil, true
		}
		if msg.err != nil {
			v.notice = terminal.SanitizeLine(errorNotice("Could not update collections", msg.err))
			return nil, true
		}
		done := notify(msg.action)
		if index := v.postingIndex(msg.postingID); index >= 0 {
			updatePostingCollection(&v.postingList, index, msg.collection, msg.added)
			if !msg.added && msg.sourceKind == mail.KindCollection && msg.collection.ID == msg.sourceID {
				v.removePostingAt(index)
			}
		}
		if msg.sourceKind == mail.KindCollection && msg.collection.ID == msg.sourceID {
			if source := v.currentSource(); source != nil {
				return tea.Batch(done, v.requestPostings(*source)), true
			}
		}
		return tea.Batch(done, v.scheduleVisiblePrefetch()), true
	}

	// Cursor blinks and other component messages go to the open modal. A form owns
	// the message while it is open, whether or not it yields a cmd; a picker has no
	// use for one and leaves it to whatever is on screen behind it.
	if v.modal != nil {
		if cmd, taken := v.modal.handleMsg(msg); taken {
			return cmd, true
		}
	}

	// Pass through to viewport if in thread
	if v.inThread {
		var cmd tea.Cmd
		v.topicViewport, cmd = v.topicViewport.Update(msg)
		return cmd, cmd != nil
	}

	return nil, false
}

func (v *mailView) View() string {
	if v.modal != nil {
		return v.modal.draw(v)
	}
	if v.inThread {
		v.fitThreadViewport()
		var lines []string
		for _, notice := range v.threadNotices() {
			lines = append(lines, v.vc.styles.title.Render(notice))
		}
		return strings.Join(append(lines, v.topicViewport.View()), "\n")
	}
	return v.listScreenView()
}

// listScreenView keeps the list beneath a one-line prompt. Search results use their own
// list, while an ordinary source includes the notices and Screener invitation above it.
func (v *mailView) listScreenView() string {
	if v.searchActive {
		header := ""
		if v.notice != "" {
			header = v.vc.styles.title.Render(v.notice) + "\n"
		}
		v.searchList.setSize(v.vc.width, max(v.vc.height-strings.Count(header, "\n"), 1))
		return header + v.searchList.view()
	}
	if v.bundleActive {
		view := v.bundleList.view()
		if len(v.bundleList.postings) == 0 {
			// A contact with no threads is HEY's own empty case; an unseen list
			// answering none means the bundle was read since its row was drawn.
			if v.bundleContactID != 0 {
				view = styleMuted.Render("  No emails with this contact.")
			} else {
				view = styleMuted.Render("  Nothing unseen here any more — reload the box to catch it up.")
			}
		}
		if v.notice != "" {
			return v.vc.styles.title.Render(v.notice) + "\n" + view
		}
		return view
	}
	if v.seenActive {
		view := v.seenList.view()
		if len(v.seenList.postings) == 0 && !v.requests.loading {
			view = styleMuted.Render("  Nothing has been seen yet.")
		}
		if v.notice != "" {
			return v.vc.styles.title.Render(v.notice) + "\n" + view
		}
		return view
	}
	return v.listView()
}

// listView is the posting list and whatever stands above it, which is what an overlay
// modal draws itself over. The standing header uses rows from the list rather than pushing
// its bottom — and possibly the cursor — underneath the footer.
func (v *mailView) listView() string {
	header := v.listHeader()
	v.postingList.setSize(v.vc.width, max(v.vc.height-strings.Count(header, "\n"), 1))
	return header + v.postingList.view()
}

// openModal puts a form or a picker over the list, sized to the screen it opens on.
func (v *mailView) openModal(open modal) {
	v.stopVisiblePrefetch()
	v.modal = open
	open.resize(v.vc.width, v.vc.height)
}

// listHeader carries the one-shot notice and The Screener's standing invitation above
// the posting list. Connection status belongs to the app header, where every section
// can see it.
func (v *mailView) listHeader() string {
	var lines []string
	if v.notice != "" {
		lines = append(lines, v.vc.styles.title.Render(v.notice))
	}
	if v.liveUpdatesOver && v.currentSourceKind() == mail.KindBox {
		message := "Not live any more"
		if key := v.vc.keys.Primary(tuikeymap.ActionMailListReload); key != "" {
			message += " — press " + key + " to reload"
		}
		lines = append(lines, v.vc.styles.title.Render(message))
	}
	if hint := v.screenerHint(); hint != "" {
		lines = append(lines, centerText(v.vc.styles.pill.Render(hint), v.vc.width), "")
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

func (v *mailView) screenerHint() string {
	if v.screenerCount <= 0 {
		return ""
	}
	hint := fmt.Sprintf("Screen %d %s", v.screenerCount, firstTimeSenderNoun(v.screenerCount))
	if key := v.vc.keys.Primary(tuikeymap.ActionMailScreener); key != "" {
		hint += " · " + key
	}
	return hint
}

func firstTimeSenderNoun(count int) string {
	if count == 1 {
		return "first-time sender"
	}
	return "first-time senders"
}

func (v *mailView) updateSourceDiscoveryNotice() {
	switch {
	case v.folderDiscoveryErr != "" && v.collectionDiscoveryErr != "":
		v.notice = "Could not load labels or collections" + v.sourceDiscoveryRetryHint(
			tuikeymap.ActionMailListLabels,
			tuikeymap.ActionMailListCollections,
		)
	case v.folderDiscoveryErr != "":
		v.notice = "Could not load labels" + v.sourceDiscoveryRetryHint(tuikeymap.ActionMailListLabels)
	case v.collectionDiscoveryErr != "":
		v.notice = "Could not load collections" + v.sourceDiscoveryRetryHint(tuikeymap.ActionMailListCollections)
	case v.notice == "Retrying labels…" || v.notice == "Retrying collections…":
		v.notice = ""
	}
}

func (v *mailView) sourceDiscoveryRetryHint(actions ...string) string {
	keys := make([]string, 0, len(actions))
	for _, action := range actions {
		if key := v.vc.keys.Primary(action); key != "" {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return ""
	}
	return " — press " + strings.Join(keys, " or ") + " to retry"
}

// CapturingInput reports whether a form or picker is open and wants every key.
func (v *mailView) CapturingInput() bool {
	return v.modal != nil || v.jump.active
}

func (v *mailView) AccountSwitchBlocked() bool {
	return v.pendingMutations > 0
}

func (v *mailView) HelpBindings() []helpBinding {
	if v.modal != nil {
		return v.modal.helpBindings(v)
	}
	if v.jump.active {
		return []helpBinding{{"esc", "cancel jump"}}
	}
	if v.inThread {
		actions := []string{
			tuikeymap.ActionMailReaderReply,
			tuikeymap.ActionMailReaderForward,
		}
		if !v.showsSent() {
			actions = append(actions,
				tuikeymap.ActionMailReaderLabels,
				tuikeymap.ActionMailReaderSetAside,
				tuikeymap.ActionMailReaderPaperTrail,
				tuikeymap.ActionMailReaderMarkUnseen,
			)
		}
		actions = append(actions,
			tuikeymap.ActionMailReaderInfo,
			tuikeymap.ActionMailReaderPageDown,
			tuikeymap.ActionMailReaderPageUp,
			tuikeymap.ActionMailReaderHalfPageDown,
			tuikeymap.ActionMailReaderHalfPageUp,
			tuikeymap.ActionMailReaderGotoTop,
			tuikeymap.ActionMailReaderGotoBottom,
			tuikeymap.ActionMailReaderSearch,
			tuikeymap.ActionMailReaderSearchNext,
			tuikeymap.ActionMailReaderSearchPrevious,
			tuikeymap.ActionMailReaderLeft,
			tuikeymap.ActionMailReaderRight,
		)
		if len(v.attachments) > 0 {
			actions = append(actions,
				tuikeymap.ActionMailReaderPreviousAttachment,
				tuikeymap.ActionMailReaderNextAttachment,
				tuikeymap.ActionMailReaderSaveAttachment,
				tuikeymap.ActionMailReaderOpenAttachment,
			)
		}
		return modifiersLast(v.helpBindings(actions...))
	}
	if v.searchActive {
		return modifiersLast(v.helpBindings(
			tuikeymap.ActionMailListOpen,
			tuikeymap.ActionMailListInfo,
			tuikeymap.ActionMailListSearch,
			tuikeymap.ActionMailListPageDown,
			tuikeymap.ActionMailListPageUp,
			tuikeymap.ActionMailListHalfPageDown,
			tuikeymap.ActionMailListHalfPageUp,
			tuikeymap.ActionMailListGotoTop,
			tuikeymap.ActionMailListGotoLoadedBottom,
			tuikeymap.ActionMailListJump,
			tuikeymap.ActionMailListLimit,
			tuikeymap.ActionMailListClearLimit,
		))
	}
	if v.bundleActive {
		return v.helpBindings(tuikeymap.ActionMailListOpen, tuikeymap.ActionMailListInfo)
	}
	if v.showsSent() {
		actions := []string{
			tuikeymap.ActionMailListSearch,
			tuikeymap.ActionMailListPageDown,
			tuikeymap.ActionMailListPageUp,
			tuikeymap.ActionMailListHalfPageDown,
			tuikeymap.ActionMailListHalfPageUp,
			tuikeymap.ActionMailListGotoTop,
			tuikeymap.ActionMailListGotoLoadedBottom,
			tuikeymap.ActionMailListJump,
			tuikeymap.ActionMailListLimit,
			tuikeymap.ActionMailListClearLimit,
			tuikeymap.ActionMailListOpen,
			tuikeymap.ActionMailListInfo,
			tuikeymap.ActionMailListReply,
			tuikeymap.ActionMailListForward,
			tuikeymap.ActionMailListReload,
			tuikeymap.ActionMailScreener,
			tuikeymap.ActionMailListCompose,
		}
		if v.imboxSource() != nil {
			actions = append(actions, tuikeymap.ActionMailPreviouslySeen)
		}
		return modifiersLast(v.helpBindings(actions...))
	}
	list := &v.postingList
	if v.seenActive {
		list = &v.seenList
	}
	ignoreAction := tuikeymap.ActionMailListIgnore
	if selected := list.selectedPosting(); selected != nil && selected.Muted {
		ignoreAction = tuikeymap.ActionMailListUnignore
	}
	actions := []string{
		tuikeymap.ActionMailListOpen,
		tuikeymap.ActionMailListInfo,
		tuikeymap.ActionMailListSelect,
		tuikeymap.ActionMailListBulkReply,
		tuikeymap.ActionMailListReply,
		tuikeymap.ActionMailListForward,
		tuikeymap.ActionMailListMove,
		tuikeymap.ActionMailListLabels,
		tuikeymap.ActionMailListCollections,
		tuikeymap.ActionMailListSeen,
		tuikeymap.ActionMailListUnseen,
		tuikeymap.ActionMailListImbox,
		tuikeymap.ActionMailListReplyLater,
		tuikeymap.ActionMailListSetAside,
		tuikeymap.ActionMailListFeed,
		tuikeymap.ActionMailListPaperTrail,
		tuikeymap.ActionMailListTrash,
		tuikeymap.ActionMailListSpam,
		ignoreAction,
		tuikeymap.ActionMailListReload,
	}
	if !v.seenActive {
		actions = append([]string{
			tuikeymap.ActionMailListSearch,
			tuikeymap.ActionMailListPageDown,
			tuikeymap.ActionMailListPageUp,
			tuikeymap.ActionMailListHalfPageDown,
			tuikeymap.ActionMailListHalfPageUp,
			tuikeymap.ActionMailListGotoTop,
			tuikeymap.ActionMailListGotoLoadedBottom,
			tuikeymap.ActionMailListJump,
			tuikeymap.ActionMailListLimit,
			tuikeymap.ActionMailListClearLimit,
			tuikeymap.ActionMailScreener,
			tuikeymap.ActionMailListCompose,
		}, actions...)
	}
	if !v.seenActive && v.imboxSource() != nil {
		actions = append(actions, tuikeymap.ActionMailPreviouslySeen)
	}
	if !v.seenActive && v.postingList.cover != coverNone {
		actions = append(actions, tuikeymap.ActionMailListPeekCover)
	}
	if v.showsImbox() {
		actions = append(actions, tuikeymap.ActionMailListCoverArt)
	}
	if v.lastBulkReplyID != 0 {
		actions = append(actions, tuikeymap.ActionMailListUndo)
	}
	if v.showsImbox() && v.postingList.limit.active() {
		actions = append(actions, tuikeymap.ActionMailListSelectAll)
	}
	bindingDesc := map[string]string{
		tuikeymap.ActionMailListLabels:      "labels",
		tuikeymap.ActionMailListCollections: "collections",
		tuikeymap.ActionMailListPeekCover:   "peek under cover",
	}
	if v.folderDiscoveryErr != "" {
		bindingDesc[tuikeymap.ActionMailListLabels] = "retry labels"
	}
	if v.collectionDiscoveryErr != "" {
		bindingDesc[tuikeymap.ActionMailListCollections] = "retry collections"
	}
	if v.postingList.coverPeeked {
		bindingDesc[tuikeymap.ActionMailListPeekCover] = "cover"
	}
	if v.postingList.allVisibleSelected() {
		bindingDesc[tuikeymap.ActionMailListSelectAll] = "clear selection"
	}
	return modifiersLast(v.helpBindingsWith(bindingDesc, actions...))
}

func (v *mailView) helpBindings(actions ...string) []helpBinding {
	return v.helpBindingsWith(nil, actions...)
}

func (v *mailView) helpBindingsWith(desc map[string]string, actions ...string) []helpBinding {
	bindings := make([]helpBinding, 0, len(actions))
	for _, action := range actions {
		if keys := v.vc.keys.Label(action); keys != "" {
			bindingDesc := desc[action]
			if bindingDesc == "" {
				bindingDesc = tuikeymap.Description(action)
			}
			bindings = append(bindings, helpBinding{key: keys, desc: bindingDesc})
		}
	}
	return bindings
}

func (v *mailView) SubnavItems() ([]navItem, int, string, bool) {
	if v.searchActive || v.searchOpen() {
		label := "Search"
		if v.searchQuery != "" {
			label = "Search: " + v.searchQuery
		}
		if v.searchLoadingMore {
			label += " · loading more…"
		}
		return nil, 0, label, true
	}
	if v.bundleActive {
		label := v.bundleTitle
		if v.bundleLoadingMore {
			label += " · loading more…"
		}
		return nil, 0, label, true
	}
	// The seen screen keeps the box row — its threads are the Imbox's, the number keys
	// still work, and esc lands on the tab that stays highlighted — under its own label.
	label := "Mail"
	if v.seenActive {
		label = "Previously Seen"
		if v.seenLoadingMore {
			label += " · loading more…"
		}
	} else if v.boxIndex >= 0 && v.boxIndex < len(v.boxes) {
		label = terminal.SanitizeLine(v.boxes[v.boxIndex].Name)
		if v.postingPaging.loading {
			label += " · loading more…"
		}
	}

	// Labels and Collections each use one tab whose modal chooses the source.
	tabIndexes := v.tabBoxIndexes()
	boxes := make([]mail.Source, len(tabIndexes))
	selected := 0
	for i, boxIndex := range tabIndexes {
		boxes[i] = v.boxes[boxIndex]
		if boxIndex == v.boxIndex {
			selected = i
		}
	}
	items := boxNavItems(boxes, v.vc.keys)
	// The screen is the Imbox's, so its tab arrives with the boxes rather than
	// standing alone while they load.
	if v.imboxSource() != nil {
		items = append(items, navItem{shortcut: v.vc.keys.Primary(tuikeymap.ActionMailPreviouslySeen), label: "Previously Seen"})
		if v.seenActive {
			selected = len(items) - 1
		}
	}
	if v.hasLabels() {
		items = append(items, navItem{shortcut: v.vc.keys.Primary(tuikeymap.ActionMailLabels), label: "Labels"})
		if v.currentSourceKind() == mail.KindFolder {
			selected = len(items) - 1
		}
	}
	if v.hasCollections() {
		items = append(items, navItem{shortcut: v.vc.keys.Primary(tuikeymap.ActionMailCollections), label: "Collections"})
		if v.currentSourceKind() == mail.KindCollection {
			selected = len(items) - 1
		}
	}
	return items, selected, label, true
}

// tabBoxIndexes returns the sources shown as their own tabs.
func (v *mailView) tabBoxIndexes() []int {
	indexes := make([]int, 0, len(v.boxes))
	for i, source := range v.boxes {
		if !isOrganizedMailSource(source.Kind) {
			indexes = append(indexes, i)
		}
	}
	return indexes
}

func (v *mailView) hasLabels() bool {
	return v.hasSourceKind(mail.KindFolder)
}

func (v *mailView) hasCollections() bool {
	return v.hasSourceKind(mail.KindCollection)
}

func (v *mailView) hasSourceKind(kind mail.Kind) bool {
	for _, source := range v.boxes {
		if source.Kind == kind {
			return true
		}
	}
	return false
}

// searchOpen reports whether the search form is up, which is what puts the subnav on
// the search rather than on a box.
func (v *mailView) searchOpen() bool {
	return modalOf[*mailSearchForm](v) != nil
}

func (v *mailView) openLabels() {
	v.openModal(newLabelPicker(v.boxes, v.boxIndex))
}

func (v *mailView) openCollections() {
	v.openModal(newCollectionNavPicker(v.boxes, v.boxIndex))
}

func (v *mailView) SubnavLeft() tea.Cmd {
	if v.searchActive || v.searchOpen() || v.bundleActive {
		return nil
	}
	tabIndexes := v.tabBoxIndexes()
	if v.seenActive {
		if len(tabIndexes) > 0 {
			return v.switchBox(tabIndexes[len(tabIndexes)-1])
		}
		return nil
	}
	switch v.currentSourceKind() {
	case mail.KindCollection:
		if v.hasLabels() {
			v.openLabels()
			return nil
		}
		return v.openPreviouslySeen()
	case mail.KindFolder:
		return v.openPreviouslySeen()
	case mail.KindBox, mail.KindSent:
		for i, boxIndex := range tabIndexes {
			if boxIndex == v.boxIndex && i > 0 {
				return v.switchBox(tabIndexes[i-1])
			}
		}
	}
	return nil
}

func (v *mailView) SubnavRight() tea.Cmd {
	if v.searchActive || v.searchOpen() || v.bundleActive {
		return nil
	}
	if v.seenActive {
		if v.hasLabels() {
			v.openLabels()
		} else if v.hasCollections() {
			v.openCollections()
		}
		return nil
	}
	switch v.currentSourceKind() {
	case mail.KindFolder:
		if v.hasCollections() {
			v.openCollections()
		} else {
			v.openLabels()
		}
		return nil
	case mail.KindCollection:
		v.openCollections()
		return nil
	case mail.KindBox, mail.KindSent:
		tabIndexes := v.tabBoxIndexes()
		for i, boxIndex := range tabIndexes {
			if boxIndex != v.boxIndex {
				continue
			}
			if i+1 < len(tabIndexes) {
				return v.switchBox(tabIndexes[i+1])
			}
			return v.openPreviouslySeen()
		}
	}
	return nil
}

func (v *mailView) HandleContentKey(msg tea.KeyPressMsg) (cmd tea.Cmd) {
	defer func() { cmd = tea.Batch(cmd, v.scheduleVisiblePrefetch()) }()
	if !v.inThread {
		v.cancelUnseenReturnRestore()
	}
	v.notice = ""
	v.jumpStatus = ""
	v.jumpStatusTarget = 0
	v.listInfo = listMessageInfo{}

	if v.jump.active {
		if msg.Key().Code == tea.KeyEscape {
			v.cancelJump()
		}
		return nil
	}

	// The open modal has every key. Escaping out of one and committing a choice in one
	// both end here, which is why a modal says it is finished rather than closing itself.
	if v.modal != nil {
		cmd, open := v.modal.handleKey(v, msg)
		if !open {
			v.modal = nil
		}
		return cmd
	}

	if v.inThread {
		v.readerInfo = readerMessageInfo{}
		switch v.vc.keys.Action(tuikeymap.ContextMailReader, msg.String()) {
		case tuikeymap.ActionMailReaderReply:
			if v.topicID != 0 {
				return v.loadReplyContext(v.topicID, v.topicName)
			}
		case tuikeymap.ActionMailReaderForward:
			if v.topicID != 0 {
				return v.loadForwardContext(v.topicID, v.topicName)
			}
		case tuikeymap.ActionMailReaderLabels:
			if !v.showsSent() {
				return v.startReaderFolderPicker()
			}
		case tuikeymap.ActionMailReaderSetAside:
			if !v.showsSent() {
				return v.moveOpenThreadToSetAside()
			}
		case tuikeymap.ActionMailReaderPaperTrail:
			if !v.showsSent() {
				return v.moveOpenThreadToPaperTrail()
			}
		case tuikeymap.ActionMailReaderMarkUnseen:
			if !v.showsSent() {
				return v.markOpenThreadUnseen()
			}
		case tuikeymap.ActionMailReaderInfo:
			return v.showReaderMessageInfo()
		case tuikeymap.ActionMailReaderPreviousAttachment:
			v.moveAttachmentCursor(-1)
		case tuikeymap.ActionMailReaderNextAttachment:
			v.moveAttachmentCursor(1)
		case tuikeymap.ActionMailReaderSaveAttachment:
			return v.saveSelectedAttachment()
		case tuikeymap.ActionMailReaderOpenAttachment:
			return v.openSelectedAttachment()
		case tuikeymap.ActionMailReaderLineDown:
			v.topicViewport.ScrollDown(1)
		case tuikeymap.ActionMailReaderLineUp:
			v.topicViewport.ScrollUp(1)
		case tuikeymap.ActionMailReaderPageDown:
			v.topicViewport.PageDown()
		case tuikeymap.ActionMailReaderPageUp:
			v.topicViewport.PageUp()
		case tuikeymap.ActionMailReaderHalfPageDown:
			v.topicViewport.HalfPageDown()
		case tuikeymap.ActionMailReaderHalfPageUp:
			v.topicViewport.HalfPageUp()
		case tuikeymap.ActionMailReaderGotoTop:
			v.topicViewport.GotoTop()
		case tuikeymap.ActionMailReaderGotoBottom:
			v.topicViewport.GotoBottom()
		case tuikeymap.ActionMailReaderSearch:
			form := newReaderSearchForm(v.readerQuery, v.vc.styles)
			v.modal = form
			return form.init()
		case tuikeymap.ActionMailReaderSearchNext:
			v.moveReaderMatch(1)
		case tuikeymap.ActionMailReaderSearchPrevious:
			v.moveReaderMatch(-1)
		case tuikeymap.ActionMailReaderLeft:
			v.topicViewport.ScrollLeft(1)
		case tuikeymap.ActionMailReaderRight:
			v.topicViewport.ScrollRight(1)
		}
		return nil
	}

	action := v.vc.keys.Action(tuikeymap.ContextMailList, msg.String())
	if action == tuikeymap.ActionMailListInfo {
		return v.showListMessageInfo()
	}
	if v.searchActive {
		switch action {
		case tuikeymap.ActionMailListPrevious:
			v.searchList.moveUp()
		case tuikeymap.ActionMailListNext:
			v.searchList.moveDown()
			return v.loadMoreSearchResultsAfterNavigation()
		case tuikeymap.ActionMailListPageDown:
			v.searchList.pageDown()
			return v.loadMoreSearchResultsAfterNavigation()
		case tuikeymap.ActionMailListPageUp:
			v.searchList.pageUp()
		case tuikeymap.ActionMailListHalfPageDown:
			v.searchList.halfPageDown()
			return v.loadMoreSearchResultsAfterNavigation()
		case tuikeymap.ActionMailListHalfPageUp:
			v.searchList.halfPageUp()
		case tuikeymap.ActionMailListGotoTop:
			v.searchList.moveToTop()
		case tuikeymap.ActionMailListGotoLoadedBottom:
			v.searchList.moveToBottom()
			return v.loadLoadedBottomPage(true)
		case tuikeymap.ActionMailListJump:
			return v.openListJump()
		case tuikeymap.ActionMailListLimit:
			return v.openListLimit()
		case tuikeymap.ActionMailListClearLimit:
			v.setCurrentLimit(listLimit{})
		case tuikeymap.ActionMailListOpen:
			return v.openSelected()
		case tuikeymap.ActionMailListSearch:
			return v.startSearch()
		}
		return nil
	}

	if v.bundleActive {
		switch action {
		case tuikeymap.ActionMailListPrevious:
			v.bundleList.moveUp()
		case tuikeymap.ActionMailListNext:
			v.bundleList.moveDown()
			return v.loadMoreBundlePostings()
		case tuikeymap.ActionMailListOpen:
			return v.openSelected()
		}
		return nil
	}

	if v.seenActive {
		switch action {
		case tuikeymap.ActionMailListPrevious:
			v.seenList.moveUp()
		case tuikeymap.ActionMailListNext:
			v.seenList.moveDown()
			return v.loadMoreSeenPostings()
		case tuikeymap.ActionMailListOpen:
			return v.openSelected()
		case tuikeymap.ActionMailListSelect:
			v.seenList.toggleSelected()
		case tuikeymap.ActionMailListBulkReply:
			return v.startBulkReply()
		case tuikeymap.ActionMailListUndo:
			return v.undoBulkReply()
		case tuikeymap.ActionMailListMove:
			v.startMove()
		case tuikeymap.ActionMailListLabels:
			return v.startFolderPicker()
		case tuikeymap.ActionMailListCollections:
			return v.startCollectionPicker()
		default:
			return v.handlePostingAction(action)
		}
		return nil
	}

	if v.showsSent() {
		switch action {
		case tuikeymap.ActionMailListPrevious:
			v.postingList.moveUp()
		case tuikeymap.ActionMailListNext:
			v.postingList.moveDown()
			return v.loadMorePostingsAfterNavigation()
		case tuikeymap.ActionMailListPageDown:
			v.postingList.pageDown()
			return v.loadMorePostingsAfterNavigation()
		case tuikeymap.ActionMailListPageUp:
			v.postingList.pageUp()
		case tuikeymap.ActionMailListHalfPageDown:
			v.postingList.halfPageDown()
			return v.loadMorePostingsAfterNavigation()
		case tuikeymap.ActionMailListHalfPageUp:
			v.postingList.halfPageUp()
		case tuikeymap.ActionMailListGotoTop:
			v.postingList.moveToTop()
		case tuikeymap.ActionMailListGotoLoadedBottom:
			v.postingList.moveToBottom()
			return v.loadLoadedBottomPage(false)
		case tuikeymap.ActionMailListJump:
			return v.openListJump()
		case tuikeymap.ActionMailListLimit:
			return v.openListLimit()
		case tuikeymap.ActionMailListClearLimit:
			v.setCurrentLimit(listLimit{})
		case tuikeymap.ActionMailListOpen:
			return v.openSelected()
		case tuikeymap.ActionMailListSearch:
			return v.startSearch()
		case tuikeymap.ActionMailListCompose:
			return v.startCompose()
		case tuikeymap.ActionMailListReply, tuikeymap.ActionMailListForward:
			return v.handlePostingAction(action)
		case tuikeymap.ActionMailListReload:
			return v.reloadPostings()
		}
		return nil
	}

	switch action {
	case tuikeymap.ActionMailListPrevious:
		v.postingList.moveUp()
	case tuikeymap.ActionMailListNext:
		v.postingList.moveDown()
		return v.loadMorePostingsAfterNavigation()
	case tuikeymap.ActionMailListPageDown:
		v.postingList.pageDown()
		return v.loadMorePostingsAfterNavigation()
	case tuikeymap.ActionMailListPageUp:
		v.postingList.pageUp()
	case tuikeymap.ActionMailListHalfPageDown:
		v.postingList.halfPageDown()
		return v.loadMorePostingsAfterNavigation()
	case tuikeymap.ActionMailListHalfPageUp:
		v.postingList.halfPageUp()
	case tuikeymap.ActionMailListGotoTop:
		v.postingList.moveToTop()
	case tuikeymap.ActionMailListGotoLoadedBottom:
		v.postingList.moveToBottom()
		return v.loadLoadedBottomPage(false)
	case tuikeymap.ActionMailListJump:
		return v.openListJump()
	case tuikeymap.ActionMailListLimit:
		return v.openListLimit()
	case tuikeymap.ActionMailListClearLimit:
		v.setCurrentLimit(listLimit{})
	case tuikeymap.ActionMailListOpen:
		return v.openSelected()
	case tuikeymap.ActionMailListSearch:
		return v.startSearch()
	case tuikeymap.ActionMailListCompose:
		return v.startCompose()
	case tuikeymap.ActionMailListSelect:
		v.postingList.toggleSelected()
	case tuikeymap.ActionMailListSelectAll:
		if v.showsImbox() && v.postingList.limit.active() {
			v.postingList.toggleAllVisible()
		}
	case tuikeymap.ActionMailListBulkReply:
		return v.startBulkReply()
	case tuikeymap.ActionMailListUndo:
		return v.undoBulkReply()
	case tuikeymap.ActionMailListMove:
		v.startMove()
	case tuikeymap.ActionMailListLabels:
		return v.startFolderPicker()
	case tuikeymap.ActionMailListCollections:
		return v.startCollectionPicker()
	case tuikeymap.ActionMailListPeekCover:
		if v.postingList.coverSearching {
			v.notice = "Still finding Previously Seen…"
			break
		}
		v.cancelCoverDiscovery()
		v.postingList.toggleCoverPeek()
	case tuikeymap.ActionMailListCoverArt:
		v.startCoverPicker()
	case tuikeymap.ActionMailListReload:
		return v.reloadPostings()
	default:
		return v.handlePostingAction(action)
	}
	return nil
}

func (v *mailView) CommandLine() string {
	if form := modalOf[*listJumpForm](v); form != nil {
		return form.statusLine(v.vc.width, v.liveRefreshDue)
	}
	if form := modalOf[*listLimitForm](v); form != nil {
		return form.commandLine(v.vc.width, v.liveRefreshDue)
	}
	if v.jump.active {
		return v.Status()
	}
	return ""
}

func (v *mailView) Status() string {
	if v.inThread {
		if v.topicContent == "" {
			return ""
		}
		if v.readerInfo.entryID != 0 {
			return truncateToWidth(v.readerMessageInfoStatus(), max(v.vc.width, 1))
		}
		position := "Top"
		if v.topicViewport.AtBottom() {
			position = "Bot"
		} else if !v.topicViewport.AtTop() {
			position = fmt.Sprintf("%d%%", int(v.topicViewport.ScrollPercent()*100))
		}
		if v.readerQuery != "" {
			current := 0
			if len(v.readerMatches) > 0 {
				current = v.readerMatchIndex + 1
			}
			position += fmt.Sprintf(" · match %d/%d · search: %s", current, len(v.readerMatches), terminal.SanitizeLine(v.readerQuery))
		}
		return truncateToWidth(position, max(v.vc.width, 1))
	}

	list := &v.postingList
	loadingMore := v.postingPaging.loading
	if v.searchActive {
		list = &v.searchList
		loadingMore = v.searchLoadingMore
	} else if v.currentSource() == nil {
		return ""
	}
	if v.listInfo.postingID != 0 {
		return truncateToWidth(v.listMessageInfoStatus(), max(v.vc.width, 1))
	}
	current := 0
	if list.selectedPosting() != nil {
		current = list.cursor + 1
	}
	status := fmt.Sprintf("%d/%d", current, list.visibleCount())
	if v.jump.active {
		status = fmt.Sprintf("%d/%d · loading jump…", list.visibleCount(), v.jump.target)
	} else if v.pendingUnseenReturnPlace.openedPostingID != 0 {
		status += " · restoring place…"
	} else if v.moreReason == moreRequestCoverDiscovery {
		status += " · finding Previously Seen…"
	} else if loadingMore {
		status += " · loading more…"
	}
	if v.prefetch.active {
		status += " · prefetching…"
	}
	if v.jumpStatus != "" {
		if v.jumpStatusTarget > 0 {
			status = fmt.Sprintf("%d/%d", list.visibleCount(), v.jumpStatusTarget)
		}
		status += " · " + v.jumpStatus
	}
	if selected := list.selectedCount(); selected > 0 {
		status += fmt.Sprintf(" · %d selected", selected)
	}
	if list.limit.active() {
		query := terminal.SanitizeLine(strings.TrimSpace(list.limit.query))
		status += fmt.Sprintf(" · limit %s: %s · %d loaded", list.limit.field, query, len(list.postings))
	}
	if (v.jump.active || v.listJumpOpen() || v.listLimitOpen()) && v.liveRefreshDue {
		status += " · updates waiting"
	}
	return truncateToWidth(status, max(v.vc.width, 1))
}

func (v *mailView) InThread() bool {
	return v.inThread || v.searchActive || v.bundleActive || v.seenActive
}

func (v *mailView) ExitDetail(back bool) {
	if back && (v.searchActive || v.bundleActive || v.seenActive) && !v.inThread && (v.requests.kind == mailRequestTopic || v.requests.kind == mailRequestSearch) {
		v.requests.cancel()
		v.clearSearch()
		v.clearBundle()
		v.clearSeen()
		return
	}
	v.ExitThread()
}

func (v *mailView) ExitThread() {
	if (v.searchActive || v.bundleActive || v.seenActive) && !v.inThread && (v.requests.kind == mailRequestTopic || v.requests.kind == mailRequestSearch) {
		v.openedThreadReturnPlace = threadReturnPlace{}
		v.requests.cancel()
		return
	}
	if v.inThread {
		place := v.openedThreadReturnPlace
		if place.openedPostingID == v.openThreadPostingID() && place.afterAutomaticSeen {
			v.restoreThreadReturnPlace(place.openedPostingID)
		} else {
			v.openedThreadReturnPlace = threadReturnPlace{}
		}
		v.inThread = false
		v.threadNotice = ""
		v.topicAccountID = 0
		v.readerInfo = readerMessageInfo{}
		v.modal = nil
		v.clearReaderSearch()
		v.requests.cancel()
		return
	}
	v.openedThreadReturnPlace = threadReturnPlace{}
	if v.bundleActive {
		v.clearBundle()
		v.requests.cancel()
		return
	}
	if v.seenActive {
		v.clearSeen()
		v.requests.cancel()
		return
	}
	v.clearSearch()
	v.requests.cancel()
}

func (v *mailView) clearSearch() {
	if v.searchActive {
		v.saveCurrentListState()
	}
	if v.jump.active && v.jump.search {
		v.cancelJump()
	}
	v.searchActive = false
	v.searchQuery = ""
	v.notice = ""
	v.searchNextPage = 0
	v.searchLoadingMore = false
	v.stopMoreSearchRequest()
	v.searchMoreID++
	v.searchList.setPostings(nil)
	v.modal = nil
}

func (v *mailView) clearBundle() {
	v.bundleActive = false
	v.bundlePostingID = 0
	v.bundleContactID = 0
	v.bundleTitle = ""
	v.bundleNextPage = ""
	v.bundleLoadingMore = false
	v.bundleMoreID++
	v.bundleList.setPostings(nil)
	v.notice = ""
	v.modal = nil
}

func (v *mailView) clearSeen() {
	v.seenActive = false
	v.seenNextPage = ""
	v.seenLoadingMore = false
	v.seenMoreID++
	v.seenList.setPostings(nil)
	v.notice = ""
	v.modal = nil
}

// applySeenPostingAction lands a thread action taken on the Previously Seen screen. A
// thread moved out of the Imbox, trashed, marked spam or marked unseen is not previously
// seen any more, so it leaves the screen, and what is below comes up to fill the gap.
func (v *mailView) applySeenPostingAction(msg postingActionDoneMsg) tea.Cmd {
	if !v.seenActive {
		return nil
	}
	if msg.err != nil {
		return func() tea.Msg { return errMsg{msg.err} }
	}
	if idx := postingIndexIn(v.seenList.postings, msg.postingID); idx >= 0 {
		switch msg.effect {
		case postingActionNone:
		case postingActionRemove, postingActionUnseen:
			v.seenList.removeAt(idx)
		case postingActionSeen:
			v.seenList.markSeen(idx)
		case postingActionIgnore:
			v.seenList.postings[idx].Muted = true
		case postingActionStopIgnoring:
			v.seenList.postings[idx].Muted = false
		}
	}
	return tea.Batch(notify(msg.action), v.loadMoreSeenPostings())
}

func (v *mailView) CancelPendingDetail() bool {
	if v.requests.kind != mailRequestTopic && v.requests.kind != mailRequestReply && v.requests.kind != mailRequestForward && v.requests.kind != mailRequestSearch && v.requests.kind != mailRequestBundle && v.requests.kind != mailRequestSeen && v.requests.kind != mailRequestBulkReply {
		return false
	}
	v.requests.cancel()
	return true
}

func (v *mailView) Loading() bool { return v.requests.loading }

// Restyle rebuilds the cached thread content and hands the new styles to any open
// form. The Kitty image placeholders in imageContent encode image IDs as colors, so
// they are reused as-is rather than recolored.
func (v *mailView) Restyle() {
	if v.inThread {
		offset := v.topicViewport.YOffset()
		v.rebuildTopicContent()
		v.topicViewport.SetYOffset(offset)
	}
	if v.modal != nil {
		v.modal.restyle(v.vc.styles)
	}
}

func (v *mailView) Resize(width, height int) {
	if v.modal != nil {
		v.modal.resize(width, height)
	}
	v.postingList.setSize(width, height)
	v.searchList.setSize(width, height)
	v.bundleList.setSize(width, height)
	v.seenList.setSize(width, height)
	v.topicViewport.SetWidth(width)
	v.contentHeight = height
	v.fitThreadViewport()
}

// threadNotices is what is shown above an open thread's viewport: the partial-read
// notice for as long as the thread is open, and the one-shot notice while it is up. Each
// is one row, truncated to the width, so the rows they take can be counted, and the
// thread itself keeps at least one: in a section too short for both, a notice gives
// way rather than pushing the viewport out.
func (v *mailView) threadNotices() []string {
	var notices []string
	for _, notice := range []string{v.threadNotice, v.notice} {
		if notice != "" {
			notices = append(notices, truncateToWidth(notice, max(v.vc.width, 4)))
		}
	}
	if room := max(v.contentHeight-1, 0); len(notices) > room {
		notices = notices[:room]
	}
	return notices
}

// fitThreadViewport gives the thread's viewport the rows its notices leave, so the
// section never draws more rows than it has. The one-shot notice comes and goes from
// dozens of sites, so the fit is also checked where the thread is drawn.
func (v *mailView) fitThreadViewport() {
	height := max(v.contentHeight-len(v.threadNotices()), 1)
	if v.topicViewport.Height() != height {
		v.topicViewport.SetHeight(height)
	}
}

// handleNavigationAction handles mail navigation actions (box shortcuts, labels and
// collections) while the mail section is on screen.
func (v *mailView) handleNavigationAction(action string) tea.Cmd {
	if v.CapturingInput() {
		return nil
	}
	switch action {
	case tuikeymap.ActionMailLabels:
		if v.hasLabels() {
			v.openLabels()
			return func() tea.Msg { return nil }
		}
	case tuikeymap.ActionMailCollections:
		if v.hasCollections() {
			v.openCollections()
			return func() tea.Msg { return nil }
		}
	case tuikeymap.ActionMailPreviouslySeen:
		return v.openPreviouslySeen()
	}
	return v.switchBox(boxForAction(action, v.boxes))
}

func (v *mailView) returnToImbox() tea.Cmd {
	v.saveCurrentListState()
	for index, source := range v.boxes {
		if source.BoxKind != hey.BoxKindImbox {
			continue
		}
		v.inThread = false
		v.clearSearch()
		v.requests.cancel()
		v.notice = ""
		v.boxIndex = index
		v.resetListForState(&v.postingList, sourceListStateKey(source))
		return v.requestPostings(source)
	}
	v.notice = "Could not find Imbox"
	return nil
}

func (v *mailView) switchBox(index int) tea.Cmd {
	if index < 0 || index >= len(v.boxes) {
		return nil
	}
	if index == v.boxIndex {
		// The box under the seen screen: its number or tab closes the screen the
		// way esc does, landing on the list that is already there.
		if v.seenActive {
			v.clearSeen()
			v.requests.cancel()
		}
		return nil
	}
	v.cancelUnseenReturnRestore()
	v.saveCurrentListState()
	v.inThread = false
	v.threadNotice = ""
	v.clearSearch()
	v.clearBundle()
	v.clearSeen()
	v.requests.cancel()
	v.notice = ""
	v.boxIndex = index
	v.resetListForState(&v.postingList, sourceListStateKey(v.boxes[index]))
	return v.requestPostings(v.boxes[index])
}

// openPreviouslySeen jumps to the Imbox's Previously Seen threads on their own screen,
// the web app's 9 shortcut. It opens over whichever source is on screen — the route is
// account-scoped, so nothing is asked of the current box — and esc returns there. The
// screen shows every seen thread flat, which is also the way to see what a covered
// Imbox hides.
func (v *mailView) openPreviouslySeen() tea.Cmd {
	if v.seenActive {
		return nil
	}
	v.inThread = false
	v.threadNotice = ""
	v.clearSearch()
	v.clearBundle()
	v.notice = ""
	// The screen opens before its first page answers, the way a box switch does: the
	// tab is selected there and then, so the ribbon reads on past it to Labels rather
	// than asking for the screen again.
	v.seenActive = true
	v.seenList.setPostings(nil)
	v.seenNextPage = ""
	v.seenLoadingMore = false
	v.seenMoreID++
	requestID, ctx := v.requests.begin(v.vc.ctx, mailRequestSeen)
	return v.fetchSeenPostings(ctx, requestID)
}

func (v *mailView) currentSource() *mail.Source {
	if v.boxIndex < 0 || v.boxIndex >= len(v.boxes) {
		return nil
	}
	return &v.boxes[v.boxIndex]
}

func (v *mailView) currentBoxID() int64 {
	if source := v.currentSource(); source != nil {
		return source.ID
	}
	return 0
}

// showsImbox reports whether the source on screen is the Imbox: the only box HEY splits
// New for You from Previously Seen in, and the only one it lets you cover. A source is
// asked what it is rather than what it is called — a label named "Imbox" is a label.
func (v *mailView) showsImbox() bool {
	source := v.currentSource()
	return source != nil && source.Coverable()
}

// showsSent reports whether the current list or open reader came from the Sent topic
// index. Sent rows have topic IDs but no posting IDs, so posting mutations stay hidden
// and inert there.
func (v *mailView) showsSent() bool {
	return v.currentSourceKind() == mail.KindSent
}

func (v *mailView) currentSourceKind() mail.Kind {
	if source := v.currentSource(); source != nil {
		return source.Kind
	}
	return ""
}

func (v *mailView) currentSourceIdentity() (int64, mail.Kind) {
	if source := v.currentSource(); source != nil {
		return source.ID, source.Kind
	}
	return 0, ""
}

func sourceIndex(sources []mail.Source, id int64, kind mail.Kind) int {
	for i, source := range sources {
		if source.ID == id && source.Kind == kind {
			return i
		}
	}
	return 0
}

func (v *mailView) applySources(sources []mail.Source) tea.Cmd {
	v.saveCurrentListState()
	currentID, currentKind := v.currentSourceIdentity()
	v.boxes = orderBoxes(sources)
	v.requests.loading = false
	if len(v.boxes) == 0 {
		return nil
	}
	v.boxIndex = sourceIndex(v.boxes, currentID, currentKind)
	v.resetListForState(&v.postingList, sourceListStateKey(v.boxes[v.boxIndex]))
	return v.requestPostings(v.boxes[v.boxIndex])
}

// requestSources reads the boxes, labels and collections. It is not the lane's read —
// there is nothing to cancel and nothing else it could be confused with — but it is the
// same spinner, so it turns the lane's light on and applySources turns it off again.
func (v *mailView) requestSources() tea.Cmd {
	v.sourceRequestID++
	v.requests.loading = true
	return v.fetchSources(v.sourceRequestID)
}

func (v *mailView) acceptsPostingsLoaded(msg postingsLoadedMsg) bool {
	return v.requests.accepts(newRequestResult(msg.requestID, msg.err)) &&
		msg.boxID == v.currentBoxID() &&
		(msg.sourceKind == "" || msg.sourceKind == v.currentSourceKind())
}

// requestPostings reads a source from its top page. Every list starts there and grows
// downwards from it, so a read the user asked for is also what puts the list back to the
// depth it opens at.
func (v *mailView) requestPostings(source mail.Source) tea.Cmd {
	v.stopVisiblePrefetch()
	v.saveCurrentListState()
	if v.jump.active {
		v.cancelJump()
	}
	v.stopMorePostingsRequest()
	v.finishCoverDiscovery()
	v.postingPaging.reset()
	v.moreRequestID++
	v.moreReason = moreRequestNone
	requestID, ctx := v.requests.begin(v.vc.ctx, mailRequestPostings)
	return v.fetchPostings(ctx, requestID, source, "")
}

// loadMorePostings reads the page below the one the reader has scrolled to, or the one
// below a list they can already see the end of. One page is asked for at a time, in its own
// lane and on the view's own context: the reader is still looking at what is there, so this
// must not cancel or be cancelled by the read they are waiting on.
func (v *mailView) loadMorePostings() tea.Cmd {
	return v.loadMorePostingsFrom(false)
}

func (v *mailView) loadMorePostingsAfterNavigation() tea.Cmd {
	return v.loadMorePostingsFrom(true)
}

func (v *mailView) loadMorePostingsFrom(cursorDriven bool) tea.Cmd {
	source := v.currentSource()
	if v.jump.active || source == nil || v.postingPaging.loading || !v.postingPaging.hasMore() {
		return nil
	}
	if v.listLimitOpen() && !cursorDriven {
		return nil
	}
	if v.postingList.limit.active() {
		if !cursorDriven || v.postingList.cursor < v.postingList.visibleCount()-loadMoreThreshold {
			return nil
		}
	} else if v.postingList.hasRowsBelow() && len(v.postingList.postings)-v.postingList.cursor > loadMoreThreshold {
		return nil
	}

	return v.loadOneMorePostings(moreRequestAutomatic)
}

// loadLoadedBottomPage adopts a page already on its way. Its response must stop after
// that page just as one G-started request does, rather than retaining the automatic
// reason and chaining another read when the list remains short.
func (v *mailView) loadLoadedBottomPage(search bool) tea.Cmd {
	if v.listLoadingMore(search) {
		if search {
			v.searchMoreReason = moreRequestLoadedBottom
		} else {
			v.moreReason = moreRequestLoadedBottom
		}
		return nil
	}
	if search {
		return v.loadOneMoreSearchResults(moreRequestLoadedBottom)
	}
	return v.loadOneMorePostings(moreRequestLoadedBottom)
}

func (v *mailView) needsCoverDiscovery() bool {
	return v.showsImbox() && v.cover != coverNone && !v.postingList.coverPeeked &&
		v.postingList.firstPreviouslySeen() < 0 && v.postingPaging.hasMore()
}

func (v *mailView) finishCoverDiscovery() {
	v.coverDiscoveryPages = 0
	v.postingList.coverSearching = false
	v.postingList.settleCover()
}

func (v *mailView) cancelCoverDiscovery() {
	v.finishCoverDiscovery()
	if v.moreReason != moreRequestCoverDiscovery {
		return
	}
	v.stopMorePostingsRequest()
	v.moreRequestID++
	v.moreReason = moreRequestNone
	v.postingPaging.loading = false
}

func (v *mailView) loadOneMorePostings(reason moreRequestReason) tea.Cmd {
	source := v.currentSource()
	if source == nil || v.postingPaging.loading || !v.postingPaging.hasMore() {
		return nil
	}
	v.postingPaging.loading = true
	v.moreRequestID++
	v.moreReason = reason
	ctx := v.vc.ctx
	if reason == moreRequestJump && v.jump.ctx != nil {
		ctx = v.jump.ctx
	}
	requestCtx, cancel := context.WithCancel(ctx)
	v.moreCancel = cancel
	return v.fetchMorePostings(requestCtx, v.moreRequestID, *source, v.postingPaging.nextPage)
}

func (v *mailView) stopMorePostingsRequest() {
	if v.moreCancel != nil {
		v.moreCancel()
		v.moreCancel = nil
	}
}

// reloadPostings reads the box on screen again, on the user's say-so.
func (v *mailView) reloadPostings() tea.Cmd {
	source := v.currentSource()
	if source == nil {
		return nil
	}
	return v.requestPostings(*source)
}

// boxChanged is the doorbell: something arrived in, left, or was changed in a box. Only
// the box on screen is worth re-reading, and one re-read is armed at a time — a delivery
// rings once per posting, and a catch-up after a reconnect rings for everything at once.
func (v *mailView) boxChanged(boxID int64) tea.Cmd {
	if v.liveRefreshDue || !v.showsBox(boxID) {
		return nil
	}
	v.liveRefreshDue = true
	return refreshMailLaterCmd(boxID, liveRefreshDelay)
}

// refreshBox re-reads the box, unless something is open over the list — a form, a picker,
// a write that hasn't landed. Then the change waits: it is the reader's place in the list
// that a re-read would disturb, and holding onto it costs a timer rather than the change.
func (v *mailView) refreshBox(boxID int64) tea.Cmd {
	v.liveRefreshDue = false
	if !v.showsBox(boxID) {
		return nil
	}
	if v.CapturingInput() || v.pendingMutations > 0 {
		v.liveRefreshDue = true
		return refreshMailLaterCmd(boxID, liveRetryDelay)
	}

	v.liveRequestID++
	return v.fetchBoxRefresh(v.vc.ctx, v.liveRequestID, *v.currentSource())
}

// showsBox reports whether the list on screen is that box's. Sent, labels and collections
// page through their own feeds, and a change that names no box stands for every actual
// box.
func (v *mailView) showsBox(boxID int64) bool {
	source := v.currentSource()
	if source == nil || source.Kind != mail.KindBox {
		return false
	}
	return boxID == AnyBoxChanged || boxID == source.ID
}

// screenerUpdatesUnavailable is said in the mail list because that is where The Screener
// announces itself — the count above the threads is what stops keeping up.
func (v *mailView) screenerUpdatesUnavailable(err error) {
	v.noteFailure("The Screener won't update live", err)
}

// screenerUpdatesStopped is said once rather than standing over the list: opening The
// Screener reads the count again anyway, and so does the next look at the labels.
func (v *mailView) screenerUpdatesStopped() {
	v.notice = "The Screener stopped updating live"
}

// noteFailure keeps the reason to a line, in the words the CLI would use for it.
// `hey watch` is where the whole of it is.
func (v *mailView) noteFailure(what string, err error) {
	v.notice = truncateToWidth(errorNotice(what, err), max(v.vc.width-2, 40))
}

func (v *mailView) startSearch() tea.Cmd {
	if v.requests.loading || len(v.boxes) == 0 {
		return nil
	}
	form := newMailSearchForm(v.searchQuery, v.vc.styles)
	v.openModal(form)
	return form.init()
}

// requestSearch runs a search from its first page. Results grow downwards from there, the
// same way a box does.
func (v *mailView) requestSearch(query string) tea.Cmd {
	v.stopVisiblePrefetch()
	v.saveCurrentListState()
	if v.jump.active {
		v.cancelJump()
	}
	v.stopMoreSearchRequest()
	v.searchNextPage = 0
	v.searchLoadingMore = false
	v.searchMoreID++
	v.searchMoreReason = moreRequestNone
	requestID, ctx := v.requests.begin(v.vc.ctx, mailRequestSearch)
	return v.fetchSearchResults(ctx, requestID, query, 1)
}

// loadMoreSearchResults reads the page of matches below the ones the reader has scrolled
// to, or below results they can already see the end of.
func (v *mailView) loadMoreSearchResults() tea.Cmd {
	return v.loadMoreSearchResultsFrom(false)
}

func (v *mailView) loadMoreSearchResultsAfterNavigation() tea.Cmd {
	return v.loadMoreSearchResultsFrom(true)
}

func (v *mailView) loadMoreSearchResultsFrom(cursorDriven bool) tea.Cmd {
	if v.jump.active || !v.searchActive || v.searchLoadingMore || v.searchNextPage == 0 {
		return nil
	}
	if v.listLimitOpen() && !cursorDriven {
		return nil
	}
	if v.searchList.limit.active() {
		if !cursorDriven || v.searchList.cursor < v.searchList.visibleCount()-loadMoreThreshold {
			return nil
		}
	} else if v.searchList.hasRowsBelow() && len(v.searchList.postings)-v.searchList.cursor > loadMoreThreshold {
		return nil
	}

	return v.loadOneMoreSearchResults(moreRequestAutomatic)
}

func (v *mailView) loadOneMoreSearchResults(reason moreRequestReason) tea.Cmd {
	if !v.searchActive || v.searchLoadingMore || v.searchNextPage == 0 {
		return nil
	}
	v.searchLoadingMore = true
	v.searchMoreID++
	v.searchMoreReason = reason
	ctx := v.vc.ctx
	if reason == moreRequestJump && v.jump.ctx != nil {
		ctx = v.jump.ctx
	}
	requestCtx, cancel := context.WithCancel(ctx)
	v.searchMoreCancel = cancel
	return v.fetchMoreSearchResults(requestCtx, v.searchMoreID, v.searchQuery, v.searchNextPage)
}

func (v *mailView) stopMoreSearchRequest() {
	if v.searchMoreCancel != nil {
		v.searchMoreCancel()
		v.searchMoreCancel = nil
	}
}

// requestBundle opens an unread bundle row: the unseen threads it groups, from their
// first page. They grow downwards from there, the same way a box does.
func (v *mailView) requestBundle(postingID int64) tea.Cmd {
	v.bundleNextPage = ""
	v.bundleLoadingMore = false
	v.bundleMoreID++
	requestID, ctx := v.requests.begin(v.vc.ctx, mailRequestBundle)
	return v.fetchBundle(ctx, requestID, v.currentBoxID(), postingID)
}

// requestContactThreads opens a read bundle row: every thread with its contact, from
// the first page, in the same list the unseen bundle uses.
func (v *mailView) requestContactThreads(contactID int64) tea.Cmd {
	v.bundleNextPage = ""
	v.bundleLoadingMore = false
	v.bundleMoreID++
	requestID, ctx := v.requests.begin(v.vc.ctx, mailRequestBundle)
	return v.fetchContactThreads(ctx, requestID, v.currentBoxID(), contactID)
}

// loadMoreBundlePostings reads the page of the bundle below the ones the reader has
// scrolled to, or below threads they can already see the end of.
func (v *mailView) loadMoreBundlePostings() tea.Cmd {
	if !v.bundleActive || v.bundleLoadingMore || v.bundleNextPage == "" {
		return nil
	}
	if v.bundleList.hasRowsBelow() && len(v.bundleList.postings)-v.bundleList.cursor > loadMoreThreshold {
		return nil
	}

	v.bundleLoadingMore = true
	v.bundleMoreID++
	if v.bundleContactID != 0 {
		return v.fetchMoreContactThreads(v.vc.ctx, v.bundleMoreID, v.bundleContactID, v.bundleNextPage)
	}
	return v.fetchMoreBundlePostings(v.vc.ctx, v.bundleMoreID, v.bundlePostingID, v.bundleNextPage)
}

// loadMoreSeenPostings reads the page of seen threads below the ones the reader has
// scrolled to, or below threads they can already see the end of.
func (v *mailView) loadMoreSeenPostings() tea.Cmd {
	if !v.seenActive || v.seenLoadingMore || v.seenNextPage == "" {
		return nil
	}
	if v.seenList.hasRowsBelow() && len(v.seenList.postings)-v.seenList.cursor > loadMoreThreshold {
		return nil
	}

	v.seenLoadingMore = true
	v.seenMoreID++
	return v.fetchMoreSeenPostings(v.vc.ctx, v.seenMoreID, v.seenNextPage)
}

func (v *mailView) requestThreadID(threadID messageThreadID) tea.Cmd {
	v.captureThreadReturnPlace(0)
	v.stopVisiblePrefetch()
	requestID, ctx := v.requests.begin(v.vc.ctx, mailRequestTopic)
	return v.fetchTopicEntry(ctx, requestID, 0, threadID.topicID, 0, threadID.entryID, "")
}

func (v *mailView) requestTopic(boxID, topicID, postingID int64, title string) tea.Cmd {
	v.captureThreadReturnPlace(postingID)
	var warm *warmPrefetchedTopic
	if posting := v.openedPosting(postingID); posting != nil && posting.TopicID == topicID {
		warm = v.warmPrefetchFor(*posting)
	}
	v.stopVisiblePrefetch()
	if warm != nil && warm.hydrated {
		openCmd := v.openLoadedTopic(topicLoadedMsg{
			boxID: boxID, topicID: topicID, topic: &warm.topic, postingID: postingID, title: title,
			entries: slices.Clone(warm.entries), attachments: slices.Clone(warm.attachments), complete: true,
		})
		return tea.Batch(openCmd, v.fetchTopicImages(v.vc.ctx, topicID, warm.entries))
	}
	requestID, ctx := v.requests.begin(v.vc.ctx, mailRequestTopic)
	return v.fetchTopic(ctx, requestID, boxID, topicID, postingID, title)
}

func (v *mailView) openLoadedTopic(msg topicLoadedMsg) tea.Cmd {
	v.inThread = true
	v.clearReaderSearch()
	v.readerInfo = readerMessageInfo{}
	v.topicID = msg.topicID
	v.topicPostingID = msg.postingID
	v.topicAccountID = msg.accountID
	if v.topicAccountID == 0 && msg.topic != nil {
		v.topicAccountID = msg.topic.AccountId
	}
	if v.topicAccountID == 0 && v.vc.sdk != nil {
		if accountID, scoped := v.vc.sdk.AccountID(); scoped {
			v.topicAccountID = accountID
		}
	}
	v.topicName = msg.title
	v.topicFolders = nil
	if posting := v.openedPosting(msg.postingID); posting != nil {
		v.topicFolders = slices.Clone(posting.Folders)
	}
	v.entries = msg.entries
	v.attachments = msg.attachments
	v.attachmentCursor = 0
	v.threadNotice = msg.notice
	v.fitThreadViewport()
	v.imageContent = ""
	v.rebuildTopicContent()
	v.topicViewport.GotoTop()
	if msg.targetEntryID != 0 {
		v.revealThreadEntry(msg.targetEntryID)
	}
	markSeen := tea.Cmd(nil)
	if msg.complete {
		markSeen = v.markPostingSeen(msg.boxID, msg.postingID)
	}
	return tea.Batch(v.appendTopicImages(msg.images), markSeen)
}

func (v *mailView) revealThreadEntry(entryID int64) {
	for index, entry := range v.entries {
		if entry.ID != entryID || index >= len(v.entryOffsets) {
			continue
		}
		v.topicViewport.SetYOffset(v.entryOffsets[index])
		return
	}
	v.notice = fmt.Sprintf("Message %d was not found in thread %d", entryID, v.topicID)
}

func (v *mailView) showReaderMessageInfo() tea.Cmd {
	entry := v.currentReaderEntry()
	if entry == nil {
		return nil
	}
	v.readerInfo = readerMessageInfo{entryID: entry.ID}
	if v.vc.messageReader == nil || v.topicAccountID <= 0 {
		return nil
	}
	v.readerInfo.checking = true
	topicID := v.topicID
	entryID := entry.ID
	accountID := v.topicAccountID
	reader := v.vc.messageReader
	return func() tea.Msg {
		cached, err := reader.Cached(accountID, entryID)
		return messageInfoLoadedMsg{topicID: topicID, entryID: entryID, cached: cached, err: err}
	}
}

func (v *mailView) currentReaderEntry() *mail.Entry {
	if len(v.entries) == 0 {
		return nil
	}
	current := 0
	for index, offset := range v.entryOffsets {
		if offset > v.topicViewport.YOffset() || index >= len(v.entries) {
			break
		}
		current = index
	}
	return &v.entries[current]
}

func (v *mailView) readerMessageInfoStatus() string {
	threadID := messageThreadID{topicID: v.topicID, entryID: v.readerInfo.entryID}
	cached := "no"
	switch {
	case v.readerInfo.checking:
		cached = "checking…"
	case v.readerInfo.err != nil:
		cached = "unavailable"
	case v.readerInfo.cached:
		cached = "yes"
	}
	return "Thread ID: " + threadID.String() + " · Cached: " + cached
}

func (v *mailView) showListMessageInfo() tea.Cmd {
	selected := v.currentListPosting()
	if selected == nil || selected.TopicID <= 0 {
		return nil
	}
	posting := *selected
	v.listInfo = listMessageInfo{postingID: posting.ID, topicID: posting.TopicID, checking: true}
	warmTopic := v.warmTopicFor(posting)
	if warmTopic != nil {
		v.listInfo.entryID = latestTopicEntryID(warmTopic)
	}
	sdk := v.vc.sdk
	reader := v.vc.messageReader
	ctx := v.vc.ctx
	return func() tea.Msg {
		topic := warmTopic
		var err error
		if topic == nil {
			if sdk == nil {
				err = errors.New("mail service is unavailable")
			} else {
				topic, err = sdk.Topics().Get(ctx, posting.TopicID)
			}
		}
		if err != nil {
			return listMessageInfoLoadedMsg{postingID: posting.ID, topicID: posting.TopicID, err: err}
		}
		entryID := latestTopicEntryID(topic)
		if entryID <= 0 {
			return listMessageInfoLoadedMsg{
				postingID: posting.ID, topicID: posting.TopicID,
				err: fmt.Errorf("thread %d did not identify its latest message", posting.TopicID),
			}
		}
		accountID := posting.AccountID
		if accountID <= 0 {
			accountID = topic.AccountId
		}
		if accountID <= 0 && sdk != nil {
			if scopedAccountID, scoped := sdk.AccountID(); scoped {
				accountID = scopedAccountID
			}
		}
		cached := false
		if reader != nil && accountID > 0 {
			cached, err = reader.Cached(accountID, entryID)
		}
		return listMessageInfoLoadedMsg{
			postingID: posting.ID, topicID: posting.TopicID, entryID: entryID, cached: cached, err: err,
		}
	}
}

func latestTopicEntryID(topic *generated.Topic) int64 {
	if topic == nil {
		return 0
	}
	if topic.LatestEntry.Id > 0 {
		return topic.LatestEntry.Id
	}
	if len(topic.Entries) > 0 {
		return topic.Entries[len(topic.Entries)-1].Id
	}
	return 0
}

func (v *mailView) currentListPosting() *mail.Posting {
	switch {
	case v.searchActive:
		return v.searchList.selectedPosting()
	case v.seenActive:
		return v.seenList.selectedPosting()
	case v.bundleActive:
		return v.bundleList.selectedPosting()
	default:
		return v.postingList.selectedPosting()
	}
}

func (v *mailView) listMessageInfoStatus() string {
	threadID := strconv.FormatInt(v.listInfo.topicID, 10) + "-…"
	if v.listInfo.entryID > 0 {
		threadID = (messageThreadID{topicID: v.listInfo.topicID, entryID: v.listInfo.entryID}).String()
	}
	cached := "checking…"
	switch {
	case v.listInfo.err != nil:
		cached = "unavailable"
		if v.listInfo.entryID == 0 {
			threadID = "unavailable"
		}
	case !v.listInfo.checking && v.listInfo.cached:
		cached = "yes"
	case !v.listInfo.checking:
		cached = "no"
	}
	return "Thread ID: " + threadID + " · Cached: " + cached
}

func (v *mailView) appendTopicImages(images [][]byte) tea.Cmd {
	var imageContent strings.Builder
	var uploadCmds []tea.Cmd
	for _, imgData := range images {
		rendered := v.vc.imageRenderer.render(imgData, nextImageID(), v.vc.width-4)
		if rendered.content != "" {
			imageContent.WriteString("\n\n")
			imageContent.WriteString(rendered.content)
		}
		if rendered.raw != "" {
			uploadCmds = append(uploadCmds, tea.Raw(rendered.raw))
		}
	}
	if imageContent.Len() > 0 {
		v.imageContent += imageContent.String()
		v.rebuildTopicContent()
	}
	return tea.Batch(uploadCmds...)
}

func (v *mailView) fetchTopicImages(ctx context.Context, topicID int64, entries []mail.Entry) tea.Cmd {
	if v.vc.imageRenderer.protocol() != imageProtocolKitty || v.vc.imageFetcher == nil {
		return nil
	}
	return func() tea.Msg {
		imageURLs := make([]string, 0, len(entries))
		for _, entry := range entries {
			imageURLs = append(imageURLs, extractImageURLs(entry.BodyHTML)...)
		}
		images := newImageBudget().fetchImages(ctx, v.vc.imageFetcher, imageURLs)
		return topicImagesLoadedMsg{topicID: topicID, images: images}
	}
}

func (v *mailView) captureThreadReturnPlace(postingID int64) {
	v.openedThreadReturnPlace = threadReturnPlace{}
	if v.searchActive || !v.showsImbox() {
		return
	}
	selected := v.postingList.selectedPosting()
	if selected == nil || selected.ID != postingID {
		return
	}
	position := v.postingList.cursor
	fallback := position
	anchor := v.postingList.visiblePosting(position + 1)
	if anchor == nil {
		anchor = v.postingList.visiblePosting(position - 1)
		fallback = max(position-1, 0)
	}
	anchorID := int64(0)
	if anchor != nil {
		anchorID = anchor.ID
	}
	v.openedThreadReturnPlace = threadReturnPlace{
		sourceID: v.currentBoxID(), sourceKind: v.currentSourceKind(), openedPostingID: postingID,
		anchorPostingID: anchorID, fallback: fallback, afterAutomaticSeen: !selected.Seen && !selected.BubbledUp,
	}
}

func (v *mailView) restoreThreadReturnPlace(postingID int64) (threadReturnPlace, bool) {
	place := v.openedThreadReturnPlace
	v.openedThreadReturnPlace = threadReturnPlace{}
	if place.openedPostingID != postingID || place.sourceID != v.currentBoxID() || place.sourceKind != v.currentSourceKind() || !v.showsImbox() {
		return threadReturnPlace{}, false
	}
	v.postingList.restoreCursor(place.anchorPostingID, place.fallback)
	return place, true
}

func (v *mailView) restoreUnseenReturnPlace(postingID int64) {
	place, ok := v.restoreThreadReturnPlace(postingID)
	if ok && place.anchorPostingID != 0 {
		v.pendingUnseenReturnPlace = place
		v.unseenReturnPages = 1 // the top page requested by returnToImbox
	}
}

func (v *mailView) continueUnseenReturnRestore() tea.Cmd {
	place := v.pendingUnseenReturnPlace
	if place.openedPostingID == 0 {
		return nil
	}
	if place.sourceID != v.currentBoxID() || place.sourceKind != v.currentSourceKind() {
		v.clearUnseenReturnRestore()
		return v.scheduleVisiblePrefetch()
	}
	for position := range v.postingList.visibleCount() {
		if posting := v.postingList.visiblePosting(position); posting != nil && posting.ID == place.anchorPostingID {
			v.postingList.moveToVisible(position)
			v.clearUnseenReturnRestore()
			return v.scheduleVisiblePrefetch()
		}
	}
	if !v.postingPaging.hasMore() || v.unseenReturnPages >= maxJumpPages {
		v.clearUnseenReturnRestore()
		return v.scheduleVisiblePrefetch()
	}
	return v.loadOneMorePostings(moreRequestUnseenReturn)
}

func (v *mailView) clearUnseenReturnRestore() {
	v.pendingUnseenReturnPlace = threadReturnPlace{}
	v.unseenReturnPages = 0
}

func (v *mailView) cancelUnseenReturnRestore() {
	if v.pendingUnseenReturnPlace.openedPostingID == 0 {
		return
	}
	v.clearUnseenReturnRestore()
	if v.moreReason == moreRequestUnseenReturn {
		v.stopMorePostingsRequest()
		v.moreRequestID++
		v.moreReason = moreRequestNone
		v.postingPaging.loading = false
	}
}

func (v *mailView) postingIndex(postingID int64) int {
	return postingIndexIn(v.postingList.postings, postingID)
}

func postingIndexIn(postings []mail.Posting, postingID int64) int {
	for i := range postings {
		if postings[i].ID == postingID {
			return i
		}
	}
	return -1
}

func (v *mailView) removePostingAt(rawIndex int) {
	v.postingList.removeAt(rawIndex)
}

func (v *mailView) moveAttachmentCursor(delta int) {
	if len(v.attachments) == 0 {
		return
	}
	v.attachmentCursor = max(0, min(v.attachmentCursor+delta, len(v.attachments)-1))
	v.rebuildTopicContent()
	if marker := strings.Index(v.topicContent, "│ › "); marker >= 0 {
		v.topicViewport.EnsureVisible(strings.Count(v.topicContent[:marker], "\n"), 0, 0)
	}
}

func (v *mailView) saveSelectedAttachment() tea.Cmd {
	attachment := v.selectedAttachment()
	if attachment == nil || v.vc.saveAttachment == nil {
		return nil
	}
	topicID := v.topicID
	return func() tea.Msg {
		destination, err := attachmentfiles.Destination("", attachment.Filename)
		if err == nil {
			_, err = v.vc.saveAttachment(v.vc.ctx, destination, attachment.URL, false)
		}
		return attachmentSavedMsg{topicID: topicID, attachmentID: attachment.ID, path: destination, err: err}
	}
}

func (v *mailView) openSelectedAttachment() tea.Cmd {
	attachment := v.selectedAttachment()
	if attachment == nil || v.vc.saveAttachment == nil || v.vc.openAttachment == nil || v.vc.newAttachmentTempDir == nil {
		return nil
	}
	topicID := v.topicID
	return func() tea.Msg {
		directory, err := v.vc.newAttachmentTempDir()
		if err != nil {
			return attachmentOpenedMsg{topicID: topicID, attachmentID: attachment.ID, filename: attachment.Filename, err: err}
		}
		destination, err := attachmentfiles.Destination(directory, attachment.Filename)
		if err == nil {
			_, err = v.vc.saveAttachment(v.vc.ctx, destination, attachment.URL, false)
		}
		if err == nil {
			err = v.vc.openAttachment(destination)
		}
		if err != nil {
			_ = os.RemoveAll(directory)
		}
		return attachmentOpenedMsg{topicID: topicID, attachmentID: attachment.ID, filename: attachment.Filename, err: err}
	}
}

func (v *mailView) selectedAttachment() *messageAttachment {
	if v.attachmentCursor < 0 || v.attachmentCursor >= len(v.attachments) {
		return nil
	}
	return &v.attachments[v.attachmentCursor]
}

func (v *mailView) currentAttachmentAction(topicID int64, attachmentID string) bool {
	if !v.inThread || topicID != v.topicID {
		return false
	}
	for _, attachment := range v.attachments {
		if attachment.ID == attachmentID {
			return true
		}
	}
	return false
}

func (v *mailView) rebuildTopicContent() {
	v.readerDocument, v.entryOffsets = v.buildReaderDocument()
	v.topicContent, v.readerMatches = highlightReaderDocument(v.readerDocument, v.readerQuery, v.readerMatchIndex)
	if v.readerMatchIndex >= len(v.readerMatches) {
		v.readerMatchIndex = max(len(v.readerMatches)-1, 0)
	}
	v.topicViewport.SetContent(v.topicContent)
}

func (v *mailView) setTopicFolders(folders []mail.Folder) {
	oldRows := 0
	if len(v.topicFolders) > 0 {
		oldRows = 1
	}
	newRows := 0
	if len(folders) > 0 {
		newRows = 1
	}
	yOffset, xOffset := v.topicViewport.YOffset(), v.topicViewport.XOffset()
	v.topicFolders = slices.Clone(folders)
	v.rebuildTopicContent()
	if yOffset > 0 {
		yOffset += newRows - oldRows
	}
	v.topicViewport.SetYOffset(yOffset)
	v.topicViewport.SetXOffset(xOffset)
}

func (v *mailView) clearReaderSearch() {
	if v.readerQuery != "" {
		v.topicContent = v.readerDocument.content
		v.topicViewport.SetContent(v.topicContent)
	}
	v.readerQuery = ""
	v.readerMatches = nil
	v.readerMatchIndex = 0
}

func (v *mailView) applyReaderSearch(query string) {
	v.readerQuery = strings.TrimSpace(query)
	v.readerMatchIndex = 0
	v.readerDocument, v.entryOffsets = v.buildReaderDocument()
	v.topicContent, v.readerMatches = highlightReaderDocument(v.readerDocument, v.readerQuery, v.readerMatchIndex)
	v.topicViewport.SetContent(v.topicContent)
	if len(v.readerMatches) > 0 {
		match := v.readerMatches[v.readerMatchIndex]
		v.topicViewport.EnsureVisible(match.line, match.start, match.end)
	}
}

func (v *mailView) moveReaderMatch(delta int) {
	if len(v.readerMatches) == 0 {
		return
	}
	v.readerMatchIndex = (v.readerMatchIndex + delta + len(v.readerMatches)) % len(v.readerMatches)
	v.rebuildTopicContent()
	m := v.readerMatches[v.readerMatchIndex]
	v.topicViewport.EnsureVisible(m.line, m.start, m.end)
}

func (v *mailView) openSelected() tea.Cmd {
	selected := v.postingList.selectedPosting()
	if v.searchActive {
		selected = v.searchList.selectedPosting()
	}
	if v.seenActive {
		selected = v.seenList.selectedPosting()
	}
	if v.bundleActive {
		selected = v.bundleList.selectedPosting()
	}
	if selected == nil {
		return nil
	}
	// A bundle names a topic only when it holds one represented thread. Otherwise its row
	// opens the unseen bundle or the contact's thread list, as HEY's application does.
	if selected.TopicID == 0 {
		if selected.IsBundle {
			if selected.Seen {
				return v.requestContactThreads(selected.Creator.ID)
			}
			return v.requestBundle(selected.ID)
		}
		v.notice = "This item does not identify an email thread"
		return nil
	}
	// Posting.Name is the thread's subject; Summary is only the last message's
	// excerpt, kept as the fallback for a posting with no name.
	title := selected.Name
	if title == "" {
		title = selected.Summary
	}
	return v.requestTopic(v.currentBoxID(), selected.TopicID, selected.ID, title)
}

func (v *mailView) markSelectedPostingsSeen(postingIDs []int64) tea.Cmd {
	if len(postingIDs) == 0 {
		return nil
	}
	postingIDs = append([]int64(nil), postingIDs...)
	boxID := v.currentBoxID()
	sourceKind := v.currentSourceKind()
	v.pendingMutations++
	return func() tea.Msg {
		err := v.vc.sdk.Postings().MarkSeen(v.vc.ctx, postingIDs)
		return postingsSeenMsg{boxID: boxID, sourceKind: sourceKind, postingIDs: postingIDs, err: err}
	}
}

// markPostingSeen marks a thread as seen once it has been opened, the way the
// web app beacons an observation after it renders a topic. A thread that is
// already seen costs no request, and a bubbled up one is left alone: reading it
// does not dismiss it, only the seen key does. The server draws the same line
// in Posting#observed.
func (v *mailView) markPostingSeen(boxID, postingID int64) tea.Cmd {
	opened := v.openedPosting(postingID)
	if opened == nil || opened.Seen || opened.BubbledUp {
		return nil
	}
	sourceKind := v.currentSourceKind()
	if v.openingSeen == nil {
		v.openingSeen = make(map[int64]struct{})
	}
	v.openingSeen[postingID] = struct{}{}
	v.pendingMutations++
	return func() tea.Msg {
		err := v.vc.sdk.Postings().MarkSeen(v.vc.ctx, []int64{postingID})
		return postingSeenMsg{boxID: boxID, sourceKind: sourceKind, postingID: postingID, err: err}
	}
}

func (v *mailView) markOpenThreadUnseen() tea.Cmd {
	postingID := v.openThreadPostingID()
	if postingID == 0 {
		return nil
	}
	request := unseenRequest{boxID: v.currentBoxID(), sourceKind: v.currentSourceKind(), postingID: postingID}
	if _, opening := v.openingSeen[postingID]; opening {
		if v.pendingUnseen == nil {
			v.pendingUnseen = make(map[int64]unseenRequest)
		}
		v.pendingUnseen[postingID] = request
		return nil
	}
	return v.markPostingUnseen(request)
}

func (v *mailView) markPostingUnseen(request unseenRequest) tea.Cmd {
	v.pendingMutations++
	return func() tea.Msg {
		err := v.vc.sdk.Postings().MarkUnseen(v.vc.ctx, []int64{request.postingID})
		return postingUnseenMsg{boxID: request.boxID, sourceKind: request.sourceKind, postingID: request.postingID, err: err}
	}
}

func (v *mailView) openThreadPostingID() int64 {
	if v.showsSent() {
		return 0
	}
	if v.topicPostingID != 0 {
		return v.topicPostingID
	}
	if v.searchActive {
		if selected := v.searchList.selectedPosting(); selected != nil {
			return selected.ID
		}
	}
	if selected := v.postingList.selectedPosting(); selected != nil {
		return selected.ID
	}
	return 0
}

func (v *mailView) moveOpenThreadToSetAside() tea.Cmd {
	postingID := v.openThreadPostingID()
	if postingID == 0 {
		return nil
	}
	if !v.movesOutOfCurrentBox(hey.BoxKindSetAside) {
		v.notice = "Already in Set Aside"
		return nil
	}
	return v.doPostingActionReturningToImbox("Thread moved to Set Aside", v.boxMoveEffect(), v.currentBoxID(), postingID, func() error {
		return v.vc.sdk.Postings().MoveToSetAside(v.vc.ctx, postingID)
	})
}

func (v *mailView) moveOpenThreadToPaperTrail() tea.Cmd {
	postingID := v.openThreadPostingID()
	if postingID == 0 {
		return nil
	}
	if !v.movesOutOfCurrentBox(hey.BoxKindTrail) {
		v.notice = "Already in Paper Trail"
		return nil
	}
	return v.doPostingActionReturningToImbox("Thread moved to Paper Trail", v.boxMoveEffect(), v.currentBoxID(), postingID, func() error {
		return v.vc.sdk.Postings().MoveToPaperTrail(v.vc.ctx, postingID)
	})
}

func (v *mailView) openedPosting(postingID int64) *mail.Posting {
	list := &v.postingList
	if v.searchActive {
		list = &v.searchList
	}
	if v.seenActive {
		list = &v.seenList
	}
	if v.bundleActive {
		list = &v.bundleList
	}
	for i := range list.postings {
		if list.postings[i].ID == postingID {
			return &list.postings[i]
		}
	}
	return nil
}

// --- Posting actions ---

func (v *mailView) startMove() {
	selected := v.actionList().selectedPosting()
	currentSource := v.actionSource()
	if selected == nil || currentSource == nil {
		return
	}
	picker := newMovePicker(*selected, v.boxes, *currentSource)
	if len(picker.destinations) == 0 {
		v.notice = "No other boxes available"
		return
	}
	v.openModal(picker)
}

// startCoverPicker opens the cover picker. Only the Imbox can be covered, which
// is haystack's rule, so anywhere else the key says why rather than doing nothing.
func (v *mailView) startCoverPicker() {
	if !v.showsImbox() {
		v.notice = "Only the Imbox can be covered"
		return
	}
	v.openModal(newCoverPicker(v.cover))
}

// applyCover puts the chosen art over Previously Seen and remembers it. The cover is
// on screen either way; failing to write it only costs the choice on the next run,
// which is worth a notice and not a refusal to change the cover.
func (v *mailView) applyCover(preset coverPreset) {
	v.cover = preset
	v.postingList.setCover(v.cover)
	if v.vc.saveCover != nil {
		if err := v.vc.saveCover(string(v.cover)); err != nil {
			v.notice = "Could not remember the cover: " + err.Error()
		}
	}
}

func (v *mailView) startFolderPicker() tea.Cmd {
	if v.folderDiscoveryErr != "" {
		v.notice = "Retrying labels…"
		return v.requestSources()
	}
	list := v.actionList()
	postingIDs := list.selectedIDs()
	if len(postingIDs) == 0 {
		if selected := list.selectedPosting(); selected != nil {
			postingIDs = []int64{selected.ID}
		}
	}
	postings := v.postingsWithIDs(postingIDs)
	if len(postings) == 0 {
		return nil
	}
	picker := newFolderPicker(postings, v.boxes)
	v.openModal(picker)
	return picker.focusFilter()
}

func (v *mailView) startReaderFolderPicker() tea.Cmd {
	if v.folderDiscoveryErr != "" {
		v.notice = "Retrying labels…"
		return v.requestSources()
	}
	postingID := v.openThreadPostingID()
	if postingID == 0 {
		v.notice = "This item does not identify an email thread"
		return nil
	}
	posting := mail.Posting{ID: postingID, TopicID: v.topicID, Name: v.topicName}
	if opened := v.openedPosting(postingID); opened != nil {
		posting = *opened
	}
	posting.Folders = slices.Clone(v.topicFolders)
	picker := newFolderPicker([]mail.Posting{posting}, v.boxes)
	v.openModal(picker)
	return picker.focusFilter()
}

func (v *mailView) postingsWithIDs(ids []int64) []mail.Posting {
	byID := make(map[int64]mail.Posting, len(ids))
	for _, posting := range v.actionList().postings {
		byID[posting.ID] = posting
	}
	postings := make([]mail.Posting, 0, len(ids))
	for _, id := range ids {
		if posting, ok := byID[id]; ok {
			postings = append(postings, posting)
		}
	}
	return postings
}

func (v *mailView) applyFolderChanges(changes []folderChange, targetCount int) tea.Cmd {
	if len(changes) == 0 {
		return nil
	}
	sourceID, sourceKind := v.currentSourceIdentity()
	v.pendingMutations++
	return func() tea.Msg {
		results := make([]folderChangeResult, 0, len(changes))
		for _, change := range changes {
			var err error
			switch change.kind {
			case folderChangeAdd:
				err = v.vc.sdk.Postings().File(v.vc.ctx, change.folder.ID, change.postingIDs...)
			case folderChangeRemove:
				err = v.vc.sdk.Postings().Unfile(v.vc.ctx, change.folder.ID, change.postingIDs...)
			case folderChangeRemoveAll:
				err = v.vc.sdk.Postings().Unfile(v.vc.ctx, 0, change.postingIDs...)
			}
			results = append(results, folderChangeResult{change: change, err: err})
		}
		return folderChangesDoneMsg{sourceID: sourceID, sourceKind: sourceKind, targets: targetCount, results: results}
	}
}

func (v *mailView) createFolderFromPicker(picker *folderPicker, name string) tea.Cmd {
	sourceID, sourceKind := v.currentSourceIdentity()
	postingIDs := slices.Clone(picker.allPostingIDs())
	knownIDs := cloneIDSet(picker.knownIDs)
	ctx, sdk := v.vc.ctx, v.vc.sdk
	v.pendingMutations++
	return func() tea.Msg {
		message := folderCreatedMsg{
			picker: picker, sourceID: sourceID, sourceKind: sourceKind, name: name,
			postingIDs: postingIDs, knownIDs: knownIDs, mutation: true,
		}
		if err := sdk.Postings().CreateFolder(ctx, name, postingIDs...); err != nil {
			message.createErr = err
			return message
		}
		message.folders, message.discoveryErr = discoverFolderSources(ctx, sdk)
		return message
	}
}

func (v *mailView) retryCreatedFolderDiscovery(picker *folderPicker) tea.Cmd {
	sourceID, sourceKind := v.currentSourceIdentity()
	postingIDs := slices.Clone(picker.allPostingIDs())
	knownIDs := cloneIDSet(picker.knownIDs)
	name := picker.createName
	ctx, sdk := v.vc.ctx, v.vc.sdk
	return func() tea.Msg {
		folders, err := discoverFolderSources(ctx, sdk)
		return folderCreatedMsg{
			picker: picker, sourceID: sourceID, sourceKind: sourceKind, name: name,
			postingIDs: postingIDs, knownIDs: knownIDs, folders: folders, discoveryErr: err,
		}
	}
}

func discoverFolderSources(ctx context.Context, sdk *hey.Client) ([]mail.Source, error) {
	folders, err := internalfolders.List(ctx, sdk)
	if err != nil {
		return nil, err
	}
	sources := make([]mail.Source, len(folders))
	for i, folder := range folders {
		sources[i] = mail.Source{Kind: mail.KindFolder, ID: folder.ID, Name: folder.Name, AppURL: folder.AppURL}
	}
	return sources, nil
}

func cloneIDSet(ids map[int64]struct{}) map[int64]struct{} {
	cloned := make(map[int64]struct{}, len(ids))
	for id := range ids {
		cloned[id] = struct{}{}
	}
	return cloned
}

func newlyCreatedFolder(folders []mail.Source, knownIDs map[int64]struct{}, name string) (mail.Source, error) {
	var newFolders, exact []mail.Source
	for _, folder := range folders {
		if folder.Kind != mail.KindFolder {
			continue
		}
		if _, known := knownIDs[folder.ID]; known {
			continue
		}
		newFolders = append(newFolders, folder)
		if folder.Name == name {
			exact = append(exact, folder)
		}
	}
	if len(exact) == 1 {
		return exact[0], nil
	}
	if len(exact) == 0 && len(newFolders) == 1 {
		return newFolders[0], nil
	}
	return mail.Source{}, fmt.Errorf("could not identify newly created label %q", terminal.SanitizeLine(name))
}

func (v *mailView) replaceFolderSources(folders []mail.Source) {
	currentID, currentKind := v.currentSourceIdentity()
	sources := make([]mail.Source, 0, len(v.boxes)+len(folders))
	for _, source := range v.boxes {
		if source.Kind != mail.KindFolder {
			sources = append(sources, source)
		}
	}
	sources = append(sources, folderSources(folders)...)
	v.boxes = orderBoxes(sources)
	v.boxIndex = sourceIndex(v.boxes, currentID, currentKind)
	v.folderDiscoveryErr = ""
}

func (v *mailView) applyFolderChange(change folderChange) {
	list := v.actionList()
	postingIDs := make(map[int64]struct{}, len(change.postingIDs))
	for _, postingID := range change.postingIDs {
		postingIDs[postingID] = struct{}{}
	}
	anchor := list.mutationAnchor(postingIDs)
	for rawIndex := range list.postings {
		posting := &list.postings[rawIndex]
		if _, ok := postingIDs[posting.ID]; !ok {
			continue
		}
		posting.Folders = foldersAfterChange(posting.Folders, change)
	}
	list.restoreMutationAnchor(anchor)
	if v.inThread {
		if _, ok := postingIDs[v.topicPostingID]; ok {
			v.setTopicFolders(foldersAfterChange(v.topicFolders, change))
		}
	}
}

func foldersAfterChange(folders []mail.Folder, change folderChange) []mail.Folder {
	folders = slices.Clone(folders)
	switch change.kind {
	case folderChangeAdd:
		for _, folder := range folders {
			if folder.ID == change.folder.ID {
				return folders
			}
		}
		return append(folders, mail.Folder{ID: change.folder.ID, Name: terminal.SanitizeLine(change.folder.Name)})
	case folderChangeRemove:
		for i, folder := range folders {
			if folder.ID == change.folder.ID {
				return append(folders[:i], folders[i+1:]...)
			}
		}
	case folderChangeRemoveAll:
		return nil
	}
	return folders
}

func (v *mailView) startCollectionPicker() tea.Cmd {
	if v.collectionDiscoveryErr != "" {
		v.notice = "Retrying collections…"
		return v.requestSources()
	}
	selected := v.actionList().selectedPosting()
	if selected == nil {
		return nil
	}
	if selected.TopicID == 0 {
		v.notice = "This item does not identify an email thread"
		return nil
	}
	picker := newCollectionMembershipPicker(*selected, v.boxes)
	if len(picker.collections) == 0 {
		v.notice = "No collections available"
		return nil
	}
	v.openModal(picker)
	return nil
}

func (v *mailView) addPostingToCollection(postingID, topicID int64, collection mail.Collection) tea.Cmd {
	label := "Added to collection " + terminal.SanitizeLine(collection.Name)
	return v.doCollectionAction(label, postingID, topicID, collection, true)
}

func (v *mailView) removePostingFromCollection(postingID, topicID int64, collection mail.Collection) tea.Cmd {
	label := "Removed from collection " + terminal.SanitizeLine(collection.Name)
	return v.doCollectionAction(label, postingID, topicID, collection, false)
}

func (v *mailView) doCollectionAction(label string, postingID, topicID int64, collection mail.Collection, added bool) tea.Cmd {
	sourceID, sourceKind := v.currentSourceIdentity()
	seen := v.seenActive
	v.pendingMutations++
	return func() tea.Msg {
		var err error
		if added {
			err = v.vc.sdk.Collections().AddTopic(v.vc.ctx, topicID, collection.ID)
		} else {
			err = v.vc.sdk.Collections().RemoveTopic(v.vc.ctx, topicID, collection.ID)
		}
		return collectionActionDoneMsg{
			action:     label,
			sourceID:   sourceID,
			sourceKind: sourceKind,
			postingID:  postingID,
			collection: collection,
			added:      added,
			seen:       seen,
			err:        err,
		}
	}
}

func (v *mailView) updatePostingCollection(index int, collection mail.Collection, added bool) {
	updatePostingCollection(&v.postingList, index, collection, added)
}

func updatePostingCollection(list *contentList, index int, collection mail.Collection, added bool) {
	if index < 0 || index >= len(list.postings) {
		return
	}
	anchor := list.mutationAnchor(map[int64]struct{}{list.postings[index].ID: {}})
	memberships := list.postings[index].Collections
	for i, membership := range memberships {
		if membership.ID != collection.ID {
			continue
		}
		if !added {
			list.postings[index].Collections = append(memberships[:i], memberships[i+1:]...)
			list.restoreMutationAnchor(anchor)
		}
		return
	}
	if added {
		list.postings[index].Collections = append(memberships, collection)
		list.restoreMutationAnchor(anchor)
	}
}

func (v *mailView) movePostingToBox(postingID int64, destination mail.Source) tea.Cmd {
	return v.doPostingAction("Thread moved to "+destination.Name, v.boxMoveEffect(), v.currentBoxID(), postingID, func() error {
		return v.vc.sdk.Postings().Move(v.vc.ctx, destination.ID, postingID)
	})
}

// actionList is the list a thread action works on: the Previously Seen screen's list
// while it is open, the box list otherwise. Search results and bundles navigate only.
func (v *mailView) actionList() *contentList {
	if v.seenActive {
		return &v.seenList
	}
	return &v.postingList
}

// actionSource is the box a thread action files out of: the Imbox while the Previously
// Seen screen is open — its threads are the Imbox's whatever source the screen was
// opened over — and the source on screen otherwise.
func (v *mailView) actionSource() *mail.Source {
	if v.seenActive {
		return v.imboxSource()
	}
	return v.currentSource()
}

func (v *mailView) imboxSource() *mail.Source {
	for i := range v.boxes {
		if v.boxes[i].Kind == mail.KindBox && v.boxes[i].BoxKind == hey.BoxKindImbox {
			return &v.boxes[i]
		}
	}
	return nil
}

func (v *mailView) handlePostingAction(key string) tea.Cmd {
	if v.showsSent() && key != tuikeymap.ActionMailListReply && key != tuikeymap.ActionMailListForward {
		return nil
	}
	boxID := v.currentBoxID()
	postingIDs := v.postingList.selectedIDs()
	if !v.seenActive && key == tuikeymap.ActionMailListSeen && len(postingIDs) > 0 {
		return v.markSelectedPostingsSeen(postingIDs)
	}
	if !v.seenActive && key == tuikeymap.ActionMailListPaperTrail && len(postingIDs) > 0 {
		if !v.movesOutOfCurrentBox(hey.BoxKindTrail) {
			v.notice = "Already in Paper Trail"
			return nil
		}
		return v.doPostingsAction("moved to Paper Trail", v.boxMoveEffect(), boxID, postingIDs, func() error {
			return v.vc.sdk.Postings().MoveToPaperTrail(v.vc.ctx, postingIDs...)
		})
	}
	selected := v.actionList().selectedPosting()
	if selected == nil {
		return nil
	}
	p := *selected

	switch key {
	case tuikeymap.ActionMailListReplyLater:
		return v.moveSelectedToKnownBox("Reply Later", hey.BoxKindLater, boxID, p.ID, func() error {
			return v.vc.sdk.Postings().MoveToReplyLater(v.vc.ctx, p.ID)
		})
	case tuikeymap.ActionMailListSetAside:
		return v.moveSelectedToKnownBox("Set Aside", hey.BoxKindSetAside, boxID, p.ID, func() error {
			return v.vc.sdk.Postings().MoveToSetAside(v.vc.ctx, p.ID)
		})
	case tuikeymap.ActionMailListSeen:
		return v.doPostingAction("Thread marked as seen", postingActionSeen, boxID, p.ID, func() error {
			return v.vc.sdk.Postings().MarkSeen(v.vc.ctx, []int64{p.ID})
		})
	case tuikeymap.ActionMailListUnseen:
		if p.Muted {
			v.notice = "Stop ignoring this thread to mark it unseen"
			return nil
		}
		if !p.Seen && !p.BubbledUp {
			v.notice = "Thread is already unseen"
			return nil
		}
		return v.doPostingAction("Thread marked as unseen", postingActionUnseen, boxID, p.ID, func() error {
			return v.vc.sdk.Postings().MarkUnseen(v.vc.ctx, []int64{p.ID})
		})
	case tuikeymap.ActionMailListImbox:
		return v.moveSelectedToImbox(boxID, p.ID)
	case tuikeymap.ActionMailListFeed:
		return v.moveSelectedToKnownBox("The Feed", hey.BoxKindFeed, boxID, p.ID, func() error {
			return v.vc.sdk.Postings().MoveToFeed(v.vc.ctx, p.ID)
		})
	case tuikeymap.ActionMailListPaperTrail:
		return v.moveSelectedToKnownBox("Paper Trail", hey.BoxKindTrail, boxID, p.ID, func() error {
			return v.vc.sdk.Postings().MoveToPaperTrail(v.vc.ctx, p.ID)
		})
	case tuikeymap.ActionMailListTrash:
		return v.doPostingAction("Thread moved to Trash", postingActionRemove, boxID, p.ID, func() error {
			return v.vc.sdk.Postings().MoveToTrash(v.vc.ctx, p.ID)
		})
	case tuikeymap.ActionMailListSpam:
		return v.doPostingAction("Thread marked as spam", postingActionRemove, boxID, p.ID, func() error {
			return v.vc.sdk.Postings().MarkSpam(v.vc.ctx, p.ID)
		})
	case tuikeymap.ActionMailListIgnore:
		if p.Muted {
			v.notice = "Already ignoring thread"
			return nil
		}
		return v.doPostingAction("Thread ignored", postingActionIgnore, boxID, p.ID, func() error {
			return v.vc.sdk.Postings().Mute(v.vc.ctx, p.ID)
		})
	case tuikeymap.ActionMailListUnignore:
		if !p.Muted {
			v.notice = "Thread is not ignored"
			return nil
		}
		return v.doPostingAction("Stopped ignoring thread", postingActionStopIgnoring, boxID, p.ID, func() error {
			return v.vc.sdk.Postings().Unmute(v.vc.ctx, p.ID)
		})
	case tuikeymap.ActionMailListReply:
		if p.TopicID == 0 {
			return v.openSelected()
		}
		return v.loadReplyContext(p.TopicID, p.Summary)
	case tuikeymap.ActionMailListForward:
		if p.TopicID == 0 {
			return v.openSelected()
		}
		return v.loadForwardContext(p.TopicID, p.Summary)
	}
	return nil
}

func (v *mailView) moveSelectedToImbox(boxID, postingID int64) tea.Cmd {
	if source := v.imboxSource(); source != nil {
		imboxID := source.ID
		return v.moveSelectedToKnownBox("Imbox", hey.BoxKindImbox, boxID, postingID, func() error {
			return v.vc.sdk.Postings().Move(v.vc.ctx, imboxID, postingID)
		})
	}
	v.notice = "Imbox is unavailable"
	return nil
}

func (v *mailView) moveSelectedToKnownBox(name, kind string, boxID, postingID int64, fn func() error) tea.Cmd {
	if !v.movesOutOfCurrentBox(kind) {
		v.notice = "Already in " + name
		return nil
	}
	return v.doPostingAction("Thread moved to "+name, v.boxMoveEffect(), boxID, postingID, fn)
}

func (v *mailView) boxMoveEffect() postingActionEffect {
	if v.seenActive {
		return postingActionRemove
	}
	if v.currentSourceKind() == mail.KindBox {
		return postingActionRemove
	}
	return postingActionNone
}

// movesOutOfCurrentBox reports whether a key that files a thread somewhere would move it
// at all. The destination is one of HEY's own box kinds, so it is the box's kind that
// answers — a label or a collection carries none and is never the destination.
func (v *mailView) movesOutOfCurrentBox(destinationBoxKind string) bool {
	source := v.actionSource()
	if source == nil {
		return true
	}
	return source.BoxKind != destinationBoxKind
}

func (v *mailView) doPostingsAction(action string, effect postingActionEffect, boxID int64, postingIDs []int64, fn func() error) tea.Cmd {
	postingIDs = append([]int64(nil), postingIDs...)
	sourceKind := v.currentSourceKind()
	v.pendingMutations++
	return func() tea.Msg {
		return postingsActionDoneMsg{
			action:     action,
			boxID:      boxID,
			sourceKind: sourceKind,
			postingIDs: postingIDs,
			effect:     effect,
			err:        fn(),
		}
	}
}

func (v *mailView) doPostingAction(label string, effect postingActionEffect, boxID, postingID int64, fn func() error) tea.Cmd {
	return v.doPostingActionWithDestination(label, effect, boxID, postingID, false, fn)
}

func (v *mailView) doPostingActionReturningToImbox(label string, effect postingActionEffect, boxID, postingID int64, fn func() error) tea.Cmd {
	return v.doPostingActionWithDestination(label, effect, boxID, postingID, true, fn)
}

func (v *mailView) doPostingActionWithDestination(label string, effect postingActionEffect, boxID, postingID int64, returnToImbox bool, fn func() error) tea.Cmd {
	sourceKind := v.currentSourceKind()
	seen := v.seenActive
	v.pendingMutations++
	return func() tea.Msg {
		err := fn()
		return postingActionDoneMsg{
			action:        label,
			boxID:         boxID,
			sourceKind:    sourceKind,
			postingID:     postingID,
			effect:        effect,
			seen:          seen,
			returnToImbox: returnToImbox,
			err:           err,
		}
	}
}

func (v *mailView) finishMutation() {
	if v.pendingMutations > 0 {
		v.pendingMutations--
	}
}

// --- SDK type converters ---

// searchMatchToPosting makes a search match look like a posting, so the results list is
// the same list as a box's. A match names its own topic, where a posting only carries the
// URL of one, and the entry that matched is the row's date, excerpt and sender.
func searchMatchToPosting(match generated.SearchMatch) mail.Posting {
	// A search match is sanitized here as a posting is in mail.NewPosting: it is a row
	// in the same list.
	posting := mail.Posting{
		ID:        match.PostingId,
		TopicID:   match.Topic.Id,
		AccountID: match.Topic.AccountId,
		Name:      terminal.SanitizeLine(match.Topic.Name),
		CreatedAt: match.Topic.UpdatedAt,
		UpdatedAt: match.Topic.UpdatedAt,
		Creator: mail.Contact{
			ID:           match.Topic.Creator.Id,
			Name:         terminal.SanitizeLine(match.Topic.Creator.Name),
			EmailAddress: terminal.SanitizeLine(match.Topic.Creator.EmailAddress),
		},
	}
	if len(match.Entries) > 0 {
		entry := match.Entries[0]
		posting.CreatedAt = entry.CreatedAt
		posting.Summary = terminal.SanitizeLine(entry.Summary)
		posting.AlternativeSenderName = terminal.SanitizeLine(entry.AlternativeSenderName)
		posting.Creator = mail.Contact{
			ID:           entry.Creator.Id,
			Name:         terminal.SanitizeLine(entry.Creator.Name),
			EmailAddress: terminal.SanitizeLine(entry.Creator.EmailAddress),
		}
	}
	return posting
}

// --- Fetch commands ---

func (v *mailView) fetchSources(requestID uint64) tea.Cmd {
	return func() tea.Msg {
		result, err := v.vc.sdk.Boxes().List(v.vc.ctx)
		if err != nil {
			return errMsg{err}
		}
		var sdkBoxes []generated.Box
		if result != nil {
			sdkBoxes = *result
		}
		sources := make([]mail.Source, 0, len(sdkBoxes)+1)
		for _, box := range sdkBoxes {
			sources = append(sources, mail.ListedBoxSource(box))
		}
		sources = append(sources, mail.SentSource())

		folders, folderErr := internalfolders.List(v.vc.ctx, v.vc.sdk)
		if folderErr == nil {
			for _, label := range folders {
				sources = append(sources, mail.Source{Kind: mail.KindFolder, ID: label.ID, Name: label.Name, AppURL: label.AppURL})
			}
		}
		collections, collectionErr := v.vc.sdk.Collections().List(v.vc.ctx)
		if collectionErr == nil && collections != nil {
			for _, collection := range *collections {
				sources = append(sources, mail.Source{Kind: mail.KindCollection, ID: collection.Id, Name: collection.Name, AppURL: collection.AppUrl})
			}
		}
		message := mailSourcesLoadedMsg{requestID: requestID, sources: sources, folderErr: folderErr, collectionErr: collectionErr}
		if screener, err := v.vc.sdk.Clearances().Summary(v.vc.ctx); err == nil && screener != nil {
			message.screenerCount = int(screener.PendingClearancesCount)
			message.screenerStream = screener.SignedStreamName
		}
		return message
	}
}

func (v *mailView) refreshScreenerCount() tea.Cmd {
	return func() tea.Msg {
		summary, err := v.vc.sdk.Clearances().Summary(v.vc.ctx)
		if err != nil {
			return screenerCountLoadedMsg{err: err}
		}
		if summary == nil {
			return screenerCountLoadedMsg{}
		}
		return screenerCountLoadedMsg{
			count:          int(summary.PendingClearancesCount),
			screenerStream: summary.SignedStreamName,
		}
	}
}

func (v *mailView) fetchPostings(ctx context.Context, requestID uint64, source mail.Source, page string) tea.Cmd {
	return func() tea.Msg {
		postings, nextPage, err := v.readPostingsPage(ctx, source, page)
		return postingsLoadedMsg{
			requestID: requestID, boxID: source.ID, sourceKind: source.Kind,
			postings: postings, nextPage: nextPage, err: err,
		}
	}
}

// fetchMorePostings reads the page below the list, in the growing lane and without the
// spinner: what the reader is looking at is already on screen.
func (v *mailView) fetchMorePostings(ctx context.Context, requestID uint64, source mail.Source, page string) tea.Cmd {
	return func() tea.Msg {
		postings, nextPage, err := v.readPostingsPage(ctx, source, page)
		return postingsAppendedMsg{
			requestID: requestID, boxID: source.ID, sourceKind: source.Kind,
			postings: postings, nextPage: nextPage, err: err,
		}
	}
}

// fetchBoxRefresh re-reads the top page of a box for the live update. It reads that and
// nothing else: the pages the reader scrolled down to, a search and a thread all stay as
// they were.
func (v *mailView) fetchBoxRefresh(ctx context.Context, requestID uint64, source mail.Source) tea.Cmd {
	return func() tea.Msg {
		postings, nextPage, err := v.readPostingsPage(ctx, source, "")
		return postingsRefreshedMsg{
			requestID: requestID, boxID: source.ID, sourceKind: source.Kind,
			postings: postings, nextPage: nextPage, err: err,
		}
	}
}

// readPostingsPage reads one page of a source and answers the cursor for the page after
// it, empty once the source has nothing more to give. An empty page reads the first one.
// Which endpoint that is is internal/mail's business: a box is read on its own route,
// where HEY's ordering for it lives.
func (v *mailView) readPostingsPage(ctx context.Context, source mail.Source, page string) ([]mail.Posting, string, error) {
	read, err := mail.ReadPage(ctx, v.vc.sdk, source, page)
	if err != nil {
		return nil, "", err
	}
	return mail.Postings(read.Postings), read.Cursor, nil
}

func (v *mailView) fetchSearchResults(ctx context.Context, requestID uint64, query string, page int) tea.Cmd {
	return func() tea.Msg {
		postings, nextPage, err := v.readSearchPage(ctx, query, page)
		return searchResultsLoadedMsg{requestID: requestID, query: query, postings: postings, nextPage: nextPage, err: err}
	}
}

// fetchMoreSearchResults reads the page of matches below the ones on screen, in the growing
// lane and without the spinner.
func (v *mailView) fetchMoreSearchResults(ctx context.Context, requestID uint64, query string, page int) tea.Cmd {
	return func() tea.Msg {
		postings, nextPage, err := v.readSearchPage(ctx, query, page)
		return searchResultsAppendedMsg{requestID: requestID, query: query, postings: postings, nextPage: nextPage, err: err}
	}
}

// readSearchPage reads one page of matches and answers the number of the page after it,
// zero once the search has nothing more to give. Search numbers its pages where a box
// cursors them, so this is a page number rather than a token.
func (v *mailView) readSearchPage(ctx context.Context, query string, page int) ([]mail.Posting, int, error) {
	results, err := v.vc.sdk.Search().SearchPage(ctx, hey.SearchParams{Query: query, Page: max(page, 1)})
	if err != nil {
		return nil, 0, err
	}
	var matches []generated.SearchMatch
	if results != nil && results.Result != nil {
		matches = results.Result.Matches
	}
	postings := make([]mail.Posting, 0, len(matches))
	for _, match := range matches {
		postings = append(postings, searchMatchToPosting(match))
	}
	nextPage := 0
	if results != nil {
		nextPage = results.NextPage
	}
	return postings, nextPage, nil
}

func (v *mailView) fetchBundle(ctx context.Context, requestID uint64, boxID, postingID int64) tea.Cmd {
	return func() tea.Msg {
		postings, title, nextPage, err := v.readBundlePage(ctx, postingID, "")
		return bundleLoadedMsg{requestID: requestID, boxID: boxID, postingID: postingID, title: title, postings: postings, nextPage: nextPage, err: err}
	}
}

// fetchMoreBundlePostings reads the page of the bundle below the ones on screen, in the
// growing lane and without the spinner.
func (v *mailView) fetchMoreBundlePostings(ctx context.Context, requestID uint64, postingID int64, cursor string) tea.Cmd {
	return func() tea.Msg {
		postings, _, nextPage, err := v.readBundlePage(ctx, postingID, cursor)
		return bundleAppendedMsg{requestID: requestID, postingID: postingID, postings: postings, nextPage: nextPage, err: err}
	}
}

// readBundlePage reads one page of the unseen threads a bundle posting groups, titled
// the way the web app titles its bundle view.
func (v *mailView) readBundlePage(ctx context.Context, postingID int64, cursor string) ([]mail.Posting, string, string, error) {
	page, err := v.vc.sdk.Postings().BundleUnseenPage(ctx, postingID, cursor)
	if err != nil {
		return nil, "", "", err
	}
	return mail.Postings(page.Postings), "New from " + terminal.SanitizeLine(page.Contact.Name), page.NextPage, nil
}

func (v *mailView) fetchSeenPostings(ctx context.Context, requestID uint64) tea.Cmd {
	return func() tea.Msg {
		postings, nextPage, err := v.readSeenPage(ctx, "")
		return seenLoadedMsg{requestID: requestID, postings: postings, nextPage: nextPage, err: err}
	}
}

// fetchMoreSeenPostings reads the page of seen threads below the ones on screen, in the
// growing lane and without the spinner.
func (v *mailView) fetchMoreSeenPostings(ctx context.Context, requestID uint64, cursor string) tea.Cmd {
	return func() tea.Msg {
		postings, nextPage, err := v.readSeenPage(ctx, cursor)
		return seenAppendedMsg{requestID: requestID, postings: postings, nextPage: nextPage, err: err}
	}
}

// readSeenPage reads one page of the Imbox's Previously Seen threads on their own
// route, where HEY orders them by when they were seen.
func (v *mailView) readSeenPage(ctx context.Context, cursor string) ([]mail.Posting, string, error) {
	page, err := mail.ReadSeenPage(ctx, v.vc.sdk, cursor)
	if err != nil {
		return nil, "", err
	}
	return mail.Postings(page.Postings), page.Cursor, nil
}

func (v *mailView) fetchContactThreads(ctx context.Context, requestID uint64, boxID, contactID int64) tea.Cmd {
	return func() tea.Msg {
		postings, title, nextPage, err := v.readContactThreadsPage(ctx, contactID, "")
		return bundleLoadedMsg{requestID: requestID, boxID: boxID, contactID: contactID, title: title, postings: postings, nextPage: nextPage, err: err}
	}
}

// fetchMoreContactThreads reads the page of the contact's threads below the ones on
// screen, in the growing lane and without the spinner.
func (v *mailView) fetchMoreContactThreads(ctx context.Context, requestID uint64, contactID int64, cursor string) tea.Cmd {
	return func() tea.Msg {
		postings, _, nextPage, err := v.readContactThreadsPage(ctx, contactID, cursor)
		return bundleAppendedMsg{requestID: requestID, contactID: contactID, postings: postings, nextPage: nextPage, err: err}
	}
}

// readContactThreadsPage reads one page of the threads a contact is on, titled with
// HEY's own heading for the list.
func (v *mailView) readContactThreadsPage(ctx context.Context, contactID int64, cursor string) ([]mail.Posting, string, string, error) {
	page, err := v.vc.sdk.Contacts().ThreadsPage(ctx, contactID, cursor)
	if err != nil {
		return nil, "", "", err
	}
	title := terminal.SanitizeLine(page.Contact.EntriesTitle)
	if title == "" {
		title = "All threads with " + terminal.SanitizeLine(page.Contact.Name)
	}
	return mail.Postings(page.Contact.Postings), title, page.NextPage, nil
}

// tuiThreadLimits is what the TUI reads a thread within: threadload's defaults, at the
// TUI's own concurrency.
var tuiThreadLimits = func() threadload.Limits {
	limits := threadload.DefaultLimits
	limits.Concurrency = maxConcurrentMessageFetches
	return limits
}()

type tuiCachedThreadSource struct {
	threadload.Source
	view      *mailView
	accountID int64
}

func (s tuiCachedThreadSource) Message(ctx context.Context, entryID int64) (*generated.Message, error) {
	fetch := func(ctx context.Context) (*generated.Message, error) {
		return s.Source.Message(ctx, entryID)
	}
	message, _, err := s.view.vc.messageReader.Message(ctx, s.accountID, entryID, fetch)
	return message, err
}

func (v *mailView) threadSource(ctx context.Context, topicID int64) (threadload.Source, error) {
	source := threadload.NewSDKSource(v.vc.sdk)
	if v.vc.messageReader == nil {
		return source, nil
	}
	accountID, scoped := v.vc.sdk.AccountID()
	if !scoped || accountID <= 0 {
		topic, err := v.vc.sdk.Topics().Get(ctx, topicID)
		if err != nil {
			return nil, err
		}
		if topic == nil || topic.AccountId <= 0 {
			return nil, fmt.Errorf("topic %d did not identify its mail account", topicID)
		}
		accountID = topic.AccountId
	}
	return tuiCachedThreadSource{Source: source, view: v, accountID: accountID}, nil
}

// fetchTopic reads a whole thread through threadload — every page of the index, every
// body within the limits — and then its inline images within the image budget. A
// thread read only in part is shown with a notice rather than refused: the reader is
// looking at it, and can see what is missing.
func (v *mailView) fetchTopic(ctx context.Context, requestID uint64, boxID, topicID, postingID int64, title string) tea.Cmd {
	return v.fetchTopicEntry(ctx, requestID, boxID, topicID, postingID, 0, title)
}

func (v *mailView) fetchTopicEntry(ctx context.Context, requestID uint64, boxID, topicID, postingID, targetEntryID int64, title string) tea.Cmd {
	return func() tea.Msg {
		source, err := v.threadSource(ctx, topicID)
		if err != nil {
			return topicLoadedMsg{requestID: requestID, boxID: boxID, topicID: topicID, title: title, err: err}
		}
		accountID := int64(0)
		if cached, ok := source.(tuiCachedThreadSource); ok {
			accountID = cached.accountID
		}
		thread, err := threadload.Load(ctx, source, threadload.Request{
			TopicID: topicID,
			Hydrate: true,
			Limits:  tuiThreadLimits,
		})
		if err != nil {
			return topicLoadedMsg{requestID: requestID, boxID: boxID, topicID: topicID, title: title, err: err}
		}
		if len(thread.Entries) == 0 {
			return topicLoadedMsg{requestID: requestID, boxID: boxID, topicID: topicID, title: title, err: fmt.Errorf("topic %d returned no data", topicID)}
		}

		entries := make([]mail.Entry, len(thread.Entries))
		var attachments []messageAttachment
		var imageURLs []string
		// Only a terminal that can draw the images pays for finding them.
		wantImages := v.vc.imageRenderer.protocol() == imageProtocolKitty && v.vc.imageFetcher != nil
		for i, loaded := range thread.Entries {
			entries[i] = mail.LoadedEntry(loaded)
			if loaded.Message == nil {
				continue
			}
			for position, attachment := range htmlutil.ExtractAttachments(loaded.Message.Content) {
				attachments = append(attachments, messageAttachment{
					ID:          fmt.Sprintf("%d:%d", loaded.Entry.Id, position+1),
					MessageID:   loaded.Entry.Id,
					Filename:    attachment.Filename,
					ContentType: attachment.ContentType,
					ByteSize:    attachment.ByteSize,
					URL:         attachment.URL,
				})
			}
			if wantImages {
				imageURLs = append(imageURLs, extractImageURLs(loaded.Message.Content)...)
			}
			// The loader's copy is released once the entry has what it shows.
			thread.Entries[i].Message = nil
		}

		var images [][]byte
		if wantImages {
			images = newImageBudget().fetchImages(ctx, v.vc.imageFetcher, imageURLs)
		}
		if title == "" {
			title = entries[0].Summary
		}

		return topicLoadedMsg{
			requestID:     requestID,
			boxID:         boxID,
			topicID:       topicID,
			postingID:     postingID,
			targetEntryID: targetEntryID,
			accountID:     accountID,
			title:         title,
			entries:       entries,
			attachments:   attachments,
			images:        images,
			notice:        thread.Notice(tuiThreadLimits),
			complete:      thread.Complete(),
		}
	}
}

func hydrateTopicMessages(topic generated.Topic, messages []generated.Message) ([]mail.Entry, []messageAttachment) {
	entries := make([]mail.Entry, min(len(topic.Entries), len(messages)))
	var attachments []messageAttachment
	for i := range entries {
		entry := topic.Entries[i]
		entries[i] = mail.NewEntry(entry, messages[i])
		for position, attachment := range htmlutil.ExtractAttachments(messages[i].Content) {
			attachments = append(attachments, messageAttachment{
				ID:          fmt.Sprintf("%d:%d", entry.Id, position+1),
				MessageID:   entry.Id,
				Filename:    attachment.Filename,
				ContentType: attachment.ContentType,
				ByteSize:    attachment.ByteSize,
				URL:         attachment.URL,
			})
		}
	}
	return entries, attachments
}

func (v *mailView) readMessage(ctx context.Context, accountID, messageID int64) (*generated.Message, error) {
	fetch := func(ctx context.Context) (*generated.Message, error) {
		return v.vc.sdk.Messages().Get(ctx, messageID)
	}
	if v.vc.messageReader == nil || accountID <= 0 {
		return fetch(ctx)
	}
	message, _, err := v.vc.messageReader.Message(ctx, accountID, messageID, fetch)
	return message, err
}

// --- Entry rendering ---

// renderEntries renders the thread's messages and returns the content along
// with the line each message header starts on, for message jumps.
func (v *mailView) renderEntries(entries []mail.Entry) (string, []int) {
	document, offsets := v.buildReaderDocumentFor(entries, "", nil)
	return document.content, offsets
}

func (v *mailView) buildReaderDocument() (readerDocument, []int) {
	document, offsets := v.buildReaderDocumentFor(v.entries, v.topicName, v.topicFolders)
	document.content += v.imageContent
	return document, offsets
}

func (v *mailView) buildReaderDocumentFor(entries []mail.Entry, subject string, folders []mail.Folder) (readerDocument, []int) {
	var b readerDocumentBuilder
	offsets := make([]int, 0, len(entries))
	sepWidth := max(v.vc.width-4, 40)
	sep := v.vc.styles.separator.Render(strings.Repeat("─", sepWidth))

	if subject = terminal.SanitizeLine(subject); subject != "" {
		centered := lipgloss.NewStyle().Width(sepWidth).Align(lipgloss.Center).Foreground(colorBright).Bold(true).
			Render(truncateStr(subject, sepWidth))
		b.write(centered, true)
		b.write("\n", false)
	}
	if badges, _ := renderLabelBadges(folders, sepWidth, lipgloss.NewStyle().Foreground(colorPrimary)); badges != "" {
		b.write(badges, true)
		b.write("\n", false)
	}
	if subject != "" || len(folders) > 0 {
		b.write("\n", false)
	}
	for i, entry := range entries {
		if i > 0 {
			b.write(sep+"\n", false)
		}
		offsets = append(offsets, b.line)

		from := entry.Creator.Name
		if entry.AlternativeSenderName != "" {
			from = entry.AlternativeSenderName
		}
		address := entry.Creator.EmailAddress
		if from == "" {
			from, address = address, ""
		}
		if address != "" {
			from += " <" + address + ">"
		}
		b.write(v.vc.styles.entryFrom.Render(terminal.SanitizeLine(from)), true)
		b.write("  "+v.vc.styles.entryDate.Render(formatDisplayDateTime(entry.CreatedAt))+"\n", false)
		if entry.Summary != "" {
			b.write("\n", false)
			b.write(terminal.SanitizeLine(entry.Summary)+"\n", true)
		}
		switch {
		case !entry.Body.IsEmpty():
			b.write("\n", false)
			b.write(v.vc.styles.entryBody.Render(markdown.RenderReader(entry.Body, sepWidth))+"\n", true)
		case entry.BodyState == string(threadload.StateOverLimit), entry.BodyState == string(threadload.StateFailed):
			b.write("\n"+v.vc.styles.entryDate.Render("(body not read: "+entry.BodyState+")")+"\n", false)
		}
		entryAttachments := attachmentsForMessage(v.attachments, entry.ID)
		if len(entryAttachments) > 0 {
			selected := selectedAttachmentForMessage(v.attachments, v.attachmentCursor, entry.ID)
			b.write("\n╭─ Attachments\n", false)
			for index, attachment := range entryAttachments {
				marker := " "
				if index == selected {
					marker = "›"
				}
				b.write(fmt.Sprintf("│ %s %d. ", marker, index+1), false)
				b.write(terminal.SanitizeLine(attachment.Filename), true)
				b.write("\n", false)
				contentType := terminal.SanitizeLine(attachment.ContentType)
				if contentType == "" {
					contentType = "unknown type"
				}
				b.write(fmt.Sprintf("│     %s · %s\n", contentType, formatAttachmentSize(attachment.ByteSize)), false)
			}
			b.write("╰─\n", false)
		}
		b.write("\n", false)
	}

	return b.document(), offsets
}
