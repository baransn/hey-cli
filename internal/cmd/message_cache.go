package cmd

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/basecamp/hey-cli/internal/config"
	"github.com/basecamp/hey-cli/internal/messagecache"
	"github.com/basecamp/hey-cli/internal/output"
	"github.com/basecamp/hey-cli/internal/terminal"
)

const messageCacheDirectory = "messages-v1"

var (
	messageCache    *messagecache.Cache
	messageReader   *messagecache.Reader
	messagePrefetch bool
)

func configureMessageCache() error {
	cache, reader, err := configuredMessageCache(cfg)
	if err != nil {
		return err
	}
	messageCache, messageReader = cache, reader
	settings, _ := cfg.MessageCache.Settings()
	messagePrefetch = reader != nil && settings.Prefetch == "visible"
	return nil
}

func configuredMessageCache(configuration *config.Config) (*messagecache.Cache, *messagecache.Reader, error) {
	settings, err := configuration.MessageCache.Settings()
	if err != nil {
		return nil, nil, err
	}
	cacheRoot := config.CacheDir()
	if cacheRoot == "" {
		return nil, nil, fmt.Errorf("could not determine message cache path")
	}
	cache, err := messagecache.New(messagecache.Options{
		Root:     filepath.Join(cacheRoot, messageCacheDirectory),
		TTL:      settings.TTL,
		MaxBytes: settings.MaxBytes,
	})
	if err != nil {
		return nil, nil, err
	}
	var reader *messagecache.Reader
	if settings.MaxBytes > 0 {
		reader, err = cache.ForServer(configuration.BaseURL)
	}
	return cache, reader, err
}

func newCacheCommand() *cobra.Command {
	command := &cobra.Command{
		Use:   "cache",
		Short: "Inspect and clear cached message bodies",
	}
	command.AddCommand(newCacheStatusCommand())
	command.AddCommand(newCacheClearCommand())
	return command
}

type messageCacheStatus struct {
	Enabled   bool                 `json:"enabled"`
	Path      string               `json:"path"`
	TTL       string               `json:"ttl"`
	MaxSize   string               `json:"max_size"`
	Prefetch  string               `json:"prefetch"`
	MaxBytes  int64                `json:"max_bytes"`
	SizeBytes int64                `json:"size_bytes"`
	Entries   int                  `json:"entries"`
	Metrics   messagecache.Metrics `json:"metrics"`
}

func newCacheStatusCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show message cache settings and disk usage",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			info, err := messageCache.Inspect()
			if err != nil {
				return err
			}
			resolved := cfg.MessageCache.Resolved()
			status := messageCacheStatus{
				Enabled:   info.Enabled,
				Path:      info.Path,
				TTL:       resolved.TTL,
				MaxSize:   resolved.MaxSize,
				Prefetch:  resolved.Prefetch,
				MaxBytes:  info.MaxBytes,
				SizeBytes: info.SizeBytes,
				Entries:   info.Entries,
				Metrics:   info.Metrics,
			}
			if writer.IsStyled() {
				state := "enabled"
				if !status.Enabled {
					state = "disabled"
				}
				table := newTable(cmd.OutOrStdout())
				table.addRow([]string{"Message cache", state})
				table.addRow([]string{"Location", terminal.SanitizeLine(status.Path)})
				table.addRow([]string{"TTL", terminal.SanitizeLine(status.TTL)})
				table.addRow([]string{"Maximum", terminal.SanitizeLine(status.MaxSize)})
				table.addRow([]string{"Prefetch", terminal.SanitizeLine(status.Prefetch)})
				table.addRow([]string{"Current", formatByteSize(status.SizeBytes)})
				table.addRow([]string{"Entries", fmt.Sprint(status.Entries)})
				table.print()
				return nil
			}
			return writeOK(status, output.WithSummary("Message cache status"))
		},
	}
}

func newCacheClearCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "clear",
		Short: "Delete all cached message bodies",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			before, err := messageCache.Inspect()
			if err != nil {
				return err
			}
			if err := messageCache.Clear(); err != nil {
				return err
			}
			result := map[string]any{
				"entries_removed": before.Entries,
				"bytes_removed":   before.SizeBytes,
			}
			summary := fmt.Sprintf("Cleared %d cached messages", before.Entries)
			return writeMutationLine(cmd, summary, summary, result)
		},
	}
}

func cacheStats() map[string]any {
	if messageCache == nil {
		return nil
	}
	metrics := messageCache.Metrics()
	return map[string]any{
		"hits":         metrics.Hits,
		"misses":       metrics.Misses,
		"expired":      metrics.Expired,
		"corrupt":      metrics.Corrupt,
		"oversized":    metrics.Oversized,
		"evictions":    metrics.Evictions,
		"disabled":     metrics.Disabled,
		"fetches":      metrics.Fetches,
		"read_errors":  metrics.ReadErrors,
		"write_errors": metrics.WriteErrors,
	}
}

func formatCacheDuration(duration time.Duration) string {
	if duration%(24*time.Hour) == 0 {
		return fmt.Sprintf("%dd", duration/(24*time.Hour))
	}
	return duration.String()
}
