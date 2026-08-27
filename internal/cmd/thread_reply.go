package cmd

import (
	"context"
	"fmt"
	"strings"

	hey "github.com/basecamp/hey-sdk/go/pkg/hey"

	"github.com/basecamp/hey-sdk/go/pkg/generated"

	"github.com/basecamp/hey-cli/internal/apierr"
)

// replyRecipients is who a reply goes out to, in HEY's three kinds of addressing.
type replyRecipients struct {
	To  []string
	CC  []string
	BCC []string
}

// threadReplyTarget carries the entry a reply answers, its recipients, and an immutable
// client bound to the thread's mail account. HEY saves an unaddressed reply as a draft,
// so the recipients are not optional.
type threadReplyTarget struct {
	EntryID   int64
	AccountID int64
	Addressed replyRecipients
	client    *hey.Client
}

// resolveThreadReply returns the thread's latest entry, linked account, and the
// recipients a reply to that entry goes to.
func resolveThreadReply(ctx context.Context, threadID int64) (*threadReplyTarget, error) {
	topic, err := rootSDK.Topics().Get(ctx, threadID)
	if err != nil {
		return nil, apierr.FromSDK(err)
	}
	if topic == nil || len(topic.Entries) == 0 {
		return nil, apierr.ErrNotFound("entries for thread", fmt.Sprintf("%d", threadID))
	}

	threadSDK, err := clientForResourceAccount(ctx, topic.AccountId)
	if err != nil {
		return nil, err
	}
	entryID := topic.Entries[len(topic.Entries)-1].Id
	draft, err := threadSDK.Entries().NewReply(ctx, entryID)
	if err != nil {
		return nil, apierr.FromSDK(err)
	}
	if draft == nil {
		return nil, apierr.ErrNotFound("reply context for message", fmt.Sprintf("%d", entryID))
	}

	addressed := replyRecipientsFromAddressed(draft.Addressed)
	if len(addressed.To) == 0 && len(addressed.CC) == 0 && len(addressed.BCC) == 0 {
		return nil, apierr.ErrUsage("could not determine thread recipients")
	}

	return &threadReplyTarget{
		EntryID:   entryID,
		AccountID: topic.AccountId,
		Addressed: addressed,
		client:    threadSDK,
	}, nil
}

// replyRecipientsFromAddressed keeps HEY's reply-context exclusions authoritative. The
// server knows every acting-user alias, catch-all and redelivery contact; the client does
// not and must not infer them from one message.
func replyRecipientsFromAddressed(addressed generated.Addressed) replyRecipients {
	return replyRecipients{
		To:  addressesOf(addressed.Directly),
		CC:  addressesOf(addressed.Copied),
		BCC: addressesOf(addressed.Blindcopied),
	}
}

func addressesOf(contacts []generated.Contact) []string {
	seen := make(map[string]bool)
	var addresses []string
	for _, contact := range contacts {
		address := strings.TrimSpace(contact.EmailAddress)
		key := strings.ToLower(address)
		if address != "" && !seen[key] {
			seen[key] = true
			addresses = append(addresses, address)
		}
	}
	return addresses
}
