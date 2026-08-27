package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestHighlightReaderContentFindsUnicodeAndMultilineLines(t *testing.T) {
	content := "\x1b[91mpréface\x1b[m\nsecond needle\nneedle again"
	rendered, matches := highlightReaderContent(content, "needle")
	if len(matches) != 2 {
		t.Fatalf("matches = %d, want 2", len(matches))
	}
	if strings.Count(ansi.Strip(rendered), "needle") != 2 {
		t.Fatalf("highlight changed visible content: %q", ansi.Strip(rendered))
	}
	if matches[0].line != 1 || matches[1].line != 2 {
		t.Fatalf("matches = %#v", matches)
	}
}

func TestHighlightReaderContentIsCaseInsensitive(t *testing.T) {
	_, matches := highlightReaderContent("Subject: Request", "request")
	if len(matches) != 1 {
		t.Fatalf("matches = %d, want 1", len(matches))
	}
}

func TestHighlightReaderDocumentDoesNotCrossUnsearchableText(t *testing.T) {
	var document readerDocumentBuilder
	document.write("sender", true)
	document.write("  2026-08-18", false)
	document.write("\nbody", true)

	for _, query := range []string{"2026-08-18", "sender  2026"} {
		if _, matches := highlightReaderDocument(document.document(), query); len(matches) != 0 {
			t.Errorf("unsearchable query %q matched: %#v", query, matches)
		}
	}
	if _, matches := highlightReaderDocument(document.document(), "sender"); len(matches) != 1 {
		t.Errorf("searchable sender matches = %#v, want one", matches)
	}
}

func TestHighlightReaderDocumentFindsTextInsideStyledSearchableFields(t *testing.T) {
	var document readerDocumentBuilder
	document.write("\x1b[1mquarterly request\x1b[m", true)

	rendered, matches := highlightReaderDocument(document.document(), "request")
	if len(matches) != 1 || !strings.Contains(rendered, "\x1b[7mrequest") {
		t.Fatalf("styled field match = %#v in %q", matches, rendered)
	}
}

func TestReaderDocumentCoalescesAdjacentSearchableText(t *testing.T) {
	var document readerDocumentBuilder
	document.write("quarterly ", true)
	document.write("request", true)
	document.write("  2026-08-18", false)
	document.write(" follow-up", true)

	spans := document.document().searchable
	want := []readerMatch{{line: 0, start: 0, end: 17}, {line: 0, start: 29, end: 39}}
	if !slices.Equal(spans, want) {
		t.Fatalf("searchable spans = %#v, want %#v", spans, want)
	}
	if _, matches := highlightReaderDocument(document.document(), "request  2026"); len(matches) != 0 {
		t.Fatalf("query crossed unsearchable date: %#v", matches)
	}
}

func TestHighlightReaderContentUsesVisibleCellOffsets(t *testing.T) {
	content := "\x1b[1mpréface\x1b[m needle"
	rendered, matches := highlightReaderContent(content, "needle")
	if len(matches) != 1 || matches[0].start != 8 || matches[0].end != 14 {
		t.Fatalf("matches = %#v, want visible cell range 8:14", matches)
	}
	if !strings.Contains(ansi.Strip(rendered), "préface needle") {
		t.Fatalf("highlight changed visible content: %q", ansi.Strip(rendered))
	}
	if !strings.Contains(rendered, "\x1b[7mneedle") {
		t.Fatalf("rendered match is not reverse-styled: %q", rendered)
	}
}

func TestHighlightReaderContentAccountsForWideAndCombiningCharacters(t *testing.T) {
	content := "\x1b[1m你好 e\u0301\x1b[m needle"
	rendered, matches := highlightReaderContent(content, "needle")
	if len(matches) != 1 || matches[0].start != 7 || matches[0].end != 13 {
		t.Fatalf("matches = %#v, want visible cell range 7:13", matches)
	}
	if !strings.Contains(rendered, "\x1b[7mneedle") {
		t.Fatalf("wide text shifted the highlight off the match: %q", rendered)
	}
}

func TestHighlightReaderContentDistinguishesSelectedMatch(t *testing.T) {
	rendered, matches := highlightReaderContent("needle needle", "needle", 1)
	if len(matches) != 2 {
		t.Fatalf("matches = %d, want 2", len(matches))
	}
	if !strings.Contains(rendered, "\x1b[4;") {
		t.Fatalf("selected match is not underlined: %q", rendered)
	}
}
