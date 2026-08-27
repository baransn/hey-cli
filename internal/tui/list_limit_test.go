package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/basecamp/hey-cli/internal/mail"
	"github.com/basecamp/hey-cli/internal/tuikeymap"
)

func limitPosting() mail.Posting {
	return mail.Posting{
		ID:                    20,
		Name:                  "Quarterly Invoice",
		Summary:               "Payment approved yesterday",
		AlternativeSenderName: "Alice Accounts",
		CreatedAt:             time.Date(2026, time.August, 19, 23, 30, 0, 0, time.UTC),
		Creator:               mail.Contact{Name: "Bob Builder", EmailAddress: "bob@example.com"},
		Folders:               []mail.Folder{{ID: 1, Name: "Receipts"}},
		Collections:           []mail.Collection{{ID: 2, Name: "Finance Records"}},
	}
}

func TestListLimitMatchesEveryMetadataField(t *testing.T) {
	posting := limitPosting()
	tests := []struct {
		name  string
		field listLimitField
		query string
		want  bool
	}{
		{"subject case insensitive", listLimitSubject, "quarterly INVOICE", true},
		{"subject AND terms", listLimitSubject, "invoice quarterly", true},
		{"subject missing term", listLimitSubject, "invoice overdue", false},
		{"alternative sender", listLimitSender, "alice accounts", true},
		{"creator name", listLimitSender, "bob builder", true},
		{"creator address", listLimitSender, "BOB@example.com", true},
		{"summary", listLimitSummary, "approved yesterday", true},
		{"date", listLimitDate, formatDisplayDate(posting.CreatedAt), true},
		{"labels", listLimitLabels, "receipts", true},
		{"collections", listLimitCollections, "finance records", true},
		{"all crosses fields", listLimitAll, "invoice alice receipts finance", true},
		{"all still requires every term", listLimitAll, "invoice secret-body-word", false},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			limit := listLimit{field: testCase.field, query: testCase.query}
			if got := limit.matches(posting); got != testCase.want {
				t.Errorf("matches = %v, want %v", got, testCase.want)
			}
		})
	}
}

func TestListLimitSubjectFallbacks(t *testing.T) {
	posting := mail.Posting{Summary: "Fallback summary", Creator: mail.Contact{Name: "Alice Example"}}
	if !((listLimit{field: listLimitSubject, query: "fallback"}).matches(posting)) {
		t.Error("subject did not fall back to the summary")
	}
	posting.Summary = ""
	if !((listLimit{field: listLimitSubject, query: "alice"}).matches(posting)) {
		t.Error("subject did not fall back to the creator")
	}
}

func TestListLimitFieldCycleWrapsBothDirections(t *testing.T) {
	field := listLimitSubject
	for _, want := range listLimitFields[1:] {
		field = cycleListLimitField(field, 1)
		if field != want {
			t.Fatalf("forward field = %q, want %q", field, want)
		}
	}
	if got := cycleListLimitField(listLimitAll, 1); got != listLimitSubject {
		t.Errorf("forward wrap = %q, want subject", got)
	}
	if got := cycleListLimitField(listLimitSubject, -1); got != listLimitAll {
		t.Errorf("backward wrap = %q, want all", got)
	}
}

func TestListLimitProjectionRenumbersAndPreservesCursor(t *testing.T) {
	list := contentList{hideSeenState: true, width: 80, height: 10}
	list.setPostings([]mail.Posting{
		{ID: 1, Name: "Invoice one", Seen: true},
		{ID: 2, Name: "Unrelated", Seen: true},
		{ID: 3, Name: "Invoice three", Seen: true},
	})
	list.moveToVisible(2)
	list.setLimit(listLimit{field: listLimitSubject, query: "invoice"})

	if list.visibleCount() != 2 || list.cursor != 1 {
		t.Fatalf("projection count/cursor = %d/%d, want 2/1", list.visibleCount(), list.cursor)
	}
	if got := list.rawIndexForVisible(1); got != 2 {
		t.Errorf("visible position 1 maps to raw %d, want 2", got)
	}
	if selected := list.selectedPosting(); selected == nil || selected.ID != 3 {
		t.Errorf("cursor did not stay on posting 3: %+v", selected)
	}
	rendered := stripANSI(list.view())
	if !strings.Contains(rendered, "1  Invoice one") || !strings.Contains(rendered, "2  Invoice three") || strings.Contains(rendered, "3  ") {
		t.Errorf("filtered indices were not renumbered:\n%s", rendered)
	}
}

func TestListLimitClampsToNearestVisibleRow(t *testing.T) {
	list := contentList{hideSeenState: true, width: 80, height: 10}
	list.setPostings([]mail.Posting{
		{ID: 1, Name: "Invoice one"},
		{ID: 2, Name: "Other"},
		{ID: 3, Name: "Invoice three"},
	})
	list.moveToVisible(1)
	list.setLimit(listLimit{field: listLimitSubject, query: "invoice"})
	if selected := list.selectedPosting(); selected == nil || selected.ID != 3 {
		t.Errorf("nearest visible cursor = %+v, want posting 3", selected)
	}
}

func TestListLimitKeepsSelectionsHiddenByTheProjection(t *testing.T) {
	list := contentList{hideSeenState: true}
	list.setPostings([]mail.Posting{{ID: 1, Name: "Invoice"}, {ID: 2, Name: "Travel"}})
	list.moveToVisible(1)
	list.toggleSelected()
	list.setLimit(listLimit{field: listLimitSubject, query: "invoice"})

	if got := list.selectedIDs(); len(got) != 1 || got[0] != 2 {
		t.Fatalf("hidden selection = %v, want [2]", got)
	}
	list.setLimit(listLimit{})
	list.moveToVisible(1)
	if _, selected := list.selected[2]; !selected {
		t.Error("clearing the limit lost the hidden selection")
	}
}

func TestListLimitAndCoverBothProjectRows(t *testing.T) {
	list := coveredList(coverTopo, 20, false, false, true, true)
	list.postings[0].Name = "Invoice unread"
	list.postings[1].Name = "Travel unread"
	list.postings[2].Name = "Invoice seen"
	list.rebuildProjectionPreservingCursor()
	list.setLimit(listLimit{field: listLimitSubject, query: "invoice"})

	if list.visibleCount() != 1 || list.visiblePosting(0).ID != 1 {
		t.Errorf("covered filtered projection = count %d posting %+v", list.visibleCount(), list.visiblePosting(0))
	}
	list.toggleCoverPeek()
	if list.visibleCount() != 2 || list.visiblePosting(1).ID != 3 {
		t.Errorf("peeked filtered projection = count %d posting %+v", list.visibleCount(), list.visiblePosting(1))
	}
}

func TestListLimitEmptyStateDiffersFromAnEmptyMailbox(t *testing.T) {
	list := contentList{hideSeenState: true}
	list.setPostings([]mail.Posting{{ID: 1, Name: "Travel plans"}})
	list.setLimit(listLimit{field: listLimitSubject, query: "invoice"})
	if got := stripANSI(list.view()); !strings.Contains(got, "no loaded messages match limit") {
		t.Errorf("filtered empty view = %q", got)
	}
	list.setPostings(nil)
	if got := stripANSI(list.view()); got != "  (empty)" {
		t.Errorf("mailbox empty view = %q", got)
	}
}

func TestProjectedMutationUsesTheBackingPosting(t *testing.T) {
	view := mailWithPostings()
	view.postingList.hideSeenState = true
	view.postingList.setPostings([]mail.Posting{
		{ID: 1, Name: "Travel"},
		{ID: 2, Name: "Invoice"},
		{ID: 3, Name: "Dinner"},
	})
	view.setCurrentLimit(listLimit{field: listLimitSubject, query: "invoice"})
	selected := view.postingList.selectedPosting()
	view.removePostingAt(view.postingIndex(selected.ID))

	if len(view.postingList.postings) != 2 || view.postingList.postings[0].ID != 1 || view.postingList.postings[1].ID != 3 {
		t.Errorf("projected removal changed the wrong backing row: %+v", view.postingList.postings)
	}
	if view.postingList.visibleCount() != 0 {
		t.Errorf("removed matching row left %d visible", view.postingList.visibleCount())
	}
}

func TestCollectionMutationRecomputesTheProjection(t *testing.T) {
	view := mailWithPostings()
	collection := mail.Collection{ID: 7, Name: "Finance"}
	view.postingList.hideSeenState = true
	view.postingList.setPostings([]mail.Posting{{ID: 1, Name: "Invoice", Collections: []mail.Collection{collection}}})
	view.setCurrentLimit(listLimit{field: listLimitCollections, query: "finance"})
	view.updatePostingCollection(0, collection, false)
	if view.postingList.visibleCount() != 0 || len(view.postingList.postings[0].Collections) != 0 {
		t.Errorf("collection removal did not update projection/backing row: count %d memberships %+v", view.postingList.visibleCount(), view.postingList.postings[0].Collections)
	}
}

func TestAppendAndLiveRefreshRecomputeTheLimitProjection(t *testing.T) {
	list := contentList{hideSeenState: true}
	list.setPostings([]mail.Posting{{ID: 1, Name: "Invoice one"}, {ID: 2, Name: "Travel"}})
	list.setLimit(listLimit{field: listLimitSubject, query: "invoice"})
	list.growPostings([]mail.Posting{{ID: 3, Name: "Invoice three"}, {ID: 4, Name: "Dinner"}})
	if list.visibleCount() != 2 || list.visiblePosting(1).ID != 3 {
		t.Fatalf("appended projection = %d %+v", list.visibleCount(), list.visiblePosting(1))
	}

	list.refreshHead([]mail.Posting{{ID: 5, Name: "Invoice five"}, {ID: 2, Name: "Travel"}}, map[int64]struct{}{1: {}, 2: {}})
	if list.visibleCount() != 2 || list.visiblePosting(0).ID != 5 || list.visiblePosting(1).ID != 3 {
		t.Errorf("refreshed projection = %+v", list.visibleRaw)
	}
}

func TestListLimitStateIsScopedBySourceKindAndID(t *testing.T) {
	view := newMailView(testVC())
	view.boxes = []mail.Source{{Kind: mail.KindBox, ID: 1, Name: "Imbox"}, {Kind: mail.KindFolder, ID: 1, Name: "Receipts"}}
	view.boxIndex = 0
	boxRows := []mail.Posting{{ID: 10, Name: "Invoice one"}, {ID: 11, Name: "Invoice two"}}
	view.postingList.hideSeenState = true
	view.postingList.setPostings(boxRows)
	view.postingList.moveToVisible(1)
	view.setCurrentLimit(listLimit{field: listLimitSubject, query: "invoice"})
	view.saveCurrentListState()

	view.boxIndex = 1
	folderKey := sourceListStateKey(view.boxes[1])
	view.resetListForState(&view.postingList, folderKey)
	view.replaceListFromState(&view.postingList, folderKey, []mail.Posting{{ID: 20, Name: "Alice receipt", Creator: mail.Contact{Name: "Alice"}}})
	if view.postingList.limit.active() {
		t.Fatal("box limit leaked into a folder with the same numeric ID")
	}
	view.setCurrentLimit(listLimit{field: listLimitSender, query: "alice"})
	view.saveCurrentListState()

	view.boxIndex = 0
	boxKey := sourceListStateKey(view.boxes[0])
	view.resetListForState(&view.postingList, boxKey)
	view.replaceListFromState(&view.postingList, boxKey, boxRows)
	if view.postingList.limit.field != listLimitSubject || view.postingList.limit.query != "invoice" {
		t.Errorf("restored box limit = %+v", view.postingList.limit)
	}
	if selected := view.postingList.selectedPosting(); selected == nil || selected.ID != 11 {
		t.Errorf("restored box cursor = %+v, want posting 11", selected)
	}
}

func TestServerSearchLimitStateIsScopedByQuery(t *testing.T) {
	view := newMailView(testVC())
	view.searchActive = true
	view.searchQuery = "quarterly"
	view.searchList.setPostings([]mail.Posting{{ID: 1, Name: "Invoice"}})
	view.setCurrentLimit(listLimit{field: listLimitSubject, query: "invoice"})
	view.saveCurrentListState()

	view.searchQuery = "travel"
	travelKey := searchListStateKey(view.searchQuery)
	view.resetListForState(&view.searchList, travelKey)
	view.replaceListFromState(&view.searchList, travelKey, []mail.Posting{{ID: 2, Name: "Itinerary"}})
	if view.searchList.limit.active() {
		t.Fatal("one server query's local limit leaked into another")
	}

	view.searchQuery = "quarterly"
	quarterlyKey := searchListStateKey(view.searchQuery)
	view.resetListForState(&view.searchList, quarterlyKey)
	view.replaceListFromState(&view.searchList, quarterlyKey, []mail.Posting{{ID: 1, Name: "Invoice"}})
	if view.searchList.limit.query != "invoice" || view.searchList.visibleCount() != 1 {
		t.Errorf("restored search limit = %+v count %d", view.searchList.limit, view.searchList.visibleCount())
	}
}

func TestListLimitPromptFiltersWhileTypingAndCyclesFields(t *testing.T) {
	view := mailWithPostings()
	view.postingList.hideSeenState = true
	view.postingList.setPostings([]mail.Posting{
		{ID: 1, Name: "Invoice", Creator: mail.Contact{Name: "Bob"}},
		{ID: 2, Name: "Travel", Creator: mail.Contact{Name: "Alice"}},
	})
	view.HandleContentKey(keyPress("l"))
	form := modalOf[*listLimitForm](view)
	if form == nil || form.field != listLimitSubject || !view.CapturingInput() {
		t.Fatal("l did not open a subject limit prompt")
	}
	typeText(view, "invoice")
	if view.postingList.visibleCount() != 1 || view.postingList.visiblePosting(0).ID != 1 {
		t.Errorf("typing did not immediately filter the list: %+v", view.postingList.visibleRaw)
	}
	view.HandleContentKey(keyPress("tab"))
	if form.field != listLimitSender || view.postingList.visibleCount() != 0 {
		t.Errorf("Tab field/count = %q/%d, want sender/0", form.field, view.postingList.visibleCount())
	}
	view.HandleContentKey(keyPress("shift+tab"))
	if form.field != listLimitSubject || view.postingList.visibleCount() != 1 {
		t.Errorf("Shift+Tab field/count = %q/%d, want subject/1", form.field, view.postingList.visibleCount())
	}
	view.HandleContentKey(keyPress("enter"))
	if view.modal != nil || view.postingList.limit.query != "invoice" {
		t.Errorf("Enter did not accept the limit: modal=%T limit=%+v", view.modal, view.postingList.limit)
	}
}

func TestOpeningAndLeavingAThreadPreservesLimitAndCursor(t *testing.T) {
	view := mailWithPostings()
	view.postingList.hideSeenState = true
	view.postingList.setPostings([]mail.Posting{{ID: 1, Name: "Invoice one"}, {ID: 2, Name: "Invoice two"}})
	view.setCurrentLimit(listLimit{field: listLimitSubject, query: "invoice"})
	view.postingList.moveToVisible(1)
	view.inThread = true
	view.ExitThread()
	if view.postingList.limit.query != "invoice" {
		t.Errorf("thread exit cleared limit %+v", view.postingList.limit)
	}
	if selected := view.postingList.selectedPosting(); selected == nil || selected.ID != 2 {
		t.Errorf("thread exit moved cursor to %+v", selected)
	}
}

func TestListLimitPromptFiltersServerSearchResultsLocally(t *testing.T) {
	view := mailWithPostings()
	view.searchActive = true
	view.searchQuery = "server query"
	view.searchList.setPostings([]mail.Posting{{ID: 10, Name: "Invoice"}, {ID: 11, Name: "Travel"}})
	ordinaryCount := view.postingList.visibleCount()

	view.HandleContentKey(keyPress("l"))
	typeText(view, "invoice")
	view.HandleContentKey(keyPress("enter"))
	if view.searchList.visibleCount() != 1 || view.searchList.visiblePosting(0).ID != 10 {
		t.Errorf("search-result limit projection = %+v", view.searchList.visibleRaw)
	}
	if view.postingList.visibleCount() != ordinaryCount {
		t.Error("search-result local limit changed the underlying box list")
	}
}

func TestListLimitPromptReopensExistingAndEscapeClears(t *testing.T) {
	view := mailWithPostings()
	view.setCurrentLimit(listLimit{field: listLimitSummary, query: "message"})
	view.HandleContentKey(keyPress("l"))
	form := modalOf[*listLimitForm](view)
	if form == nil || form.field != listLimitSummary || form.input.Value() != "message" {
		t.Fatalf("reopened form = %+v", form)
	}
	view.HandleContentKey(keyPress("esc"))
	if view.modal != nil || view.postingList.limit.active() || view.postingList.visibleCount() != len(view.postingList.postings) {
		t.Errorf("Escape did not clear the limit: modal=%T limit=%+v count=%d", view.modal, view.postingList.limit, view.postingList.visibleCount())
	}

	view.HandleContentKey(keyPress("l"))
	view.HandleContentKey(keyPress("enter"))
	if view.postingList.limit.active() {
		t.Error("empty Enter did not clear the limit")
	}
}

func TestListLimitUsesBottomCommandLineWithoutMovingTheList(t *testing.T) {
	m := modelWithBoxes()
	before := stripANSI(m.View().Content)
	beforeMessageAt := strings.Index(before, "Hello world")
	beforeHeight := m.vc.height
	updated, _ := m.Update(keyPress("l"))
	m = updated.(model)

	rendered := stripANSI(m.View().Content)
	messageAt := strings.Index(rendered, "Hello world")
	promptAt := strings.LastIndex(rendered, "Limit subject:")
	ruleAt := strings.LastIndex(rendered, "──")
	if promptAt <= ruleAt || ruleAt < messageAt || messageAt != beforeMessageAt || m.vc.height != beforeHeight {
		t.Errorf("limit command line moved or replaced the list:\n%s", rendered)
	}
}

func TestListLimitStatusDisclosesLoadedScopeAndSanitizesQuery(t *testing.T) {
	view := mailWithPostings()
	view.setCurrentLimit(listLimit{field: listLimitSubject, query: "Hello\x1b[31m"})
	status := view.Status()
	if strings.Contains(status, "\x1b") {
		t.Fatalf("status contains an escape byte: %q", status)
	}
	if !strings.Contains(status, "0/0 · limit subject: Hello · 2 loaded") {
		t.Errorf("limit status = %q", stripANSI(status))
	}
	view.vc.width = 24
	if got := view.Status(); len(got) == 0 {
		t.Error("narrow limit status disappeared")
	}
}

func TestListLimitPromptHoldsAndRetriesLiveRefresh(t *testing.T) {
	view := mailWithPostings()
	view.HandleContentKey(keyPress("l"))
	view.liveRequestID = 3
	original := view.postingList.postings[0].ID
	cmd, consumed := view.Update(postingsRefreshedMsg{
		requestID:  3,
		boxID:      view.currentBoxID(),
		sourceKind: view.currentSourceKind(),
		postings:   []mail.Posting{{ID: 99, Name: "Arrived"}},
	})
	if !consumed || cmd == nil || !view.liveRefreshDue || view.postingList.postings[0].ID != original {
		t.Fatalf("live refresh was not held: consumed=%v cmd=%v due=%v rows=%+v", consumed, cmd != nil, view.liveRefreshDue, view.postingList.postings)
	}
	if line := stripANSI(view.CommandLine()); !strings.Contains(line, "updates waiting") {
		t.Errorf("command line = %q, want updates waiting", line)
	}
	view.HandleContentKey(keyPress("esc"))
	if cmd := view.refreshBox(view.currentBoxID()); cmd == nil || view.liveRefreshDue {
		t.Errorf("closing the prompt did not allow the pending refresh to retry: cmd=%v due=%v", cmd != nil, view.liveRefreshDue)
	}
}

func TestRestrictiveLimitDoesNotAutoPageForever(t *testing.T) {
	view := mailWithPostings()
	view.postingList.hideSeenState = true
	view.postingList.setPostings([]mail.Posting{{ID: 1, Name: "Travel"}})
	view.postingPaging.read(postingIDs(view.postingList.postings), "cursor-2")
	view.setCurrentLimit(listLimit{field: listLimitSubject, query: "invoice"})

	if cmd := view.loadMorePostings(); cmd != nil {
		t.Fatal("passive list fill fetched through a restrictive limit")
	}
	if cmd := view.loadMorePostingsAfterNavigation(); cmd == nil {
		t.Fatal("an explicit navigation attempt at the filtered bottom should fetch one page")
	}
	requestID := view.moreRequestID
	cmd, consumed := view.Update(postingsAppendedMsg{
		requestID:  requestID,
		boxID:      view.currentBoxID(),
		sourceKind: view.currentSourceKind(),
		nextPage:   "cursor-3",
		postings:   []mail.Posting{{ID: 2, Name: "Still travel"}},
	})
	if !consumed || cmd != nil || view.postingList.visibleCount() != 0 {
		t.Errorf("limited append chained: consumed=%v cmd=%v visible=%d", consumed, cmd != nil, view.postingList.visibleCount())
	}
}

func TestSearchLimitDoesNotAutoPageForever(t *testing.T) {
	view := mailWithPostings()
	view.searchActive = true
	view.searchQuery = "quarterly"
	view.searchList.setPostings([]mail.Posting{{ID: 1, Name: "Travel"}})
	view.searchNextPage = 2
	view.setCurrentLimit(listLimit{field: listLimitSubject, query: "invoice"})
	if cmd := view.loadMoreSearchResults(); cmd != nil {
		t.Fatal("passive search fill fetched through a restrictive local limit")
	}
	if cmd := view.loadMoreSearchResultsAfterNavigation(); cmd == nil {
		t.Fatal("explicit search-list navigation should fetch one numbered page")
	}
}

func TestLimitedImboxSelectAllReplacesHiddenSelectionAndToggles(t *testing.T) {
	view := mailWithPostings()
	view.postingList.hideSeenState = true
	view.postingList.setPostings([]mail.Posting{
		{ID: 1, Name: "Invoice one"},
		{ID: 2, Name: "Travel"},
		{ID: 3, Name: "Invoice three"},
	})
	view.postingList.moveToVisible(1)
	view.postingList.toggleSelected()
	view.setCurrentLimit(listLimit{field: listLimitSubject, query: "invoice"})

	view.HandleContentKey(keyPress("L"))
	if got := view.postingList.selectedIDs(); len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Fatalf("select all limited rows = %v, want [1 3]", got)
	}
	if _, hiddenSelected := view.postingList.selected[2]; hiddenSelected {
		t.Error("select all retained a selection hidden by the limit")
	}
	if status := stripANSI(view.Status()); !strings.Contains(status, "2 selected") {
		t.Errorf("selection count missing from status: %q", status)
	}
	if !hasHelpBinding(view.HelpBindings(), "L") {
		t.Errorf("select-all binding missing from limited Imbox help: %+v", view.HelpBindings())
	}

	view.HandleContentKey(keyPress("L"))
	if len(view.postingList.selected) != 0 {
		t.Errorf("second L should clear the exact select-all set: %v", view.postingList.selected)
	}
}

func TestLimitedImboxSelectAllExcludesCoveredRows(t *testing.T) {
	view := mailWithPostings()
	view.postingList.hideSeenState = false
	view.postingList.setPostings([]mail.Posting{
		{ID: 1, Name: "Invoice unread"},
		{ID: 2, Name: "Invoice seen", Seen: true},
	})
	view.postingList.setCover(coverTopo)
	view.setCurrentLimit(listLimit{field: listLimitSubject, query: "invoice"})
	view.HandleContentKey(keyPress("L"))
	if got := view.postingList.selectedIDs(); len(got) != 1 || got[0] != 1 {
		t.Errorf("covered select all = %v, want only unread posting 1", got)
	}
}

func TestSeenKeyMarksTheCompleteLimitedSelection(t *testing.T) {
	view, recorded := mailWithTestServer(t, 204)
	view.postingList.hideSeenState = false
	view.postingList.setCover(coverNone)
	view.postingList.setPostings([]mail.Posting{
		{ID: 100, Name: "Invoice one"},
		{ID: 101, Name: "Invoice two", BubbledUp: true},
		{ID: 102, Name: "Travel"},
	})
	view.setCurrentLimit(listLimit{field: listLimitSubject, query: "invoice"})
	view.HandleContentKey(keyPress("L"))

	done, ok := runCmd(view.HandleContentKey(keyPress("e"))).(postingsSeenMsg)
	if !ok || done.err != nil {
		t.Fatalf("bulk seen result = %#v", done)
	}
	gotIDs := make(map[int64]bool)
	for _, id := range recorded.body.PostingIDs {
		gotIDs[id] = true
	}
	if len(gotIDs) != 2 || !gotIDs[100] || !gotIDs[101] {
		t.Fatalf("mark-seen posting IDs = %v, want 100 and 101", recorded.body.PostingIDs)
	}
	view.Update(done)
	for _, id := range []int64{100, 101} {
		posting := view.postingList.postings[view.postingIndex(id)]
		if !posting.Seen || posting.BubbledUp {
			t.Errorf("posting %d after bulk seen = seen %v bubbled %v", id, posting.Seen, posting.BubbledUp)
		}
	}
	if view.postingList.postings[view.postingIndex(102)].Seen {
		t.Error("unselected posting 102 was marked seen")
	}
	if len(view.postingList.selected) != 0 {
		t.Errorf("successful bulk seen left selection %v", view.postingList.selected)
	}
	if view.notice != "2 selected threads marked as seen" {
		t.Errorf("bulk seen notice = %q", view.notice)
	}
}

func TestFailedBulkSeenKeepsSelectionAndBackingRows(t *testing.T) {
	view, _ := mailWithTestServer(t, 500)
	view.postingList.hideSeenState = true
	view.postingList.setPostings([]mail.Posting{{ID: 100, Name: "Invoice one"}, {ID: 101, Name: "Invoice two"}})
	view.setCurrentLimit(listLimit{field: listLimitSubject, query: "invoice"})
	view.HandleContentKey(keyPress("L"))
	done := runCmd(view.HandleContentKey(keyPress("e"))).(postingsSeenMsg)
	view.Update(done)
	if len(view.postingList.selected) != 2 || view.postingList.postings[0].Seen || view.postingList.postings[1].Seen {
		t.Errorf("failed bulk seen changed local state: selected=%v postings=%+v", view.postingList.selected, view.postingList.postings)
	}
}

func TestListLimitHelpAndRemapping(t *testing.T) {
	keys, err := tuikeymap.Resolve(map[string][]string{
		tuikeymap.ActionMailListLimit:      {"z"},
		tuikeymap.ActionMailListClearLimit: {"x"},
	})
	if err != nil {
		t.Fatal(err)
	}
	view := mailWithPostings()
	view.vc.keys = keys
	view.HandleContentKey(keyPress("l"))
	if view.modal != nil {
		t.Fatal("old l default still opened the remapped prompt")
	}
	view.HandleContentKey(keyPress("z"))
	if !view.listLimitOpen() {
		t.Fatal("remapped z did not open the limit prompt")
	}
	typeText(view, "hello")
	view.HandleContentKey(keyPress("enter"))
	if !hasHelpBinding(view.HelpBindings(), "z") || !hasHelpBinding(view.HelpBindings(), "x") {
		t.Errorf("resolved limit aliases missing from help: %+v", view.HelpBindings())
	}
	view.HandleContentKey(keyPress("x"))
	if view.postingList.limit.active() {
		t.Fatal("remapped clear-limit action did not clear")
	}
}
