package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/basecamp/hey-cli/internal/mail"
	"github.com/basecamp/hey-cli/internal/terminal"
)

// renderLabelBadges renders as many complete one-line labels as fit, followed by a
// compact count when more remain. A first label that cannot fit whole is truncated so
// label metadata does not disappear entirely on a narrow row.
func renderLabelBadges(folders []mail.Folder, width int, style lipgloss.Style) (string, int) {
	if len(folders) == 0 || width < 3 {
		return "", 0
	}

	badges := make([]string, len(folders))
	for i, folder := range folders {
		badges[i] = "[" + terminal.SanitizeLine(folder.Name) + "]"
	}
	for visible := len(badges); visible > 0; visible-- {
		parts := append([]string(nil), badges[:visible]...)
		if hidden := len(badges) - visible; hidden > 0 {
			parts = append(parts, fmt.Sprintf("[+%d]", hidden))
		}
		line := strings.Join(parts, " ")
		if lipgloss.Width(line) <= width {
			return style.Render(line), lipgloss.Width(line)
		}
	}

	suffix := ""
	if len(badges) > 1 {
		suffix = fmt.Sprintf(" [+%d]", len(badges)-1)
		if lipgloss.Width(suffix) >= width-2 {
			suffix = ""
		}
	}
	nameWidth := max(width-lipgloss.Width(suffix)-2, 1)
	first := "[" + truncateToWidth(terminal.SanitizeLine(folders[0].Name), nameWidth) + "]" + suffix
	first = truncateToWidth(first, width)
	return style.Render(first), lipgloss.Width(first)
}

func listLabelBadgeWidth(width int) int {
	if width < 8 {
		return 0
	}
	return max(min(width/2, width-6), 3)
}
