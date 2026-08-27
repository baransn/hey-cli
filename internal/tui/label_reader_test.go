package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/basecamp/hey-cli/internal/htmlutil"
	"github.com/basecamp/hey-cli/internal/mail"
	"github.com/basecamp/hey-cli/internal/tuikeymap"
)

func TestMailReaderSnapshotsAndRendersPostingLabelsOnce(t *testing.T) {
	view := mailWithPostings()
	view.postingList.postings[0].Folders = []mail.Folder{{ID: 12, Name: "Recruiting"}}
	view.requests.id = 1
	view.requests.kind = mailRequestTopic
	view.Update(topicLoadedMsg{
		requestID: 1, boxID: view.currentBoxID(), topicID: 100, postingID: 100, title: "Hiring update",
		entries: []mail.Entry{{ID: 1, Creator: mail.Contact{Name: "Grace Erbe"}, Body: htmlutil.ToMarkdown("<p>Following up</p>")}},
	})

	rendered := stripANSI(view.topicContent)
	if strings.Count(rendered, "[Recruiting]") != 1 {
		t.Fatalf("reader label count = %d, want 1 in %q", strings.Count(rendered, "[Recruiting]"), rendered)
	}
	if labelAt, senderAt := strings.Index(rendered, "[Recruiting]"), strings.Index(rendered, "Grace Erbe"); labelAt < 0 || senderAt < 0 || labelAt >= senderAt {
		t.Errorf("reader label is not between subject and first entry: %q", rendered)
	}
	view.postingList.postings[0].Folders = nil
	view.rebuildTopicContent()
	if !strings.Contains(stripANSI(view.topicContent), "[Recruiting]") {
		t.Error("reader lost its snapshotted labels when backing posting changed")
	}
	view.applyReaderSearch("recruiting")
	if len(view.readerMatches) != 1 {
		t.Errorf("reader label search matches = %d, want 1", len(view.readerMatches))
	}
}

func TestMailReaderLabelMutationUpdatesMetadataAndPreservesViewport(t *testing.T) {
	view := mailWithPostings()
	view.inThread = true
	view.topicID = 100
	view.topicPostingID = 100
	view.topicName = "Hiring update"
	view.entries = []mail.Entry{{ID: 1, Creator: mail.Contact{Name: "Grace Erbe"}, Body: htmlutil.ToMarkdown("<pre>" + strings.Repeat("line\n", 50) + "</pre>")}}
	view.topicViewport.SetHeight(8)
	view.rebuildTopicContent()
	view.topicViewport.SetYOffset(10)
	view.pendingMutations = 1

	view.Update(folderChangesDoneMsg{
		sourceID: view.currentBoxID(), sourceKind: view.currentSourceKind(), targets: 1,
		results: []folderChangeResult{{change: folderChange{
			kind: folderChangeAdd, folder: mail.Source{ID: 12, Kind: mail.KindFolder, Name: "Recruiting"},
			postingIDs: []int64{100},
		}}},
	})

	if !postingHasFolder(view.postingList.postings[view.postingIndex(100)], 12) || len(view.topicFolders) != 1 {
		t.Fatalf("successful reader label mutation did not update row and reader: row=%+v reader=%+v", view.postingList.postings[0].Folders, view.topicFolders)
	}
	if !strings.Contains(stripANSI(view.topicContent), "[Recruiting]") {
		t.Errorf("updated reader does not display label: %q", view.topicContent)
	}
	if offset := view.topicViewport.YOffset(); offset != 11 {
		t.Errorf("reader offset after inserting label row = %d, want 11", offset)
	}

	view.applyFolderChange(folderChange{kind: folderChangeRemove, folder: mail.Source{ID: 12}, postingIDs: []int64{100}})
	if len(view.topicFolders) != 0 || strings.Contains(stripANSI(view.topicContent), "[Recruiting]") {
		t.Errorf("reader retained removed label: folders=%+v content=%q", view.topicFolders, view.topicContent)
	}
	if offset := view.topicViewport.YOffset(); offset != 10 {
		t.Errorf("reader offset after removing label row = %d, want 10", offset)
	}
}

func TestMailReaderFailedLabelMutationPreservesMetadataAndViewport(t *testing.T) {
	view := mailWithPostings()
	view.inThread = true
	view.topicPostingID = 100
	view.topicFolders = []mail.Folder{{ID: 12, Name: "Recruiting"}}
	view.topicViewport.SetHeight(5)
	view.topicContent = strings.Repeat("line\n", 20)
	view.topicViewport.SetContent(view.topicContent)
	view.topicViewport.SetYOffset(7)
	view.pendingMutations = 1

	view.Update(folderChangesDoneMsg{
		sourceID: view.currentBoxID(), sourceKind: view.currentSourceKind(), targets: 1,
		results: []folderChangeResult{{
			change: folderChange{kind: folderChangeRemove, folder: mail.Source{ID: 12, Name: "Recruiting"}, postingIDs: []int64{100}},
			err:    errors.New("write failed"),
		}},
	})

	if len(view.topicFolders) != 1 || view.topicFolders[0].ID != 12 || view.topicViewport.YOffset() != 7 {
		t.Errorf("failed mutation changed reader: folders=%+v offset=%d", view.topicFolders, view.topicViewport.YOffset())
	}
}

func TestMailReaderLabelActionUsesOpenThreadAndResolvedKey(t *testing.T) {
	view := mailWithPostings()
	view.boxes = append(view.boxes, mail.Source{ID: 12, Kind: mail.KindFolder, Name: "Recruiting"})
	view.inThread = true
	view.topicID = 100
	view.topicPostingID = 100
	view.topicName = "Hiring update"
	view.topicFolders = []mail.Folder{{ID: 12, Name: "Recruiting"}}

	view.HandleContentKey(keyPress("y"))
	picker := folderModal(view)
	if picker == nil || len(picker.postings) != 1 || picker.postings[0].ID != 100 || !postingHasFolder(picker.postings[0], 12) {
		t.Fatalf("reader label picker = %#v", picker)
	}
}

func TestMailReaderCreatedLabelUpdatesOpenReader(t *testing.T) {
	view, _ := mailWithTestServer(t, 204)
	view.inThread = true
	view.topicID = 100
	view.topicPostingID = 100
	view.topicName = "Hiring update"
	view.entries = []mail.Entry{{ID: 1, Creator: mail.Contact{Name: "Grace Erbe"}, Body: htmlutil.ToMarkdown("<p>Following up</p>")}}
	view.rebuildTopicContent()

	view.HandleContentKey(keyPress("y"))
	view.HandleContentKey(keyPress("tab"))
	view.HandleContentKey(keyPress("space"))
	picker := folderModal(view)
	picker.input.SetValue("Project receipts")
	done := runCmd(view.HandleContentKey(keyPress("enter"))).(folderCreatedMsg)
	view.Update(done)

	if len(view.topicFolders) != 1 || view.topicFolders[0].ID != 99 || !strings.Contains(stripANSI(view.topicContent), "[Project receipts]") {
		t.Errorf("created reader label = folders:%+v content:%q", view.topicFolders, view.topicContent)
	}
	if folderModal(view) == nil {
		t.Error("created reader label closed the membership picker")
	}
}

func TestMailReaderLabelActionCanBeRemapped(t *testing.T) {
	view := mailWithPostings()
	view.inThread = true
	view.topicID = 100
	view.topicPostingID = 100
	view.vc.keys = remappedKeys(t, map[string][]string{tuikeymap.ActionMailReaderLabels: {"z"}})
	foundHelp := false
	for _, binding := range view.HelpBindings() {
		if binding.key == "z" && binding.desc == "labels" {
			foundHelp = true
		}
	}
	if !foundHelp {
		t.Errorf("remapped reader label action missing from help: %v", view.HelpBindings())
	}

	view.HandleContentKey(keyPress("y"))
	if folderModal(view) != nil {
		t.Fatal("old reader label key opened the picker after remapping")
	}
	view.HandleContentKey(keyPress("z"))
	if folderModal(view) == nil {
		t.Fatal("remapped reader label key did not open the picker")
	}
}
