package markdown

import (
	"strings"
	"testing"
)

func TestRenderEmpty(t *testing.T) {
	if got := render("   \n ", 80); got != "" {
		t.Errorf("Render blank = %q, want empty", got)
	}
}

func TestRenderStylesEmphasis(t *testing.T) {
	got := render("Hi **Ryan**", 80)
	if !strings.Contains(got, "Ryan") {
		t.Errorf("Render = %q, should keep the text", got)
	}
	if !strings.Contains(got, "\x1b[") {
		t.Errorf("Render = %q, should carry ANSI styling", got)
	}
}

func TestRenderDropsHeadingMarkers(t *testing.T) {
	got := render("## Quarterly update", 80)
	if strings.Contains(got, "#") {
		t.Errorf("Render = %q, should not leave heading markers", got)
	}
	if !strings.Contains(got, "Quarterly") || !strings.Contains(got, "update") {
		t.Errorf("Render = %q, should keep the heading text", got)
	}
}

func TestRenderLeavesNoTrailingWhitespace(t *testing.T) {
	for _, line := range strings.Split(render("Hi **Ryan**", 80), "\n") {
		if strings.HasSuffix(line, " ") {
			t.Errorf("line %q has trailing whitespace", line)
		}
	}
}

func TestRenderWrapsToWidth(t *testing.T) {
	got := render(strings.Repeat("word ", 40), 30)
	for _, line := range strings.Split(got, "\n") {
		if len(line) > 30 {
			t.Errorf("line %q is wider than 30 columns", line)
		}
	}
}

func TestRenderLinksAreClickable(t *testing.T) {
	got := render("See the [Q3 report](https://example.com/reports/q3).", 80)
	if !strings.Contains(got, "\x1b]8;") {
		t.Errorf("Render = %q, should emit an OSC 8 hyperlink", got)
	}
	if !strings.Contains(got, "https://example.com/reports/q3") {
		t.Errorf("Render = %q, should keep the URL", got)
	}
}

// The confusable policy covers a link's destination as well as its text: a zero-width
// character in the href is dropped from the OSC 8 target the same way it is dropped from
// the label, so the link goes where the reader sees it going.
func TestRenderLinksToWhatItShows(t *testing.T) {
	got := render("[https://example.com/a\u200bb](https://example.com/a\u200bb)", 80)
	if strings.Contains(got, "\u200b") {
		t.Errorf("Render = %q, a zero-width space survived", got)
	}
	if !strings.Contains(got, ";https://example.com/ab\a") {
		t.Errorf("Render = %q, want the OSC 8 target to be the URL as shown", got)
	}
}

func TestRenderReaderShowsClickableLabelWithoutVisibleDestination(t *testing.T) {
	url := "https://www.amazon.com/gp/r.html?token=a-very-long-tracking-value"
	got := renderReader("[View return request]("+url+")", 80)

	if shown := visible(got); shown != "View return request ↗" {
		t.Errorf("RenderReader visible text = %q, want the link label only", shown)
	}
	if !strings.Contains(got, ";"+url+"\x07") {
		t.Errorf("RenderReader = %q, want the exact destination in OSC 8", got)
	}
}

func TestRenderReaderKeepsBareURLVisible(t *testing.T) {
	url := "https://example.com/reports/q3"
	got := renderReader("Read "+url, 80)
	if !strings.Contains(visible(got), url) {
		t.Errorf("RenderReader = %q, should keep a URL the sender wrote as prose", got)
	}
}

func TestRenderReaderDoesNotHideMismatchedURLLabel(t *testing.T) {
	got := renderReader("[https://bank.example/login](https://evil.example/login)", 120)
	shown := visible(got)
	for _, want := range []string{"https://bank.example/login", "https://evil.example/login"} {
		if !strings.Contains(shown, want) {
			t.Errorf("RenderReader visible text = %q, want %q", shown, want)
		}
	}
}

func TestRenderReaderShowsImageLabelWithoutProxyURL(t *testing.T) {
	url := "https://gopher.hey.com/0x116,q85/image.png"
	got := renderReader("![Return label]("+url+")", 80)

	if shown := visible(got); shown != "▧ Return label" {
		t.Errorf("RenderReader visible text = %q, want a compact image marker", shown)
	}
	if !strings.Contains(got, ";"+url+"\x07") {
		t.Errorf("RenderReader = %q, want the image label linked to its exact source", got)
	}
}

func TestRenderReaderTurnsLinkedImageIntoOneAction(t *testing.T) {
	actionURL := "https://example.com/return?token=secret"
	imageURL := "https://gopher.hey.com/button.png"
	got := renderReader("[![View return request]("+imageURL+")]("+actionURL+")", 80)
	shown := visible(got)

	if shown != "View return request ↗" {
		t.Errorf("RenderReader visible text = %q, want one action label", shown)
	}
	if strings.Contains(got, imageURL) || !strings.Contains(got, ";"+actionURL+"\x07") {
		t.Errorf("RenderReader = %q, want only the action destination", got)
	}
}

func TestRenderReaderKeepsTableLinksInlineAndCompact(t *testing.T) {
	url := "https://example.com/action?token=a-very-long-value"
	got := renderReader("| Action |\n| --- |\n| [Open return]("+url+") |", 80)
	shown := visible(got)
	if strings.Contains(shown, url) || strings.Contains(shown, "[1]") {
		t.Errorf("RenderReader table = %q, should not print a link footer or destination", shown)
	}
	if !strings.Contains(shown, "Open return ↗") || !strings.Contains(got, ";"+url+"\x07") {
		t.Errorf("RenderReader table = %q, should keep the action clickable", got)
	}
}

func TestRenderFallsBackToDefaultWidth(t *testing.T) {
	if render("Hello", 0) == "" {
		t.Error("Render with no width returned nothing")
	}
}
