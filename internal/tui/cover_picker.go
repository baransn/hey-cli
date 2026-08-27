package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/basecamp/hey-cli/internal/tuikeymap"
)

// coverPicker chooses the art over the Imbox's Previously Seen. The view applies it
// immediately and stores the preset through viewContext's local config seam; HEY does not
// serve the web cover over JSON, so each client keeps its own choice.
type coverPicker struct {
	plainModal

	choices []coverPreset
	cursor  int
	art     coverRenderer
}

// coverPreviewRows is how much of the highlighted cover the picker shows. Enough
// to tell the six apart, which is less than they need to look their best.
const coverPreviewRows = 9

func newCoverPicker(current coverPreset) *coverPicker {
	picker := &coverPicker{
		choices: []coverPreset{
			coverNone, coverBlobs, coverGrid, coverPeace, coverTerrazzo, coverTopo, coverWaves,
		},
	}
	for i, choice := range picker.choices {
		if choice == current {
			picker.cursor = i
			break
		}
	}
	return picker
}

func (p *coverPicker) selected() coverPreset {
	if p.cursor < 0 || p.cursor >= len(p.choices) {
		return coverNone
	}
	return p.choices[p.cursor]
}

func (p *coverPicker) handleKey(view *mailView, msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if msg.Key().Code == tea.KeyEscape {
		return nil, false
	}
	switch view.vc.keys.Action(tuikeymap.ContextMailCoverPicker, msg.String()) {
	case tuikeymap.ActionMailCoverPickerChoose:
		view.applyCover(p.selected())
		return nil, false
	case tuikeymap.ActionMailCoverPickerPrevious:
		if p.cursor > 0 {
			p.cursor--
		}
	case tuikeymap.ActionMailCoverPickerNext:
		if p.cursor < len(p.choices)-1 {
			p.cursor++
		}
	}
	return nil, true
}

func (p *coverPicker) draw(view *mailView) string {
	return p.view(view.vc.styles, view.vc.width, view.vc.keys.Primary(tuikeymap.ActionMailListPeekCover))
}

// view lists the presets and draws the highlighted one underneath, because a
// cover is picked by looking at it rather than by reading six words.
func (p *coverPicker) view(styles styles, width int, peekKeys ...string) string {
	contentWidth := max(width-4, 1)

	var b strings.Builder
	b.WriteString(styles.title.Render("Cover the Imbox"))
	b.WriteString("\n\n")

	for i, choice := range p.choices {
		prefix, label := "  ", coverLabel(choice)
		if i == p.cursor {
			prefix, label = "› ", styles.title.Render(label)
		}
		fmt.Fprintf(&b, "%s%s\n", prefix, label)
	}

	b.WriteString("\n")
	if preview := p.art.view(p.selected(), contentWidth, coverPreviewRows); preview != "" {
		b.WriteString(preview + "\n\n")
	}
	peekHint := "Use the peek-under-cover action to look under it."
	if len(peekKeys) > 0 && peekKeys[0] != "" {
		peekHint = "Press " + peekKeys[0] + " to look under it."
	}
	b.WriteString(strings.Join(wrapText(
		"A cover hides the threads you have already read. "+peekHint,
		contentWidth), "\n"))
	return b.String()
}

func coverLabel(preset coverPreset) string {
	if preset == coverNone {
		return "No cover"
	}
	return strings.ToUpper(string(preset)[:1]) + string(preset)[1:]
}

func (p *coverPicker) helpBindings(view *mailView) []helpBinding {
	bindings := resolvedHelpBindings(view.vc.keys,
		tuikeymap.ActionMailCoverPickerPrevious,
		tuikeymap.ActionMailCoverPickerNext,
		tuikeymap.ActionMailCoverPickerChoose,
	)
	return append(bindings, helpBinding{"esc", "cancel"})
}
