package tui

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/basecamp/hey-cli/internal/htmlutil"
	"github.com/basecamp/hey-cli/internal/mail"
	"github.com/basecamp/hey-cli/internal/tuikeymap"
)

func TestMailListJumpPromptLandsOnALoadedIndex(t *testing.T) {
	view := mailWithPostings()
	view.postingList.hideSeenState = true
	view.postingList.setPostings(indexedPostings(5))

	if cmd := view.HandleContentKey(keyPress(";")); cmd == nil {
		t.Fatal("; should focus the jump input")
	}
	form := modalOf[*listJumpForm](view)
	if form == nil || !view.CapturingInput() {
		t.Fatal("jump prompt should capture input")
	}
	if rendered := stripANSI(view.View()); !strings.Contains(rendered, "Thread 1") || !strings.Contains(rendered, "Thread 5") {
		t.Errorf("jump prompt replaced the list the reader was looking at:\n%s", rendered)
	}
	if commandLine := stripANSI(view.CommandLine()); !strings.Contains(commandLine, "Jump to:") {
		t.Errorf("jump input is not in the bottom command line: %q", commandLine)
	}
	form.input.SetValue("4")
	if cmd := view.HandleContentKey(keyPress("enter")); cmd != nil {
		t.Fatal("a loaded target should not fetch another page")
	}
	if modalOf[*listJumpForm](view) != nil || view.jump.active {
		t.Fatal("landing should close the prompt")
	}
	if view.postingList.cursor != 3 || view.postingList.selectedPosting().ID != 4 {
		t.Errorf("jump landed at cursor %d posting %+v, want visible index 4", view.postingList.cursor, view.postingList.selectedPosting())
	}
}

func TestMailListJumpTabNavigatesToAThreadMessageID(t *testing.T) {
	view, _ := mailWithTestServer(t, http.StatusNoContent)
	view.HandleContentKey(keyPress(";"))
	form := modalOf[*listJumpForm](view)

	view.HandleContentKey(keyPress("tab"))
	if form.mode != listJumpByThreadID || !strings.Contains(stripANSI(view.CommandLine()), "Thread ID:") {
		t.Fatalf("tab did not switch the jump prompt to thread IDs: mode=%d line=%q", form.mode, stripANSI(view.CommandLine()))
	}
	for _, key := range []string{"1", "0", "0", "-", "5", "0", "1"} {
		view.HandleContentKey(keyPress(key))
	}
	if form.input.Value() != "100-501" {
		t.Fatalf("thread ID input = %q", form.input.Value())
	}

	loaded, ok := runCmd(view.HandleContentKey(keyPress("enter"))).(topicLoadedMsg)
	if !ok || loaded.err != nil {
		t.Fatalf("thread ID navigation returned %#v", loaded)
	}
	if loaded.topicID != 100 || loaded.targetEntryID != 501 {
		t.Fatalf("loaded destination = thread %d message %d", loaded.topicID, loaded.targetEntryID)
	}
	view.Update(loaded)
	if !view.inThread || view.topicID != 100 || view.currentReaderEntry().ID != 501 {
		t.Fatalf("thread ID did not open its message: open=%v topic=%d entry=%+v", view.inThread, view.topicID, view.currentReaderEntry())
	}
}

func TestMailListThreadIDJumpValidatesTheCompoundID(t *testing.T) {
	view := mailWithPostings()
	view.HandleContentKey(keyPress(";"))
	view.HandleContentKey(keyPress("tab"))
	form := modalOf[*listJumpForm](view)

	form.input.SetValue("100")
	view.HandleContentKey(keyPress("enter"))
	if modalOf[*listJumpForm](view) == nil || !strings.Contains(form.status, "12345-6") {
		t.Fatalf("incomplete thread ID closed the prompt: %q", form.status)
	}
	form.input.SetValue("100-0")
	view.HandleContentKey(keyPress("enter"))
	if modalOf[*listJumpForm](view) == nil || !strings.Contains(form.status, "12345-6") {
		t.Fatalf("non-positive message ID closed the prompt: %q", form.status)
	}

	form.input.SetValue("")
	view.HandleContentKey(keyPress("-"))
	if form.input.Value() != "" || !strings.Contains(form.status, "one hyphen") {
		t.Errorf("invalid thread ID character = value:%q status:%q", form.input.Value(), form.status)
	}
}

func TestThreadIDJumpRevealsTheNamedMessage(t *testing.T) {
	view := newMailView(testVC())
	view.Resize(80, 5)
	entries := []mail.Entry{
		{ID: 5, Creator: mail.Contact{Name: "Maria Gonzalez"}, Body: htmlutil.ToMarkdown(strings.Repeat("<p>First message body.</p>", 20))},
		{ID: 6, Creator: mail.Contact{Name: "Sam Rivera"}, Body: htmlutil.ToMarkdown("<p>Second message body.</p>")},
	}

	view.openLoadedTopic(topicLoadedMsg{topicID: 12345, targetEntryID: 6, entries: entries, complete: true})
	if want := view.entryOffsets[1]; view.topicViewport.YOffset() != want {
		t.Errorf("message offset = %d, want %d", view.topicViewport.YOffset(), want)
	}
	if current := view.currentReaderEntry(); current == nil || current.ID != 6 {
		t.Errorf("current message = %+v, want 6", current)
	}
}

func TestModelRendersJumpInputBelowTheUnchangedList(t *testing.T) {
	m := modelWithBoxes()
	before := stripANSI(m.View().Content)
	beforeMessageAt := strings.Index(before, "Hello world")
	beforeContentHeight := m.vc.height
	beforeHelpHeight := m.help.height()

	updated, _ := m.Update(keyPress(";"))
	m = updated.(model)

	rendered := stripANSI(m.View().Content)
	messageAt := strings.Index(rendered, "Hello world")
	promptAt := strings.LastIndex(rendered, "Jump to:")
	ruleAt := strings.LastIndex(rendered, "──")
	if messageAt < 0 || promptAt < 0 || promptAt <= messageAt {
		t.Fatalf("jump command line did not follow the visible list:\n%s", rendered)
	}
	if messageAt != beforeMessageAt || m.vc.height != beforeContentHeight || m.help.height() != beforeHelpHeight {
		t.Errorf("opening the command line moved the list: message %d→%d content %d→%d help %d→%d", beforeMessageAt, messageAt, beforeContentHeight, m.vc.height, beforeHelpHeight, m.help.height())
	}
	if ruleAt < 0 || promptAt <= ruleAt {
		t.Errorf("jump command line did not replace the bottommost help row:\n%s", rendered)
	}
	if got := strings.TrimSpace(rendered[promptAt:]); !strings.HasPrefix(got, "Jump to:") {
		t.Errorf("jump command line is not at the bottom of the screen: %q", got)
	}
}

func TestMailListJumpPromptAcceptsOnlyPositiveDecimalIntegers(t *testing.T) {
	view := mailWithPostings()
	view.HandleContentKey(keyPress(";"))
	form := modalOf[*listJumpForm](view)

	view.HandleContentKey(keyPress("x"))
	if form.input.Value() != "" || !strings.Contains(form.status, "decimal digits") {
		t.Errorf("non-decimal input = value %q status %q", form.input.Value(), form.status)
	}
	form.input.SetValue("0")
	view.HandleContentKey(keyPress("enter"))
	if modalOf[*listJumpForm](view) == nil || !strings.Contains(form.status, "positive") {
		t.Error("zero should keep the prompt open with positive-number guidance")
	}
	view.HandleContentKey(keyPress("esc"))
	if modalOf[*listJumpForm](view) != nil || view.CapturingInput() {
		t.Error("escape should cancel the jump prompt")
	}
}

func TestMailListJumpFetchesCursorPagesUntilTheTargetIsAvailable(t *testing.T) {
	view := mailWithPostings()
	view.postingList.hideSeenState = true
	view.postingList.setPostings(indexedPostings(2))
	view.postingPaging.read(postingIDs(view.postingList.postings), "cursor-2")

	if cmd := view.startJump(5); cmd == nil || !view.jump.active {
		t.Fatal("an unloaded target should start a bounded jump")
	}
	firstID := view.moreRequestID
	cmd, _ := view.Update(postingsAppendedMsg{
		requestID: firstID, boxID: view.currentBoxID(), sourceKind: view.currentSourceKind(), nextPage: "cursor-3",
		postings: []mail.Posting{{ID: 3, Name: "Thread 3", Seen: true}, {ID: 4, Name: "Thread 4", Seen: true}},
	})
	if cmd == nil || !view.jump.active || view.jump.pages != 1 {
		t.Fatalf("first jump page = command:%v active:%v pages:%d", cmd != nil, view.jump.active, view.jump.pages)
	}

	secondID := view.moreRequestID
	cmd, _ = view.Update(postingsAppendedMsg{
		requestID: secondID, boxID: view.currentBoxID(), sourceKind: view.currentSourceKind(), nextPage: "cursor-4",
		postings: []mail.Posting{{ID: 5, Name: "Thread 5", Seen: true}},
	})
	if cmd != nil || view.jump.active {
		t.Fatal("jump should stop as soon as its target is loaded")
	}
	if selected := view.postingList.selectedPosting(); selected == nil || selected.ID != 5 || view.postingList.cursor != 4 {
		t.Errorf("jump selected %+v at %d, want posting 5 at visible index 5", selected, view.postingList.cursor)
	}
}

func TestMailListJumpLandsAtTheTrueEndBeforeItsTarget(t *testing.T) {
	view := mailWithPostings()
	view.postingList.hideSeenState = true
	view.postingList.setPostings(indexedPostings(2))
	view.postingPaging.read(postingIDs(view.postingList.postings), "cursor-2")
	view.startJump(20)

	cmd, _ := view.Update(postingsAppendedMsg{
		requestID: view.moreRequestID, boxID: view.currentBoxID(), sourceKind: view.currentSourceKind(),
		postings: []mail.Posting{{ID: 3, Name: "Last thread", Seen: true}},
	})
	if cmd != nil || view.jump.active || view.postingPaging.hasMore() {
		t.Fatal("true end should finish the jump")
	}
	if view.postingList.cursor != 2 || view.notice != "End of list · 3 messages" {
		t.Errorf("end outcome = cursor %d notice %q", view.postingList.cursor, view.notice)
	}
}

func TestMailListJumpStopsAfterTenPagesAndCanContinue(t *testing.T) {
	view := mailWithPostings()
	view.postingList.hideSeenState = true
	view.postingList.setPostings(indexedPostings(1))
	view.postingPaging.read(postingIDs(view.postingList.postings), "cursor-2")
	view.startJump(20)

	for page := 1; page <= maxJumpPages; page++ {
		id := int64(page + 1)
		cmd, _ := view.Update(postingsAppendedMsg{
			requestID: view.moreRequestID, boxID: view.currentBoxID(), sourceKind: view.currentSourceKind(),
			nextPage: fmt.Sprintf("cursor-%d", page+2),
			postings: []mail.Posting{{ID: id, Name: fmt.Sprintf("Thread %d", id), Seen: true}},
		})
		if page < maxJumpPages && cmd == nil {
			t.Fatalf("jump stopped after %d pages, want %d", page, maxJumpPages)
		}
		if page == maxJumpPages && cmd != nil {
			t.Fatal("tenth page should stop without requesting an eleventh")
		}
	}

	if view.jump.active || view.postingList.cursor != 10 {
		t.Errorf("capped jump = active:%v cursor:%d", view.jump.active, view.postingList.cursor)
	}
	if view.notice != "Jump stopped after loading 10 pages · 11/20" {
		t.Errorf("cap notice = %q", view.notice)
	}
	if got := view.Status(); got != "11/20 · jump stopped after 10 pages" {
		t.Errorf("cap status = %q", got)
	}

	if cmd := view.startJump(20); cmd == nil || !view.jump.active || view.jump.pages != 0 {
		t.Fatal("repeating the jump should continue from the next cursor with a fresh page budget")
	}
}

func TestMailListJumpAdoptsThePageAlreadyLoading(t *testing.T) {
	view := mailWithPostings()
	view.postingList.hideSeenState = true
	view.postingList.setPostings(indexedPostings(2))
	view.postingPaging.read(postingIDs(view.postingList.postings), "cursor-2")
	if cmd := view.loadOneMorePostings(moreRequestAutomatic); cmd == nil || view.moreCancel == nil {
		t.Fatal("test setup did not start a cancellable automatic page")
	}
	requestID := view.moreRequestID

	if cmd := view.startJump(3); cmd != nil {
		t.Fatal("jump should adopt rather than duplicate the page already loading")
	}
	if !view.jump.active || view.moreReason != moreRequestJump || view.moreRequestID != requestID {
		t.Errorf("adopted page = active:%v reason:%d request:%d", view.jump.active, view.moreReason, view.moreRequestID)
	}
	cmd, _ := view.Update(postingsAppendedMsg{
		requestID: requestID, boxID: view.currentBoxID(), sourceKind: view.currentSourceKind(), nextPage: "cursor-3",
		postings: []mail.Posting{{ID: 3, Name: "Thread 3", Seen: true}},
	})
	if cmd != nil || view.jump.active || view.postingList.selectedPosting().ID != 3 {
		t.Error("adopted page did not complete the jump")
	}
	if view.moreCancel != nil {
		t.Error("completed adopted page kept its cancel function")
	}
}

func TestModelRoutesHardwiredEscapeToAnActiveJump(t *testing.T) {
	m := modelWithBoxes()
	m.mailView.postingPaging.nextPage = "cursor-2"

	updated, _ := m.Update(keyPress(";"))
	m = updated.(model)
	form := modalOf[*listJumpForm](m.mailView)
	if form == nil {
		t.Fatal("model did not route ; to the jump prompt")
	}
	form.input.SetValue("20")
	updated, _ = m.Update(keyPress("enter"))
	m = updated.(model)
	if !m.mailView.jump.active {
		t.Fatal("submitting an unloaded target did not start the jump")
	}

	updated, _ = m.Update(keyPress("esc"))
	m = updated.(model)
	if m.mailView.jump.active || m.mailView.CapturingInput() {
		t.Error("hardwired escape did not cancel the active jump")
	}
}

func TestMailListJumpEscapeCancelsAndRejectsItsStaleResponse(t *testing.T) {
	view := mailWithPostings()
	view.postingList.hideSeenState = true
	view.postingList.setPostings(indexedPostings(2))
	view.postingPaging.read(postingIDs(view.postingList.postings), "cursor-2")
	view.startJump(8)
	requestID := view.moreRequestID
	jumpCtx := view.jump.ctx

	view.HandleContentKey(keyPress("esc"))
	if view.jump.active || view.postingPaging.loading || view.CapturingInput() {
		t.Fatal("escape should stop the active fetch and release input")
	}
	if jumpCtx.Err() == nil {
		t.Error("escape should cancel the jump request context")
	}

	cmd, consumed := view.Update(postingsAppendedMsg{
		requestID: requestID, boxID: view.currentBoxID(), sourceKind: view.currentSourceKind(), nextPage: "cursor-3",
		postings: []mail.Posting{{ID: 3, Name: "Stale result", Seen: true}},
	})
	if !consumed || cmd != nil || len(view.postingList.postings) != 2 {
		t.Error("a canceled jump response changed the loaded list")
	}
}

func TestMailListJumpFailureKeepsLoadedDataAndCursor(t *testing.T) {
	view := mailWithPostings()
	view.postingList.hideSeenState = true
	view.postingList.setPostings(indexedPostings(3))
	view.postingList.moveToVisible(1)
	view.postingPaging.read(postingIDs(view.postingList.postings), "cursor-2")
	view.startJump(8)

	cmd, _ := view.Update(postingsAppendedMsg{
		requestID: view.moreRequestID, boxID: view.currentBoxID(), sourceKind: view.currentSourceKind(),
		err: errors.New("mailbox unavailable"),
	})
	if cmd != nil || view.jump.active || view.postingPaging.loading {
		t.Fatal("failed page should stop the jump")
	}
	if len(view.postingList.postings) != 3 || view.postingList.selectedPosting().ID != 2 {
		t.Error("failed jump lost loaded data or the safe cursor")
	}
	if !strings.Contains(view.notice, "Could not continue jump") || !strings.Contains(view.notice, "mailbox unavailable") {
		t.Errorf("failure notice = %q", view.notice)
	}
}

func TestSearchListJumpFollowsNumberedPages(t *testing.T) {
	view := mailWithPostings()
	view.searchActive = true
	view.searchQuery = "quarterly planning"
	view.searchList.setPostings(indexedPostings(2))
	view.searchNextPage = 2
	view.startJump(4)

	cmd, _ := view.Update(searchResultsAppendedMsg{
		requestID: view.searchMoreID, query: view.searchQuery, nextPage: 3,
		postings: []mail.Posting{{ID: 3, Name: "Thread 3", Seen: true}},
	})
	if cmd == nil || view.searchMoreReason != moreRequestJump {
		t.Fatal("search jump should request its next numbered page")
	}
	cmd, _ = view.Update(searchResultsAppendedMsg{
		requestID: view.searchMoreID, query: view.searchQuery, nextPage: 4,
		postings: []mail.Posting{{ID: 4, Name: "Thread 4", Seen: true}},
	})
	if cmd != nil || view.jump.active || view.searchList.selectedPosting().ID != 4 {
		t.Error("search jump did not land on its target")
	}
}

func TestMailListJumpHoldsLiveRefreshUntilPromptOrFetchEnds(t *testing.T) {
	view, recorded := mailWithBoxServer(t, `[{"id":100,"summary":"Hello world","created_at":"2025-03-01T10:00:00Z"}]`)
	view.postingPaging.nextPage = "cursor-2"
	view.HandleContentKey(keyPress(";"))
	view.liveRefreshDue = true

	if cmd := view.refreshBox(view.currentBoxID()); cmd == nil || !view.liveRefreshDue {
		t.Fatal("jump prompt should defer rather than drop the live refresh")
	}
	if len(recorded.paths) != 0 || !strings.Contains(view.Status(), "updates waiting") {
		t.Errorf("prompt hold = paths:%v status:%q", recorded.paths, view.Status())
	}

	form := modalOf[*listJumpForm](view)
	form.input.SetValue("10")
	view.HandleContentKey(keyPress("enter"))
	if !view.jump.active || !strings.Contains(view.Status(), "loading jump…") || !strings.Contains(view.Status(), "updates waiting") {
		t.Errorf("fetch hold status = %q active:%v", view.Status(), view.jump.active)
	}
	if cmd := view.refreshBox(view.currentBoxID()); cmd == nil || len(recorded.paths) != 0 {
		t.Error("active jump should continue holding the refresh")
	}

	view.HandleContentKey(keyPress("esc"))
	refresh := view.refreshBox(view.currentBoxID())
	if refresh == nil {
		t.Fatal("canceling the jump should let the held refresh resume")
	}
	runCmd(refresh)
	if len(recorded.paths) != 1 {
		t.Errorf("resumed refresh reads = %v, want one", recorded.paths)
	}
}

func TestMailListJumpDefersALiveRefreshAlreadyInFlight(t *testing.T) {
	view := mailWithPostings()
	view.liveRequestID = 7
	view.HandleContentKey(keyPress(";"))

	cmd, consumed := view.Update(postingsRefreshedMsg{
		requestID:  7,
		boxID:      view.currentBoxID(),
		sourceKind: view.currentSourceKind(),
		postings:   []mail.Posting{{ID: 900, Name: "Arrived during prompt"}},
	})
	if !consumed || cmd == nil || !view.liveRefreshDue {
		t.Fatal("an in-flight live response should be held and retried")
	}
	if len(view.postingList.postings) != 2 || view.postingList.postings[0].ID == 900 {
		t.Error("live response was applied underneath the jump prompt")
	}
	if !strings.Contains(view.Status(), "updates waiting") {
		t.Errorf("held live response status = %q", view.Status())
	}
}

func TestMailListJumpWorksForBoxesLabelsAndCollections(t *testing.T) {
	for _, source := range []mail.Source{
		{ID: 1, Kind: mail.KindBox, Name: "Imbox"},
		{ID: 12, Kind: mail.KindFolder, Name: "Receipts"},
		{ID: 23, Kind: mail.KindCollection, Name: "Renovation"},
	} {
		t.Run(string(source.Kind), func(t *testing.T) {
			view := newMailView(testVC())
			view.boxes = []mail.Source{source}
			view.postingList.hideSeenState = true
			view.postingList.setPostings(indexedPostings(3))
			view.startJump(3)
			if selected := view.postingList.selectedPosting(); selected == nil || selected.ID != 3 {
				t.Errorf("%s jump selected %+v", source.Kind, selected)
			}
		})
	}
}

func TestMailListThreadIDModeRemapUpdatesRoutingAndHelp(t *testing.T) {
	view := mailWithPostings()
	view.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionMailJumpNextMode: {"insert"},
	})
	view.HandleContentKey(keyPress(";"))
	form := modalOf[*listJumpForm](view)

	view.HandleContentKey(keyPress("tab"))
	if form.mode != listJumpByIndex {
		t.Error("retired tab binding changed jump mode")
	}
	view.HandleContentKey(keyPress("insert"))
	if form.mode != listJumpByThreadID || !hasHelpBinding(form.helpBindings(view), "insert") {
		t.Errorf("remapped mode action = mode:%d help:%v", form.mode, form.helpBindings(view))
	}
}

func TestMailListJumpRemapUpdatesRoutingAndHelp(t *testing.T) {
	view := mailWithPostings()
	view.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionMailListJump: {"home"},
	})

	view.HandleContentKey(keyPress(";"))
	if modalOf[*listJumpForm](view) != nil {
		t.Error("retired ; binding still opened the jump prompt")
	}
	view.HandleContentKey(keyPress("home"))
	if modalOf[*listJumpForm](view) == nil || !hasHelpBinding(view.HelpBindings(), "enter") {
		t.Error("remapped jump key did not open a prompt with modal help")
	}
}
