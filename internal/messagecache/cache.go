// Package messagecache keeps typed HEY messages on disk within an account and server
// boundary. It is a performance cache: the SDK remains the source of truth on every
// miss, and a cache failure never turns a successful network read into a failed read.
package messagecache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gofrs/flock"
	"golang.org/x/sync/singleflight"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

const (
	cacheVersion  = 1
	lockFilename  = ".lock"
	entrySuffix   = ".json"
	maxEntryBytes = int64(16 << 20)
	maxScanFiles  = 10_000
)

// Options configures one process's view of the shared on-disk cache.
type Options struct {
	Root     string
	TTL      time.Duration
	MaxBytes int64
	Now      func() time.Time
}

// Namespace is the account and server boundary for a message. Its digest is all that
// reaches a filename; neither a URL nor an account identifier is used as a path.
type Namespace struct {
	digest string
}

// NewNamespace returns the stable cache namespace for one linked account on one server.
func NewNamespace(baseURL string, accountID int64) (Namespace, error) {
	if accountID <= 0 {
		return Namespace{}, fmt.Errorf("message cache account ID must be positive")
	}
	origin, err := canonicalServer(baseURL)
	if err != nil {
		return Namespace{}, err
	}
	sum := sha256.Sum256([]byte(origin + "\x00" + strconv.FormatInt(accountID, 10)))
	return Namespace{digest: hex.EncodeToString(sum[:])}, nil
}

// Reader binds a Cache to one HEY server while keeping the account ID explicit on
// every read. CLI and TUI paths share this same account-scoped seam.
type Reader struct {
	cache  *Cache
	server string
}

// ForServer returns a message reader for one validated server URL.
func (c *Cache) ForServer(baseURL string) (*Reader, error) {
	server, err := canonicalServer(baseURL)
	if err != nil {
		return nil, err
	}
	return &Reader{cache: c, server: server}, nil
}

// Message reads one account's message through the underlying cache.
func (r *Reader) Message(ctx context.Context, accountID, messageID int64, fetch func(context.Context) (*generated.Message, error)) (*generated.Message, Outcome, error) {
	namespace, err := NewNamespace(r.server, accountID)
	if err != nil {
		return nil, OutcomeMiss, err
	}
	return r.cache.Message(ctx, namespace, messageID, fetch)
}

// Cached reports whether one unexpired message is in the cache without fetching it.
// Expired and corrupt entries are removed through the same locked, bounded read as a
// normal Message call.
func (r *Reader) Cached(accountID, messageID int64) (bool, error) {
	namespace, err := NewNamespace(r.server, accountID)
	if err != nil {
		return false, err
	}
	return r.cache.Cached(namespace, messageID)
}

func canonicalServer(baseURL string) (string, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("invalid message cache server URL %q", baseURL)
	}
	scheme := strings.ToLower(parsed.Scheme)
	hostname := strings.ToLower(parsed.Hostname())
	port := parsed.Port()
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		port = ""
	}
	host := hostname
	if port != "" {
		host = net.JoinHostPort(hostname, port)
	} else if strings.Contains(hostname, ":") {
		host = "[" + hostname + "]"
	}
	path := strings.TrimRight(parsed.EscapedPath(), "/")
	return (&url.URL{Scheme: scheme, Host: host, Path: path}).String(), nil
}

// Outcome says how one Message read interacted with the cache.
type Outcome string

const (
	OutcomeHit       Outcome = "hit"
	OutcomeMiss      Outcome = "miss"
	OutcomeExpired   Outcome = "expired"
	OutcomeCorrupt   Outcome = "corrupt"
	OutcomeOversized Outcome = "oversized"
	OutcomeDisabled  Outcome = "disabled"
)

// Metrics is a process-local snapshot. It is suitable for --stats and tests; cache
// status derives durable size and entry counts from the files themselves.
type Metrics struct {
	Hits        int64 `json:"hits"`
	Misses      int64 `json:"misses"`
	Expired     int64 `json:"expired"`
	Corrupt     int64 `json:"corrupt"`
	Oversized   int64 `json:"oversized"`
	Evictions   int64 `json:"evictions"`
	Disabled    int64 `json:"disabled"`
	Fetches     int64 `json:"fetches"`
	ReadErrors  int64 `json:"read_errors"`
	WriteErrors int64 `json:"write_errors"`
}

type metricCounters struct {
	hits        atomic.Int64
	misses      atomic.Int64
	expired     atomic.Int64
	corrupt     atomic.Int64
	oversized   atomic.Int64
	evictions   atomic.Int64
	disabled    atomic.Int64
	fetches     atomic.Int64
	readErrors  atomic.Int64
	writeErrors atomic.Int64
}

// Info describes the cache after expired and corrupt entries have been cleaned up.
type Info struct {
	Path      string        `json:"path"`
	TTL       time.Duration `json:"-"`
	MaxBytes  int64         `json:"max_bytes"`
	SizeBytes int64         `json:"size_bytes"`
	Entries   int           `json:"entries"`
	Enabled   bool          `json:"enabled"`
	Metrics   Metrics       `json:"metrics"`
}

// Cache coordinates message reads in this process and writes shared by CLI processes.
type Cache struct {
	root      string
	ttl       time.Duration
	maxBytes  int64
	now       func() time.Time
	scanLimit int
	lock      *flock.Flock
	lockMu    sync.Mutex
	group     singleflight.Group
	metrics   metricCounters
}

// New constructs a cache. It does not create its directory until a write, clear, or
// inspection needs it. MaxBytes zero deliberately disables reads and writes.
func New(options Options) (*Cache, error) {
	if options.Root == "" {
		return nil, errors.New("message cache path is empty")
	}
	if options.TTL <= 0 {
		return nil, errors.New("message cache TTL must be positive")
	}
	if options.MaxBytes < 0 {
		return nil, errors.New("message cache maximum size cannot be negative")
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}
	return &Cache{
		root:      options.Root,
		ttl:       options.TTL,
		maxBytes:  options.MaxBytes,
		now:       now,
		scanLimit: maxScanFiles,
		lock:      flock.New(filepath.Join(options.Root, lockFilename)),
	}, nil
}

// Path is the directory containing message cache entries.
func (c *Cache) Path() string { return c.root }

// Cached reports whether one unexpired message is in the cache without fetching it.
func (c *Cache) Cached(namespace Namespace, messageID int64) (bool, error) {
	if namespace.digest == "" {
		return false, errors.New("message cache namespace is empty")
	}
	if messageID <= 0 {
		return false, errors.New("message cache message ID must be positive")
	}
	if c.maxBytes == 0 {
		return false, nil
	}
	_, _, found, err := c.read(namespace, messageID)
	return found, err
}

// Message returns a cached message or calls fetch on a miss. Cache read/write failures
// are deliberately swallowed after being counted: fetched mail remains usable.
func (c *Cache) Message(ctx context.Context, namespace Namespace, messageID int64, fetch func(context.Context) (*generated.Message, error)) (*generated.Message, Outcome, error) {
	return c.message(ctx, namespace, messageID, fetch, true)
}

func (c *Cache) message(ctx context.Context, namespace Namespace, messageID int64, fetch func(context.Context) (*generated.Message, error), retrySharedCancellation bool) (*generated.Message, Outcome, error) {
	if namespace.digest == "" {
		return nil, OutcomeMiss, errors.New("message cache namespace is empty")
	}
	if messageID <= 0 {
		return nil, OutcomeMiss, errors.New("message cache message ID must be positive")
	}
	if fetch == nil {
		return nil, OutcomeMiss, errors.New("message cache fetch function is nil")
	}
	if c.maxBytes == 0 {
		c.metrics.disabled.Add(1)
		c.metrics.fetches.Add(1)
		message, err := fetch(ctx)
		return message, OutcomeDisabled, err
	}

	message, outcome, found, err := c.read(namespace, messageID)
	if err != nil {
		c.metrics.readErrors.Add(1)
		outcome = OutcomeMiss
	}
	if found {
		c.metrics.hits.Add(1)
		return message, OutcomeHit, nil
	}
	c.recordMiss(outcome)

	key := c.entryName(namespace, messageID)
	resultChannel := c.group.DoChan(key, func() (any, error) {
		// Another process may have filled the entry between the first miss and this
		// process acquiring the single-flight turn.
		if cached, _, ok, _ := c.read(namespace, messageID); ok {
			return messageResult{message: cached, outcome: OutcomeHit}, nil
		}
		c.metrics.fetches.Add(1)
		fresh, err := fetch(ctx)
		if err != nil {
			return nil, err
		}
		if fresh == nil {
			return nil, errors.New("message fetch returned no data")
		}
		writeOutcome, writeErr := c.put(namespace, messageID, fresh)
		if writeErr != nil {
			c.metrics.writeErrors.Add(1)
			writeOutcome = OutcomeMiss
		}
		return messageResult{message: fresh, outcome: writeOutcome}, nil
	})
	var loaded any
	select {
	case <-ctx.Done():
		return nil, outcome, ctx.Err()
	case result := <-resultChannel:
		if result.Err != nil {
			// A speculative caller may own the shared fetch and then be canceled when
			// foreground work supersedes it. A still-live waiter gets one fresh turn
			// rather than inheriting cancellation from somebody else's context.
			if retrySharedCancellation && result.Shared && ctx.Err() == nil && errors.Is(result.Err, context.Canceled) {
				c.group.Forget(key)
				return c.message(ctx, namespace, messageID, fetch, false)
			}
			return nil, outcome, result.Err
		}
		loaded = result.Val
	}
	result, ok := loaded.(messageResult)
	if !ok {
		return nil, outcome, errors.New("message cache single-flight returned an unexpected result")
	}
	if result.outcome == OutcomeHit {
		return result.message, OutcomeHit, nil
	}
	if result.outcome == OutcomeOversized {
		return result.message, OutcomeOversized, nil
	}
	return result.message, outcome, nil
}

type messageResult struct {
	message *generated.Message
	outcome Outcome
}

func (c *Cache) recordMiss(outcome Outcome) {
	c.metrics.misses.Add(1)
	switch outcome {
	case OutcomeExpired:
		c.metrics.expired.Add(1)
	case OutcomeCorrupt:
		c.metrics.corrupt.Add(1)
	case OutcomeHit, OutcomeMiss, OutcomeOversized, OutcomeDisabled:
	}
}

func (c *Cache) read(namespace Namespace, messageID int64) (*generated.Message, Outcome, bool, error) {
	var message *generated.Message
	outcome := OutcomeMiss
	err := c.withLock(false, func() error {
		path := filepath.Join(c.root, c.entryName(namespace, messageID))
		data, readErr := readBoundedRegularFile(path)
		if readErr != nil {
			if errors.Is(readErr, os.ErrNotExist) {
				return nil
			}
			if errors.Is(readErr, errInvalidEntry) {
				outcome = OutcomeCorrupt
				_ = os.Remove(path)
				return nil
			}
			return readErr
		}
		var stored record
		if jsonErr := json.Unmarshal(data, &stored); jsonErr != nil || !stored.valid(namespace, messageID) {
			outcome = OutcomeCorrupt
			_ = os.Remove(path)
			return nil //nolint:nilerr // corruption is a cache miss, not a mail-read failure
		}
		if stored.ExpiresAt <= c.now().UnixNano() {
			outcome = OutcomeExpired
			_ = os.Remove(path)
			return nil
		}
		message = &stored.Message
		return nil
	})
	return message, outcome, message != nil, err
}

var errInvalidEntry = errors.New("invalid message cache entry")

func readBoundedRegularFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > maxEntryBytes {
		return nil, errInvalidEntry
	}
	if chmodErr := os.Chmod(path, 0o600); chmodErr != nil {
		return nil, chmodErr
	}
	file, err := os.Open(path) // #nosec G304 -- path is a digest and positive message ID under the cache root
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxEntryBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxEntryBytes {
		return nil, errInvalidEntry
	}
	return data, nil
}

type record struct {
	Version         int               `json:"version"`
	NamespaceDigest string            `json:"namespace"`
	MessageID       int64             `json:"message_id"`
	FetchedAt       int64             `json:"fetched_at"`
	ExpiresAt       int64             `json:"expires_at"`
	Message         generated.Message `json:"message"`
}

func (r record) valid(namespace Namespace, messageID int64) bool {
	return r.Version == cacheVersion && r.NamespaceDigest == namespace.digest &&
		r.MessageID == messageID && r.Message.Id == messageID && r.FetchedAt > 0 && r.ExpiresAt > r.FetchedAt
}

type recordMeta struct {
	Version         int    `json:"version"`
	NamespaceDigest string `json:"namespace"`
	MessageID       int64  `json:"message_id"`
	FetchedAt       int64  `json:"fetched_at"`
	ExpiresAt       int64  `json:"expires_at"`
}

func (m recordMeta) valid() bool {
	return m.Version == cacheVersion && len(m.NamespaceDigest) == sha256.Size*2 &&
		m.MessageID > 0 && m.FetchedAt > 0 && m.ExpiresAt > m.FetchedAt
}

func (c *Cache) put(namespace Namespace, messageID int64, message *generated.Message) (Outcome, error) {
	if message.Id != messageID {
		return OutcomeMiss, fmt.Errorf("fetched message ID %d does not match requested ID %d", message.Id, messageID)
	}
	now := c.now()
	stored := record{
		Version:         cacheVersion,
		NamespaceDigest: namespace.digest,
		MessageID:       messageID,
		FetchedAt:       now.UnixNano(),
		ExpiresAt:       now.Add(c.ttl).UnixNano(),
		Message:         *message,
	}
	data, err := json.Marshal(stored)
	if err != nil {
		return OutcomeMiss, fmt.Errorf("marshal message cache entry: %w", err)
	}
	if int64(len(data)) > maxEntryBytes || int64(len(data)) > c.maxBytes {
		c.metrics.oversized.Add(1)
		return OutcomeOversized, nil
	}

	err = c.withLock(true, func() error {
		entries, total, scanErr := c.scan(true)
		if scanErr != nil {
			return scanErr
		}
		name := c.entryName(namespace, messageID)
		candidates := entries[:0]
		for _, entry := range entries {
			if entry.name == name {
				total -= entry.size
				continue
			}
			candidates = append(candidates, entry)
		}
		sort.Slice(candidates, func(i, j int) bool {
			if candidates[i].expiresAt != candidates[j].expiresAt {
				return candidates[i].expiresAt < candidates[j].expiresAt
			}
			return candidates[i].name < candidates[j].name
		})
		for _, entry := range candidates {
			if total+int64(len(data)) <= c.maxBytes {
				break
			}
			if removeErr := os.Remove(filepath.Join(c.root, entry.name)); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
				return fmt.Errorf("evict message cache entry: %w", removeErr)
			}
			total -= entry.size
			c.metrics.evictions.Add(1)
		}
		if total+int64(len(data)) > c.maxBytes {
			return errors.New("message cache could not make room for an entry")
		}
		return writeAtomic(filepath.Join(c.root, name), data)
	})
	if err != nil {
		return OutcomeMiss, err
	}
	return OutcomeMiss, nil
}

func writeAtomic(path string, data []byte) error {
	directory := filepath.Dir(path)
	temporary, err := os.CreateTemp(directory, ".entry-*")
	if err != nil {
		return fmt.Errorf("create temporary message cache entry: %w", err)
	}
	temporaryPath := temporary.Name()
	defer func() { _ = os.Remove(temporaryPath) }()
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("secure temporary message cache entry: %w", err)
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("write temporary message cache entry: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("sync temporary message cache entry: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close temporary message cache entry: %w", err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return fmt.Errorf("replace message cache entry: %w", err)
	}
	return nil
}

type diskEntry struct {
	name      string
	size      int64
	expiresAt int64
}

func (c *Cache) scan(clean bool) ([]diskEntry, int64, error) {
	directory, err := os.Open(c.root) // #nosec G304 -- this is the configured cache root
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, 0, nil
		}
		return nil, 0, err
	}
	defer func() { _ = directory.Close() }()

	var entries []diskEntry
	var total int64
	seen := 0
	for {
		batch, readErr := directory.ReadDir(128)
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return nil, 0, readErr
		}
		for _, item := range batch {
			name := item.Name()
			if name == lockFilename {
				continue
			}
			path := filepath.Join(c.root, name)
			if strings.HasPrefix(name, ".entry-") {
				if clean {
					_ = os.Remove(path)
				}
				continue
			}
			if !strings.HasSuffix(name, entrySuffix) {
				continue
			}
			seen++
			if seen > c.scanLimit {
				return nil, 0, fmt.Errorf("message cache contains more than %d entries", c.scanLimit)
			}
			info, infoErr := item.Info()
			if infoErr != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > maxEntryBytes {
				if clean {
					_ = os.Remove(path)
					c.metrics.corrupt.Add(1)
				}
				continue
			}
			if chmodErr := os.Chmod(path, 0o600); chmodErr != nil {
				return nil, 0, chmodErr
			}
			file, openErr := os.Open(path) // #nosec G304 -- item is a direct child of the cache root
			if openErr != nil {
				return nil, 0, openErr
			}
			var meta recordMeta
			decodeErr := json.NewDecoder(io.LimitReader(file, maxEntryBytes+1)).Decode(&meta)
			_ = file.Close()
			if decodeErr != nil || !meta.valid() {
				if clean {
					_ = os.Remove(path)
					c.metrics.corrupt.Add(1)
				}
				continue
			}
			if meta.ExpiresAt <= c.now().UnixNano() {
				if clean {
					_ = os.Remove(path)
					c.metrics.expired.Add(1)
				}
				continue
			}
			entries = append(entries, diskEntry{name: name, size: info.Size(), expiresAt: meta.ExpiresAt})
			total += info.Size()
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
	}
	return entries, total, nil
}

func (c *Cache) entryName(namespace Namespace, messageID int64) string {
	return namespace.digest + "-" + strconv.FormatInt(messageID, 10) + entrySuffix
}

func (c *Cache) withLock(create bool, fn func() error) error {
	c.lockMu.Lock()
	defer c.lockMu.Unlock()
	if create {
		if err := secureDirectory(c.root); err != nil {
			return err
		}
	} else if info, err := os.Stat(c.root); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fn()
		}
		return err
	} else if !info.IsDir() {
		return fmt.Errorf("message cache path is not a directory: %s", c.root)
	} else if err := os.Chmod(c.root, 0o700); err != nil { // #nosec G302 -- this is a private directory mode
		return fmt.Errorf("secure message cache directory: %w", err)
	}
	if err := c.lock.Lock(); err != nil {
		return fmt.Errorf("lock message cache: %w", err)
	}
	defer func() { _ = c.lock.Unlock() }()
	_ = os.Chmod(filepath.Join(c.root, lockFilename), 0o600)
	return fn()
}

func secureDirectory(path string) error {
	if err := os.MkdirAll(path, 0o700); err != nil {
		return fmt.Errorf("create message cache directory: %w", err)
	}
	if err := os.Chmod(path, 0o700); err != nil { // #nosec G302 -- this is a private directory mode
		return fmt.Errorf("secure message cache directory: %w", err)
	}
	return nil
}

// Inspect cleans expired/corrupt entries and returns actual serialized bytes on disk.
func (c *Cache) Inspect() (Info, error) {
	info := Info{
		Path:     c.root,
		TTL:      c.ttl,
		MaxBytes: c.maxBytes,
		Enabled:  c.maxBytes > 0,
	}
	err := c.withLock(false, func() error {
		entries, size, scanErr := c.scan(true)
		if scanErr != nil {
			return scanErr
		}
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].expiresAt != entries[j].expiresAt {
				return entries[i].expiresAt < entries[j].expiresAt
			}
			return entries[i].name < entries[j].name
		})
		for c.maxBytes > 0 && len(entries) > 0 && size > c.maxBytes {
			entry := entries[0]
			entries = entries[1:]
			if removeErr := os.Remove(filepath.Join(c.root, entry.name)); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
				return fmt.Errorf("evict message cache entry: %w", removeErr)
			}
			size -= entry.size
			c.metrics.evictions.Add(1)
		}
		info.Entries = len(entries)
		info.SizeBytes = size
		return nil
	})
	info.Metrics = c.Metrics()
	return info, err
}

// Clear removes every cached message for every server and account. It leaves the lock
// file in place so another process cannot acquire a different inode mid-operation.
func (c *Cache) Clear() error {
	return c.withLock(true, func() error {
		directory, err := os.Open(c.root) // #nosec G304 -- this is the configured cache root
		if err != nil {
			return err
		}
		defer func() { _ = directory.Close() }()
		for {
			batch, readErr := directory.ReadDir(128)
			if readErr != nil && !errors.Is(readErr, io.EOF) {
				return readErr
			}
			for _, item := range batch {
				if item.Name() == lockFilename {
					continue
				}
				if removeErr := os.RemoveAll(filepath.Join(c.root, item.Name())); removeErr != nil {
					return fmt.Errorf("clear message cache: %w", removeErr)
				}
			}
			if errors.Is(readErr, io.EOF) {
				return nil
			}
		}
	})
}

// Metrics returns a race-safe process-local snapshot.
func (c *Cache) Metrics() Metrics {
	return Metrics{
		Hits:        c.metrics.hits.Load(),
		Misses:      c.metrics.misses.Load(),
		Expired:     c.metrics.expired.Load(),
		Corrupt:     c.metrics.corrupt.Load(),
		Oversized:   c.metrics.oversized.Load(),
		Evictions:   c.metrics.evictions.Load(),
		Disabled:    c.metrics.disabled.Load(),
		Fetches:     c.metrics.fetches.Load(),
		ReadErrors:  c.metrics.readErrors.Load(),
		WriteErrors: c.metrics.writeErrors.Load(),
	}
}
