package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/basecamp/hey-cli/internal/mail"
	"github.com/basecamp/hey-cli/internal/tuikeymap"
)

func indexedPostings(count int) []mail.Posting {
	postings := make([]mail.Posting, count)
	for i := range postings {
		postings[i] = mail.Posting{
			ID:      int64(i + 1),
			Name:    fmt.Sprintf("Thread %d", i+1),
			Creator: mail.Contact{Name: fmt.Sprintf("Sender %d", i+1)},
			Seen:    true,
		}
	}
	return postings
}

func TestContentListRendersVisibleIndices(t *testing.T) {
	list := contentList{hideSeenState: true}
	list.setPostings(indexedPostings(12))
	list.setSize(80, 30)

	view := stripANSI(list.view())
	for _, want := range []string{" 1  Thread 1", " 9  Thread 9", "10  Thread 10", "12  Thread 12"} {
		if !strings.Contains(view, want) {
			t.Errorf("indexed list is missing %q:\n%s", want, view)
		}
	}
}

func TestContentListIndicesDoNotCountSectionHeadings(t *testing.T) {
	list := contentList{}
	list.setPostings([]mail.Posting{
		{ID: 1, Name: "Unseen thread"},
		{ID: 2, Name: "Seen thread", Seen: true},
	})
	list.setSize(80, 10)

	view := stripANSI(list.view())
	for _, want := range []string{"New for You", "1  Unseen thread", "Previously Seen", "2  Seen thread"} {
		if !strings.Contains(view, want) {
			t.Errorf("sectioned list is missing %q:\n%s", want, view)
		}
	}
}

func TestContentListIndicesUseTheReachableCoverProjection(t *testing.T) {
	list := contentList{}
	list.setPostings([]mail.Posting{
		{ID: 1, Name: "Needs attention"},
		{ID: 2, Name: "Already read", Seen: true},
		{ID: 3, Name: "Also read", Seen: true},
	})
	list.setSize(80, 12)
	list.setCover(coverGrid)

	view := stripANSI(list.view())
	if list.visibleCount() != 1 || !strings.Contains(view, "1  Needs attention") {
		t.Fatalf("covered projection = %d rows:\n%s", list.visibleCount(), view)
	}
	if strings.Contains(view, "2  Already read") || strings.Contains(view, "3  Also read") {
		t.Errorf("covered rows received visible indices:\n%s", view)
	}
}

func TestContentListIndexColumnGrowsAndHidesAtNarrowWidths(t *testing.T) {
	list := contentList{hideSeenState: true}
	list.setPostings(indexedPostings(100))
	list.setSize(80, 4)
	list.moveToBottom()

	wide := stripANSI(list.view())
	if !strings.Contains(wide, "100  Thread 100") {
		t.Errorf("three-digit visible count did not grow the index column:\n%s", wide)
	}

	list.setSize(indexedListMinWidth-1, 4)
	if list.showsIndices() {
		t.Fatal("narrow list should hide its index column")
	}
	narrow := stripANSI(list.view())
	if strings.Contains(narrow, "100  Thread 100") {
		t.Errorf("narrow list still rendered an index:\n%s", narrow)
	}

	list.setSize(indexedListMinWidth, 4)
	if !list.showsIndices() {
		t.Fatal("the tested minimum width should render indices")
	}
}

func TestContentListPageMovementUsesRenderedRows(t *testing.T) {
	postings := indexedPostings(9)
	postings[0].BubbledUp = true
	postings[0].Seen = false
	postings[1].BubbledUp = true
	postings[1].Seen = false
	for i := 2; i < 6; i++ {
		postings[i].Seen = false
	}

	list := contentList{}
	list.setPostings(postings)
	list.setSize(80, 7)
	list.moveToVisible(1)
	beforeRow := list.postingRowFrom(list.scrollOff, list.cursor)

	list.pageDown()
	if list.scrollOff != 2 || list.cursor != 3 {
		t.Fatalf("page down = scroll %d cursor %d, want scroll 2 cursor 3", list.scrollOff, list.cursor)
	}
	if afterRow := list.postingRowFrom(list.scrollOff, list.cursor); afterRow != beforeRow {
		t.Errorf("selected row moved from screen row %d to %d", beforeRow, afterRow)
	}

	list.pageUp()
	if list.scrollOff != 0 || list.cursor != 1 {
		t.Errorf("page up = scroll %d cursor %d, want the original place", list.scrollOff, list.cursor)
	}
}

func TestMailListNavigationDefaultsAndAliases(t *testing.T) {
	view := mailWithPostings()
	view.postingList.hideSeenState = true
	view.postingList.setPostings(indexedPostings(6))
	view.postingList.setSize(80, 6)

	for _, key := range []string{"j", "down"} {
		view.HandleContentKey(keyPress(key))
	}
	if view.postingList.cursor != 2 {
		t.Fatalf("j/down cursor = %d, want 2", view.postingList.cursor)
	}
	for _, key := range []string{"k", "up"} {
		view.HandleContentKey(keyPress(key))
	}
	if view.postingList.cursor != 0 {
		t.Fatalf("k/up cursor = %d, want 0", view.postingList.cursor)
	}

	view.HandleContentKey(keyPress("G"))
	if view.postingList.cursor != 5 {
		t.Errorf("G cursor = %d, want loaded bottom 5", view.postingList.cursor)
	}
	view.HandleContentKey(keyPress("g"))
	if view.postingList.cursor != 0 {
		t.Errorf("g cursor = %d, want top", view.postingList.cursor)
	}
}

func TestMailListPageAndHalfPageKeysMoveByRenderedRows(t *testing.T) {
	view := mailWithPostings()
	view.postingList.hideSeenState = true
	view.postingList.setPostings(indexedPostings(10))
	view.postingList.setSize(80, 7)

	view.HandleContentKey(keyPress("pgdown"))
	if view.postingList.scrollOff != 3 || view.postingList.cursor != 3 {
		t.Fatalf("page down = scroll %d cursor %d, want 3/3", view.postingList.scrollOff, view.postingList.cursor)
	}
	view.HandleContentKey(keyPress("pgup"))
	if view.postingList.scrollOff != 0 || view.postingList.cursor != 0 {
		t.Fatalf("page up = scroll %d cursor %d, want 0/0", view.postingList.scrollOff, view.postingList.cursor)
	}
	view.HandleContentKey(keyPress("ctrl+d"))
	if view.postingList.scrollOff != 1 || view.postingList.cursor != 1 {
		t.Fatalf("half page down = scroll %d cursor %d, want 1/1", view.postingList.scrollOff, view.postingList.cursor)
	}
	view.HandleContentKey(keyPress("ctrl+u"))
	if view.postingList.scrollOff != 0 || view.postingList.cursor != 0 {
		t.Errorf("half page up = scroll %d cursor %d, want 0/0", view.postingList.scrollOff, view.postingList.cursor)
	}
}

func TestMailListLoadedBottomFetchesExactlyOnePageAndKeepsItsPosting(t *testing.T) {
	view := mailWithPostings()
	view.postingList.hideSeenState = true
	view.postingList.setPostings(indexedPostings(8))
	view.postingList.setSize(80, 4)
	view.postingPaging.read(postingIDs(view.postingList.postings), "cursor-2")

	if cmd := view.HandleContentKey(keyPress("G")); cmd == nil {
		t.Fatal("G at a list with another page should request it")
	}
	oldBottomID := view.postingList.selectedPosting().ID
	requestID := view.moreRequestID

	cmd, consumed := view.Update(postingsAppendedMsg{
		requestID:  requestID,
		boxID:      view.currentBoxID(),
		sourceKind: view.currentSourceKind(),
		nextPage:   "cursor-3",
		postings: []mail.Posting{
			{ID: 9, Name: "Thread 9", Seen: true},
			{ID: 10, Name: "Thread 10", Seen: true},
		},
	})
	if !consumed || cmd != nil {
		t.Fatal("the page requested by G should append without chaining another request")
	}
	if selected := view.postingList.selectedPosting(); selected == nil || selected.ID != oldBottomID {
		t.Errorf("cursor left old bottom %d after append: %+v", oldBottomID, selected)
	}
	if view.postingPaging.nextPage != "cursor-3" || view.postingPaging.loading {
		t.Errorf("paging after G append = next %q loading %v", view.postingPaging.nextPage, view.postingPaging.loading)
	}

	if cmd := view.HandleContentKey(keyPress("G")); cmd == nil {
		t.Fatal("a second G should move to the new bottom and request one more page")
	}
	if selected := view.postingList.selectedPosting(); selected == nil || selected.ID != 10 {
		t.Errorf("second G selected %+v, want new bottom 10", selected)
	}
}

func TestMailListLoadedBottomAdoptsAnAutomaticPageWithoutChaining(t *testing.T) {
	view := mailWithPostings()
	view.postingList.hideSeenState = true
	view.postingList.setPostings(indexedPostings(2))
	view.postingPaging.read(postingIDs(view.postingList.postings), "cursor-2")
	view.postingPaging.loading = true
	view.moreReason = moreRequestAutomatic
	view.moreRequestID = 7

	if cmd := view.HandleContentKey(keyPress("G")); cmd != nil {
		t.Fatal("G should adopt rather than duplicate the page already on its way")
	}
	if view.moreReason != moreRequestLoadedBottom {
		t.Fatalf("adopted page reason = %v, want loaded bottom", view.moreReason)
	}
	cmd, consumed := view.Update(postingsAppendedMsg{
		requestID:  7,
		boxID:      view.currentBoxID(),
		sourceKind: view.currentSourceKind(),
		nextPage:   "cursor-3",
		postings:   []mail.Posting{{ID: 3, Name: "Thread 3", Seen: true}},
	})
	if !consumed || cmd != nil {
		t.Fatal("the automatic page adopted by G should not chain another read")
	}
}

func TestSearchListLoadedBottomUsesItsNumberedPageLane(t *testing.T) {
	view := mailWithPostings()
	view.searchActive = true
	view.searchQuery = "quarterly planning"
	view.searchList.setPostings(indexedPostings(4))
	view.searchList.setSize(80, 4)
	view.searchNextPage = 2

	if cmd := view.HandleContentKey(keyPress("G")); cmd == nil {
		t.Fatal("G in search results should request the next numbered page")
	}
	oldBottomID := view.searchList.selectedPosting().ID
	requestID := view.searchMoreID
	cmd, consumed := view.Update(searchResultsAppendedMsg{
		requestID: requestID,
		query:     view.searchQuery,
		nextPage:  3,
		postings:  []mail.Posting{{ID: 5, Name: "Thread 5", Seen: true}},
	})
	if !consumed || cmd != nil {
		t.Fatal("the numbered page requested by G should not chain another read")
	}
	if selected := view.searchList.selectedPosting(); selected == nil || selected.ID != oldBottomID {
		t.Errorf("search cursor left old bottom %d: %+v", oldBottomID, selected)
	}
	if view.searchNextPage != 3 || view.searchLoadingMore {
		t.Errorf("search paging = next %d loading %v", view.searchNextPage, view.searchLoadingMore)
	}
}

func TestSearchLoadedBottomAdoptsAnAutomaticPageWithoutChaining(t *testing.T) {
	view := mailWithPostings()
	view.searchActive = true
	view.searchQuery = "quarterly planning"
	view.searchList.setPostings(indexedPostings(2))
	view.searchNextPage = 2
	view.searchLoadingMore = true
	view.searchMoreReason = moreRequestAutomatic
	view.searchMoreID = 9

	if cmd := view.HandleContentKey(keyPress("G")); cmd != nil {
		t.Fatal("G should adopt rather than duplicate the search page already on its way")
	}
	if view.searchMoreReason != moreRequestLoadedBottom {
		t.Fatalf("adopted search page reason = %v, want loaded bottom", view.searchMoreReason)
	}
	cmd, consumed := view.Update(searchResultsAppendedMsg{
		requestID: 9,
		query:     view.searchQuery,
		nextPage:  3,
		postings:  []mail.Posting{{ID: 3, Name: "Thread 3", Seen: true}},
	})
	if !consumed || cmd != nil {
		t.Fatal("the automatic search page adopted by G should not chain another read")
	}
}

func TestMailListHeaderCannotPushTheCursorBelowTheScreen(t *testing.T) {
	view := mailWithPostings()
	view.postingList.hideSeenState = true
	view.postingList.setPostings(indexedPostings(5))
	view.vc.width = 80
	view.vc.height = 6
	view.Resize(80, 6)
	view.postingList.moveToBottom()
	view.screenerCount = 1 // the invitation and its spacer consume two content rows

	rendered := stripANSI(view.View())
	if !strings.Contains(rendered, "Thread 5") || !strings.Contains(rendered, "│") {
		t.Errorf("bottom cursor was pushed underneath the footer:\n%s", rendered)
	}
	if view.postingList.scrollOff != 3 {
		t.Errorf("list scrolled from %d, want 3 after reserving the header rows", view.postingList.scrollOff)
	}

	view.postingList.growPostings([]mail.Posting{{ID: 6, Name: "Fetched thread", Seen: true}})
	view.postingList.moveDown()
	rendered = stripANSI(view.View())
	if selected := view.postingList.selectedPosting(); selected == nil || selected.ID != 6 || !strings.Contains(rendered, "Fetched thread") {
		t.Errorf("cursor moved onto a fetched row below the screen: selected=%+v\n%s", selected, rendered)
	}
}

func TestMailListStatusRemainsWhenIndicesAreHidden(t *testing.T) {
	view := mailWithPostings()
	view.Resize(indexedListMinWidth-1, 10)
	if view.postingList.showsIndices() {
		t.Fatal("test requires hidden row indices")
	}
	if got := view.Status(); got != "1/2" {
		t.Errorf("narrow status = %q, want 1/2", got)
	}
	view.postingList.moveDown()
	view.postingPaging.loading = true
	if got := view.Status(); got != "2/2 · loading more…" {
		t.Errorf("loading status = %q", got)
	}
}

func TestMailListMembershipRetryNoticeUsesResolvedNonconflictingKeys(t *testing.T) {
	view := mailWithPostings()
	view.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionMailListLabels:      {"z"},
		tuikeymap.ActionMailListCollections: {"Z"},
	})
	view.folderDiscoveryErr = "labels unavailable"
	view.collectionDiscoveryErr = "collections unavailable"
	view.updateSourceDiscoveryNotice()

	if !strings.Contains(view.notice, "press z or Z to retry") {
		t.Errorf("remapped retry notice = %q", view.notice)
	}
}

func TestMailListNavigationHelpUsesResolvedAliases(t *testing.T) {
	view := mailWithPostings()
	view.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionMailListPageDown:         {"]", "pgdown"},
		tuikeymap.ActionMailListGotoLoadedBottom: {"end"},
	})

	bindings := view.HelpBindings()
	if !hasHelpBinding(bindings, "]/pgdown") || !hasHelpBinding(bindings, "end") {
		t.Errorf("list help does not reflect navigation remaps: %v", bindings)
	}
	view.HandleContentKey(keyPress("end"))
	if view.postingList.cursor != view.postingList.visibleCount()-1 {
		t.Error("remapped loaded-bottom key did not move the cursor")
	}
}
