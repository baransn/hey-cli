package tui

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/basecamp/hey-cli/internal/tuikeymap"
)

type readerMatch struct{ line, start, end int }

type readerDocument struct {
	content    string
	searchable []readerMatch
}

type readerDocumentBuilder struct {
	content    strings.Builder
	searchable []readerMatch
	line       int
	column     int
}

func (b *readerDocumentBuilder) write(text string, searchable bool) {
	parts := strings.Split(text, "\n")
	for i, part := range parts {
		if searchable {
			b.writeSearchableLine(part)
		} else {
			b.content.WriteString(part)
		}
		b.column += ansi.StringWidth(part)
		if i < len(parts)-1 {
			b.content.WriteByte('\n')
			b.line++
			b.column = 0
		}
	}
}

func (b *readerDocumentBuilder) writeSearchableLine(line string) {
	b.content.WriteString(line)
	width := ansi.StringWidth(ansi.Strip(line))
	if width == 0 {
		return
	}

	span := readerMatch{line: b.line, start: b.column, end: b.column + width}
	if last := len(b.searchable) - 1; last >= 0 && b.searchable[last].line == span.line && b.searchable[last].end == span.start {
		b.searchable[last].end = span.end
		return
	}
	b.searchable = append(b.searchable, span)
}

func (b *readerDocumentBuilder) document() readerDocument {
	return readerDocument{content: b.content.String(), searchable: b.searchable}
}

// highlightReaderContent is the all-searchable form used by focused renderer tests.
func highlightReaderContent(content, query string, selected ...int) (string, []readerMatch) {
	var document readerDocumentBuilder
	document.write(content, true)
	return highlightReaderDocument(document.document(), query, selected...)
}

// highlightReaderDocument searches only the indexed subject, sender, body and filename
// spans. Dates and attachment metadata can share a line with those fields without becoming
// searchable themselves.
func highlightReaderDocument(document readerDocument, query string, selected ...int) (string, []readerMatch) {
	if query == "" {
		return document.content, nil
	}
	lines := strings.Split(document.content, "\n")
	needle := strings.ToLower(query)
	var matches []readerMatch
	for lineNo, line := range lines {
		visible := ansi.Strip(line)
		lower := strings.ToLower(visible)
		for from := 0; ; {
			i := strings.Index(lower[from:], needle)
			if i < 0 {
				break
			}
			start := from + i
			end := start + len(needle)
			// strings.Index reports byte offsets, while StyleRanges and ansi.Cut
			// use terminal cell columns. ANSI sequences are already absent here;
			// grapheme widths account for wide and combining characters.
			match := readerMatch{line: lineNo, start: graphemeWidth(lower[:start]), end: graphemeWidth(lower[:end])}
			if readerDocumentContains(document.searchable, match) {
				matches = append(matches, match)
			}
			from = end
		}
	}
	for i, line := range lines {
		var ranges []lipgloss.Range
		for matchIndex, match := range matches {
			if match.line != i {
				continue
			}
			style := lipgloss.NewStyle().Reverse(true)
			if len(selected) > 0 && matchIndex == selected[0] {
				style = style.Underline(true)
			}
			ranges = append(ranges, lipgloss.NewRange(match.start, match.end, style))
		}
		if len(ranges) > 0 {
			lines[i] = lipgloss.StyleRanges(line, ranges...)
		}
	}
	return strings.Join(lines, "\n"), matches
}

func readerDocumentContains(searchable []readerMatch, match readerMatch) bool {
	for _, span := range searchable {
		if span.line == match.line && span.start <= match.start && span.end >= match.end {
			return true
		}
	}
	return false
}

func graphemeWidth(s string) int {
	return ansi.StringWidth(s)
}

type readerSearchForm struct {
	input  textinput.Model
	styles styles
}

func newReaderSearchForm(query string, s styles) *readerSearchForm {
	input := textinput.New()
	input.Prompt = ""
	input.Placeholder = "Search this thread…"
	input.SetValue(query)
	return &readerSearchForm{input: input, styles: s}
}

func (f *readerSearchForm) init() tea.Cmd {
	return f.input.Focus()
}

func (f *readerSearchForm) resize(width, _ int) {
	f.input.SetWidth(max(width-12, 10))
}

func (f *readerSearchForm) restyle(s styles) {
	f.styles = s
}

func (f *readerSearchForm) helpBindings(view *mailView) []helpBinding {
	bindings := resolvedHelpBindings(view.vc.keys, tuikeymap.ActionMailReaderSearchSubmit)
	return append(bindings, helpBinding{"esc", "cancel"})
}

func (f *readerSearchForm) handleMsg(msg tea.Msg) (tea.Cmd, bool) {
	return f.update(msg), true
}

func (f *readerSearchForm) draw(_ *mailView) string {
	return f.styles.title.Render("Search this thread") + "\n\n" + styleMuted.Render("Search: ") + f.input.View()
}

func (f *readerSearchForm) handleKey(v *mailView, msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if msg.Key().Code == tea.KeyEscape {
		return nil, false
	}
	if v.vc.keys.Action(tuikeymap.ContextMailReaderSearchForm, msg.String()) == tuikeymap.ActionMailReaderSearchSubmit {
		v.applyReaderSearch(f.input.Value())
		return nil, false
	}
	return f.update(msg), true
}

func (f *readerSearchForm) update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	f.input, cmd = f.input.Update(msg)
	return cmd
}
