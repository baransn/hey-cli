package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/basecamp/hey-sdk/go/pkg/generated"

	"github.com/basecamp/hey-cli/internal/apierr"
)

// replyContextExcludingJane is HEY's authoritative draft: Rick and Cee participate in
// the reply, while acting user Jane and all of her aliases have already been removed.
const replyContextExcludingJane = `{
	"is_reply": true,
	"addressed": {
		"directly": [{"id": 3, "name": "Rick Sanchez", "email_address": "rick@example.com"}],
		"copied": [{"id": 2, "name": "Cee Lo", "email_address": "cc@example.com"}]
	}
}`

const replyContextWithoutRecipients = `{"is_reply":true,"addressed":{}}`

// Shared command tests need any valid authoritative reply context.
const messageAddressedToJane = replyContextExcludingJane

// sentReply is what the server saw a reply arrive as.
type sentReply struct {
	Path                 string
	Content              string
	TopicAccountFilter   string
	MessageAccountFilter string
	ActingSenderID       int64
	Status               string
	To                   []string
	CC                   []string
	BCC                  []string
}

// threadReplyServer answers the typed topic, the latest entry's message, the identity
// the SDK needs for a sending operation, and the reply itself — recording it so a test
// can say what actually went out.
func threadReplyServer(t *testing.T, messageJSON string, entryIDs ...int64) (*httptest.Server, *sentReply) {
	t.Helper()
	sent := &sentReply{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/entries/12/replies/new.json":
			sent.MessageAccountFilter = r.URL.Query().Get("filtered_account_id")
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, messageJSON)
		case r.Method == http.MethodPost && r.URL.Path == "/entries/12/replies.json":
			if got := r.URL.Query().Get("filtered_account_id"); got != "9" {
				t.Errorf("reply account = %q, want 9", got)
			}
			var body struct {
				ActingSenderID int64 `json:"acting_sender_id"`
				Message        struct {
					Content string `json:"content"`
				} `json:"message"`
				Entry struct {
					Status    string `json:"status"`
					Addressed struct {
						Directly    []string `json:"directly"`
						Copied      []string `json:"copied"`
						Blindcopied []string `json:"blindcopied"`
					} `json:"addressed"`
				} `json:"entry"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			sent.Path = r.URL.Path
			sent.Content = body.Message.Content
			sent.ActingSenderID = body.ActingSenderID
			sent.Status = body.Entry.Status
			sent.To, sent.CC, sent.BCC = body.Entry.Addressed.Directly, body.Entry.Addressed.Copied, body.Entry.Addressed.Blindcopied
			if body.Entry.Status == "drafted" {
				// A saved draft answers no body; the entry id rides in Location.
				w.Header().Set("Location", "https://app.hey.com/messages/9101")
				w.WriteHeader(http.StatusNoContent)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `{}`)
		case strings.Contains(r.URL.Path, "identity"):
			if got := r.URL.Query().Get("filtered_account_id"); got != "" {
				t.Errorf("identity account = %q, want unscoped", got)
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"id":1,"accounts":[{"id":8,"status":"active"},{"id":9,"status":"active"}],"senders":[{"id":42,"account_id":9,"default":true}]}`)
		case r.URL.Path == "/topics/7.json":
			sent.TopicAccountFilter = r.URL.Query().Get("filtered_account_id")
			w.Header().Set("Content-Type", "application/json")
			entries := make([]string, 0, len(entryIDs))
			for _, id := range entryIDs {
				entries = append(entries, fmt.Sprintf(`{"id":%d}`, id))
			}
			fmt.Fprintf(w, `{"id":7,"account_id":9,"entries":[%s]}`, strings.Join(entries, ","))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.RequestURI())
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	return server, sent
}

// withSDKPointedAt builds the package-level client the commands use, aimed at a test
// server, and puts the old one back afterwards.
func withSDKPointedAt(t *testing.T, server *httptest.Server) {
	t.Helper()
	t.Setenv("HEY_TOKEN", "test-token")
	t.Setenv("HEY_NO_KEYRING", "1")

	previous := sdk
	previousRoot := rootSDK
	previousCache, previousReader, previousPrefetch := messageCache, messageReader, messagePrefetch
	t.Cleanup(func() {
		sdk = previous
		rootSDK = previousRoot
		messageCache, messageReader, messagePrefetch = previousCache, previousReader, previousPrefetch
	})
	messageCache, messageReader, messagePrefetch = nil, nil, false
	initSDK(nil, server.URL)
}

func TestResolveThreadReply(t *testing.T) {
	server, sent := threadReplyServer(t, replyContextExcludingJane, 11, 12)
	withSDKPointedAt(t, server)

	target, err := resolveThreadReply(context.Background(), 7)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// HEY replies to the last entry on the thread, not the first.
	if target.EntryID != 12 {
		t.Errorf("entry = %d, want the last one (12)", target.EntryID)
	}
	if target.AccountID != 9 {
		t.Errorf("account = %d, want 9", target.AccountID)
	}
	// The server included Rick and excluded acting user Jane before the client saw it.
	if want := []string{"rick@example.com"}; !reflect.DeepEqual(target.Addressed.To, want) {
		t.Errorf("to = %v, want %v", target.Addressed.To, want)
	}
	if want := []string{"cc@example.com"}; !reflect.DeepEqual(target.Addressed.CC, want) {
		t.Errorf("cc = %v, want %v", target.Addressed.CC, want)
	}
	if len(target.Addressed.BCC) != 0 {
		t.Errorf("bcc = %v, want nothing", target.Addressed.BCC)
	}
	if target.client == nil {
		t.Fatal("reply target has no thread-account client")
	}
	if sent.TopicAccountFilter != "" {
		t.Errorf("topic account filter = %q, want unscoped discovery", sent.TopicAccountFilter)
	}
	if sent.MessageAccountFilter != "9" {
		t.Errorf("message account filter = %q, want thread account 9", sent.MessageAccountFilter)
	}
}

// A thread whose participants change partway through is answered as the conversation
// now stands: the latest entry's recipients, not the first entry's.
func TestResolveThreadReplyFollowsTheLatestEntrysRecipients(t *testing.T) {
	server, _ := threadReplyServer(t, `{
		"is_reply": true,
		"addressed": {
			"directly": [
				{"id": 5, "name": "Morty Smith", "email_address": "morty@example.com"},
				{"id": 4, "name": "Beth Smith", "email_address": "beth@example.com"}
			]
		}
	}`, 11, 12)
	withSDKPointedAt(t, server)

	target, err := resolveThreadReply(context.Background(), 7)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []string{"morty@example.com", "beth@example.com"}
	if !reflect.DeepEqual(target.Addressed.To, want) {
		t.Errorf("to = %v, want %v", target.Addressed.To, want)
	}
}

// An unaddressed reply is saved as a draft rather than sent, so a thread we cannot read
// recipients from is refused before anything is written.
func TestResolveThreadReplyWithoutRecipients(t *testing.T) {
	server, _ := threadReplyServer(t, replyContextWithoutRecipients, 11, 12)
	withSDKPointedAt(t, server)

	_, err := resolveThreadReply(context.Background(), 7)

	var cliErr *apierr.Error
	if !errors.As(err, &cliErr) || cliErr.Code != "usage" {
		t.Fatalf("expected a usage error, got %v", err)
	}
}

func TestResolveThreadReplyWithoutEntries(t *testing.T) {
	server, _ := threadReplyServer(t, replyContextExcludingJane)
	withSDKPointedAt(t, server)

	_, err := resolveThreadReply(context.Background(), 7)

	var cliErr *apierr.Error
	if !errors.As(err, &cliErr) || cliErr.Code != "not_found" {
		t.Fatalf("expected a not-found error, got %v", err)
	}
}

func TestReplyRecipientsPreserveServerExclusions(t *testing.T) {
	contact := func(address string) generated.Contact { return generated.Contact{EmailAddress: address} }
	addressed := generated.Addressed{
		Directly:    []generated.Contact{contact("rick@example.com"), contact(" "), contact("rick@example.com")},
		Copied:      []generated.Contact{contact("cc@example.com")},
		Blindcopied: []generated.Contact{contact("bcc@example.com")},
	}
	got := replyRecipientsFromAddressed(addressed)
	want := replyRecipients{
		To:  []string{"rick@example.com"},
		CC:  []string{"cc@example.com"},
		BCC: []string{"bcc@example.com"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("reply-context recipients = %+v, want %+v", got, want)
	}
	for _, recipients := range [][]string{got.To, got.CC, got.BCC} {
		for _, address := range recipients {
			if address == "jane@example.com" {
				t.Error("the client re-added an acting-user address omitted by HEY")
			}
		}
	}
}

func TestReplySendsTheMessageAsMarkdown(t *testing.T) {
	server, sent := threadReplyServer(t, messageAddressedToJane, 11, 12)

	err := runCLI(t, server, "--account", "8", "reply", "7",
		"-m", "Sounds **great** — Tuesday it is")
	if err != nil {
		t.Fatalf("reply failed: %v", err)
	}

	want := "<p>Sounds <strong>great</strong> — Tuesday it is</p>"
	if sent.Content != want {
		t.Errorf("content = %q, want %q", sent.Content, want)
	}
}

func TestReplySendsRawHTMLVerbatim(t *testing.T) {
	server, sent := threadReplyServer(t, messageAddressedToJane, 11, 12)

	err := runCLI(t, server, "--account", "8", "reply", "7",
		"--message-html", "<p>Confirmed — <strong>Tuesday</strong>.</p>")
	if err != nil {
		t.Fatalf("reply failed: %v", err)
	}
	if want := "<p>Confirmed — <strong>Tuesday</strong>.</p>"; sent.Content != want {
		t.Errorf("content = %q, want %q", sent.Content, want)
	}
}

// runCLI drives a command the way the binary does — through the root command, so the
// output writer and auth are set up — against a test server.
func runCLI(t *testing.T, server *httptest.Server, args ...string) error {
	t.Helper()
	t.Setenv("HEY_TOKEN", "test-token")
	t.Setenv("HEY_NO_KEYRING", "1")
	t.Setenv("HEY_BASE_URL", "")
	tmpDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpDir)
	t.Setenv("XDG_STATE_HOME", tmpDir)
	t.Setenv("XDG_CACHE_HOME", tmpDir)

	root := newRootCmd()
	var buf bytes.Buffer
	root.SetOut(&buf)
	root.SetErr(&buf)
	root.SetArgs(append([]string{"--json", "--base-url", server.URL}, args...))

	return root.Execute()
}

func TestReplyDraftSavesInsteadOfSending(t *testing.T) {
	server, sent := threadReplyServer(t, messageAddressedToJane, 11, 12)

	if err := runCLI(t, server, "--account", "8", "reply", "7", "-m", "drafting this", "--draft"); err != nil {
		t.Fatalf("reply --draft: %v", err)
	}
	if sent.Status != "drafted" {
		t.Errorf("entry.status = %q, want drafted", sent.Status)
	}
	if !strings.Contains(sent.Path, "/entries/12/replies") {
		t.Errorf("path = %q, want the latest entry's replies", sent.Path)
	}
	if len(sent.To) == 0 {
		t.Errorf("a reply draft carries the thread's recipients, got none")
	}
	if !strings.Contains(sent.Content, "drafting this") {
		t.Errorf("content = %q", sent.Content)
	}
}
