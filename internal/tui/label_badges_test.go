package tui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/basecamp/hey-cli/internal/mail"
)

func TestRenderLabelBadgesKeepsOrderAndCountsHiddenLabels(t *testing.T) {
	folders := []mail.Folder{{Name: "Recruiting"}, {Name: "Follow up"}, {Name: "Receipts"}}
	badges, width := renderLabelBadges(folders, 17, lipgloss.NewStyle())
	if badges != "[Recruiting] [+2]" {
		t.Fatalf("badges = %q, want first label and hidden count", badges)
	}
	if width != lipgloss.Width(badges) || width > 17 {
		t.Errorf("badge width = %d, rendered width %d", width, lipgloss.Width(badges))
	}
}

func TestRenderLabelBadgesTruncatesAndSanitizesTheFirstLabel(t *testing.T) {
	folders := []mail.Folder{
		{Name: "A very long label\x1b]2;owned\a\ncontinued"},
		{Name: "Receipts"},
	}
	badges, width := renderLabelBadges(folders, 14, lipgloss.NewStyle())
	if width > 14 || strings.Contains(badges, "owned") || strings.ContainsAny(badges, "\n\x1b") {
		t.Fatalf("unsafe or wide badges = %q (%d cells)", badges, width)
	}
	if !strings.Contains(badges, "...") || !strings.Contains(badges, "+1") {
		t.Errorf("truncated badges = %q, want ellipsis and hidden count", badges)
	}
}

func TestContentListRendersLabelsBeforeSenderWithoutChangingRowCount(t *testing.T) {
	list := &contentList{hideSeenState: true}
	list.setSize(100, 10)
	list.setPostings([]mail.Posting{{
		ID: 1, Name: "Hiring update", Summary: "Following up", Creator: mail.Contact{Name: "Dave Broadbent"},
		Folders: []mail.Folder{{ID: 12, Name: "Recruiting"}},
	}})

	lines := strings.Split(strings.TrimSuffix(stripANSI(list.view()), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("labeled posting rendered %d lines, want 2: %q", len(lines), lines)
	}
	labelAt, senderAt := strings.Index(lines[1], "[Recruiting]"), strings.Index(lines[1], "Dave Broadbent")
	if labelAt < 0 || senderAt < 0 || labelAt >= senderAt {
		t.Errorf("second row does not place label before sender: %q", lines[1])
	}
	if cost := list.rowCostAt(0); cost != 2 {
		t.Errorf("labeled posting row cost = %d, want 2", cost)
	}
}
