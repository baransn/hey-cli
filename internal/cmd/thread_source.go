package cmd

import (
	"context"
	"fmt"
	"strconv"

	"github.com/basecamp/hey-sdk/go/pkg/generated"

	"github.com/basecamp/hey-cli/internal/apierr"
	"github.com/basecamp/hey-cli/internal/messagecache"
	"github.com/basecamp/hey-cli/internal/threadload"
)

// threadLimits is what the CLI reads a thread within. A variable so tests can lower it.
var threadLimits = threadload.DefaultLimits

type cachedThreadSource struct {
	threadload.Source
	messages  *messagecache.Reader
	accountID int64
}

func (s cachedThreadSource) Message(ctx context.Context, entryID int64) (*generated.Message, error) {
	fetch := func(ctx context.Context) (*generated.Message, error) {
		return s.Source.Message(ctx, entryID)
	}
	message, _, err := s.messages.Message(ctx, s.accountID, entryID, fetch)
	return message, err
}

// loadThread reads a thread within threadLimits, with or without bodies.
func loadThread(ctx context.Context, threadID int64, hydrate bool) (*threadload.Thread, error) {
	source := threadload.NewSDKSource(sdk)
	if hydrate && messageReader != nil {
		accountID, err := messageAccountID(ctx, threadID)
		if err != nil {
			return nil, err
		}
		source = cachedThreadSource{Source: source, messages: messageReader, accountID: accountID}
	}
	thread, err := threadload.Load(ctx, source, threadload.Request{
		TopicID: threadID,
		Hydrate: hydrate,
		Limits:  threadLimits,
	})
	if err != nil {
		return nil, err
	}
	if len(thread.Entries) == 0 {
		return nil, apierr.ErrNotFound("entries for thread", fmt.Sprint(threadID))
	}
	return thread, nil
}

// messageAccountID identifies the namespace before any body lookup. A numeric account
// selection already supplies it; the all-accounts view resolves the thread once through
// the typed topic operation. Message IDs are never cached under an "all" namespace.
func messageAccountID(ctx context.Context, threadID int64) (int64, error) {
	if accountID, scoped := sdk.AccountID(); scoped && accountID > 0 {
		return accountID, nil
	}
	if cfg != nil {
		if accountID, err := strconv.ParseInt(cfg.AccountID, 10, 64); err == nil && accountID > 0 {
			return accountID, nil
		}
	}
	topic, err := sdk.Topics().Get(ctx, threadID)
	if err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 0, apierr.FromSDK(err)
	}
	if topic == nil || topic.AccountId <= 0 {
		return 0, apierr.ErrAPI(0, fmt.Sprintf("thread %d did not identify its mail account", threadID))
	}
	return topic.AccountId, nil
}

// threadNotice is the thread's notice in terms of the CLI's limits.
func threadNotice(thread *threadload.Thread) string {
	return thread.Notice(threadLimits)
}

// errPartialThread is how a partial read is refused without --allow-partial: an API
// error naming what is missing and the flag that accepts it.
func errPartialThread(threadID int64, notice string) error {
	return &apierr.Error{
		Code:    apierr.CodeAPI,
		Message: fmt.Sprintf("thread %d was read only in part: %s", threadID, notice),
		Hint:    "pass --allow-partial to take what could be read",
	}
}
