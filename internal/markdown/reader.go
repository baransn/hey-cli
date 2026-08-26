package markdown

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// ToMarkdown percent-encodes closing parentheses in destinations, so its linked-image
// form is unambiguous here: [![alt](image)](action). This rewrite is reader-only; the
// Markdown published by the CLI keeps the image and action as authored.
var linkedImagePattern = regexp.MustCompile(`\[!\[((?:\\.|[^\]])*)\]\(([^)]*)\)\]\(([^)]*)\)`)

// simplifyLinkedImages turns a linked image into one text action before Glamour sees it.
// Rendering nested OSC 8 links is invalid, and the action destination is the useful one:
// the original HTML remains available to the TUI's image fetcher for inline graphics.
func simplifyLinkedImages(md string) string {
	return linkedImagePattern.ReplaceAllStringFunc(md, func(linkedImage string) string {
		parts := linkedImagePattern.FindStringSubmatch(linkedImage)
		if len(parts) != 4 {
			return linkedImage
		}
		label := parts[1]
		if strings.TrimSpace(label) == "" {
			label = "Open image"
		}
		return "[" + label + "](" + parts[3] + ")"
	})
}

// renderedHyperlink is one OSC 8 hyperlink in rendered terminal output. Glamour emits
// two adjacent hyperlinks for a labeled Markdown link: the useful label followed by the
// destination as visible text. Keeping both is useful in a document printed to paper,
// but turns an HTML email's tracking links into most of the screen.
type renderedHyperlink struct {
	start   int
	end     int
	content string
	uri     string
}

// compactLabeledLinks removes the visible destination Glamour puts after a labeled
// link. The destination remains on the label's OSC 8 sequence, so a capable terminal can
// still open or copy the exact URL. Autolinks remain visible, and a URL-looking label
// that points somewhere else keeps the destination visible rather than disguising it.
func compactLabeledLinks(out string) string {
	links := renderedHyperlinks(out)
	if len(links) < 2 {
		return out
	}

	type removal struct{ start, end int }
	var removals []removal
	for destination := 1; destination < len(links); destination++ {
		label := links[destination-1]
		if label.uri != links[destination].uri || !formattingWhitespace(out[label.end:links[destination].start]) || looksLikeURLLabel(ansi.Strip(label.content)) {
			continue
		}

		visible := ""
		end := destination
		for ; end < len(links); end++ {
			link := links[end]
			if link.uri != label.uri || (end > destination && !formattingWhitespace(out[links[end-1].end:link.start])) {
				break
			}
			visible += strings.Join(strings.Fields(ansi.Strip(link.content)), "")
			if visible == label.uri {
				removals = append(removals, removal{start: label.end, end: link.end})
				destination = end
				break
			}
			if len(visible) >= len(label.uri) || !strings.HasPrefix(label.uri, visible) {
				break
			}
		}
	}
	if len(removals) == 0 {
		return out
	}

	var b strings.Builder
	last := 0
	for _, removal := range removals {
		if removal.start < last {
			continue
		}
		b.WriteString(out[last:removal.start])
		last = removal.end
	}
	b.WriteString(out[last:])
	return b.String()
}

func renderedHyperlinks(out string) []renderedHyperlink {
	var links []renderedHyperlink
	for cursor := 0; cursor < len(out); {
		relativeStart := strings.Index(out[cursor:], "\x1b]8;")
		if relativeStart < 0 {
			break
		}
		start := cursor + relativeStart
		sequenceEnd, terminator := hyperlinkEnd(out[start:])
		if sequenceEnd < 0 {
			break
		}
		sequenceEnd += start
		body := out[start+len("\x1b]8;") : sequenceEnd]
		_, uri, found := strings.Cut(body, ";")
		contentStart := sequenceEnd + terminator
		if !found || uri == "" {
			cursor = contentStart
			continue
		}

		resetStart, resetEnd := hyperlinkReset(out, contentStart)
		if resetStart < 0 {
			break
		}
		links = append(links, renderedHyperlink{
			start:   start,
			end:     resetEnd,
			content: out[contentStart:resetStart],
			uri:     uri,
		})
		cursor = resetEnd
	}
	return links
}

func hyperlinkReset(out string, cursor int) (start, end int) {
	for cursor < len(out) {
		relativeStart := strings.Index(out[cursor:], "\x1b]8;")
		if relativeStart < 0 {
			return -1, -1
		}
		start = cursor + relativeStart
		sequenceEnd, terminator := hyperlinkEnd(out[start:])
		if sequenceEnd < 0 {
			return -1, -1
		}
		sequenceEnd += start
		body := out[start+len("\x1b]8;") : sequenceEnd]
		_, uri, found := strings.Cut(body, ";")
		if found && uri == "" {
			return start, sequenceEnd + terminator
		}
		cursor = sequenceEnd + terminator
	}
	return -1, -1
}

func formattingWhitespace(s string) bool {
	return strings.TrimSpace(ansi.Strip(s)) == ""
}

func looksLikeURLLabel(label string) bool {
	label = strings.ToLower(strings.TrimSpace(label))
	return strings.HasPrefix(label, "http://") ||
		strings.HasPrefix(label, "https://") ||
		strings.HasPrefix(label, "mailto:") ||
		strings.HasPrefix(label, "www.")
}
