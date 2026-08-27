package cmd

import (
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/basecamp/hey-cli/internal/apierr"
	"github.com/basecamp/hey-cli/internal/output"
	"github.com/basecamp/hey-cli/internal/tuikeymap"
)

func newConfigKeysCommand() *cobra.Command {
	keys := &cobra.Command{
		Use:   "keys",
		Short: "List and change TUI keybindings",
		Example: `  hey config keys
  hey config keys set mail.reader.mark_unseen U
  hey config keys unbind mail.list.reload
  hey config keys reset mail.reader.mark_unseen`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return listResolvedKeybindings(cmd)
		},
	}
	keys.AddCommand(newConfigKeysDefaultsCommand())
	keys.AddCommand(newConfigKeysValidateCommand())
	keys.AddCommand(newConfigKeysSetCommand())
	keys.AddCommand(newConfigKeysUnbindCommand())
	keys.AddCommand(newConfigKeysResetCommand())
	return keys
}

func newConfigKeysDefaultsCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "defaults",
		Short: "List built-in TUI actions and their default keys",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			catalog := tuikeymap.Catalog()
			type row struct {
				Action      string            `json:"action"`
				Context     tuikeymap.Context `json:"context"`
				Description string            `json:"description"`
				Keys        []string          `json:"keys"`
				Required    bool              `json:"required"`
			}
			rows := make([]row, 0, len(catalog))
			for _, action := range catalog {
				rows = append(rows, row{
					Action:      action.Name,
					Context:     action.Context,
					Description: action.Description,
					Keys:        slices.Clone(action.Defaults),
					Required:    action.Required,
				})
			}
			if writer.IsStyled() {
				table := newTable(cmd.OutOrStdout())
				table.addRow([]string{"Action", "Context", "Description", "Keys", "Required"})
				for _, r := range rows {
					required := ""
					if r.Required {
						required = "yes"
					}
					table.addRow([]string{r.Action, string(r.Context), r.Description, strings.Join(r.Keys, "/"), required})
				}
				table.print()
				return nil
			}
			return writeOK(rows, output.WithSummary(fmt.Sprintf("%d TUI actions", len(rows))))
		},
	}
}

func newConfigKeysValidateCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "validate",
		Short: "Validate the global TUI keybinding configuration",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := cfg.TUI.Error(); err != nil {
				return err
			}
			if _, err := tuikeymap.Resolve(cfg.TUI.Keybindings); err != nil {
				return err
			}
			summary := "TUI keybindings are valid"
			if writer.IsStyled() {
				fmt.Fprintln(cmd.OutOrStdout(), summary+".")
				return nil
			}
			return writeOK(map[string]string{"status": "valid"}, output.WithSummary(summary))
		},
	}
}

func newConfigKeysSetCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "set <action> <key>...",
		Short: "Replace an action's TUI keybindings",
		Example: `  hey config keys set mail.reader.mark_unseen U
  hey config keys set mail.reader.line_down down j`,
		Args: cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			action, keys := args[0], args[1:]
			return saveKeybindingChange(cmd, action, keys)
		},
	}
}

func newConfigKeysUnbindCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "unbind <action>",
		Short: "Remove every key from an optional TUI action",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return saveKeybindingChange(cmd, args[0], nil)
		},
	}
}

func newConfigKeysResetCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "reset <action>",
		Short: "Restore an action's default TUI keybindings",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			action := args[0]
			if err := cfg.TUI.Error(); err != nil {
				return err
			}
			if tuikeymap.Description(action) == "" {
				return apierr.ErrUsage(fmt.Sprintf("unknown TUI action %q", action))
			}
			overrides := cloneKeybindings(cfg.TUI.Keybindings)
			if _, present := overrides[action]; !present {
				summary := fmt.Sprintf("%s already uses its default keys", action)
				if writer.IsStyled() {
					fmt.Fprintln(cmd.OutOrStdout(), summary+".")
					return nil
				}
				return writeOK(map[string]string{"action": action}, output.WithSummary(summary))
			}
			delete(overrides, action)
			if err := cfg.SaveTUIKeybindings(overrides); err != nil {
				return err
			}
			keys, err := resolvedKeys(action)
			if err != nil {
				return err
			}
			line := fmt.Sprintf("Reset %s to %s", action, strings.Join(keys, "/"))
			return writeMutationLine(cmd, line, "Reset "+action+" to its default keys",
				map[string]any{"action": action, "keys": keys})
		},
	}
}

// saveKeybindingChange validates and persists one action's override. An empty key set
// unbinds an optional action; a required action rejects it.
func saveKeybindingChange(cmd *cobra.Command, action string, keys []string) error {
	if err := cfg.TUI.Error(); err != nil {
		return err
	}
	overrides := cloneKeybindings(cfg.TUI.Keybindings)
	if len(keys) == 0 {
		overrides[action] = nil
	} else {
		overrides[action] = slices.Clone(keys)
	}
	if _, err := tuikeymap.Resolve(overrides); err != nil {
		return apierr.ErrUsageHint(err.Error(), "Run 'hey config keys validate' for details")
	}
	if err := cfg.SaveTUIKeybindings(overrides); err != nil {
		return err
	}
	verb := "Set"
	if len(keys) == 0 {
		verb = "Unbound"
	}
	line := fmt.Sprintf("%s %s to %s", verb, action, strings.Join(keys, "/"))
	if len(keys) == 0 {
		line = fmt.Sprintf("%s %s", verb, action)
	}
	summary := line
	return writeMutationLine(cmd, line+".", summary,
		map[string]any{"action": action, "keys": keys})
}

func listResolvedKeybindings(cmd *cobra.Command) error {
	if err := cfg.TUI.Error(); err != nil {
		return err
	}
	keys, err := tuikeymap.Resolve(cfg.TUI.Keybindings)
	if err != nil {
		return err
	}
	catalog := tuikeymap.Catalog()
	type bindingRow struct {
		Action      string            `json:"action"`
		Context     tuikeymap.Context `json:"context"`
		Description string            `json:"description"`
		Keys        []string          `json:"keys"`
		Status      string            `json:"status"`
	}
	rows := make([]bindingRow, 0, len(catalog))
	for _, action := range catalog {
		resolved := keys.Keys(action.Name)
		status := "default"
		if _, overridden := cfg.TUI.Keybindings[action.Name]; overridden {
			status = "overridden"
		}
		if len(resolved) == 0 {
			status = "unbound"
		}
		rows = append(rows, bindingRow{
			Action:      action.Name,
			Context:     action.Context,
			Description: action.Description,
			Keys:        resolved,
			Status:      status,
		})
	}
	if writer.IsStyled() {
		table := newTable(cmd.OutOrStdout())
		table.addRow([]string{"Action", "Context", "Description", "Keys", "Status"})
		for _, r := range rows {
			table.addRow([]string{r.Action, string(r.Context), r.Description, strings.Join(r.Keys, "/"), r.Status})
		}
		table.print()
		return nil
	}
	return writeOK(rows,
		output.WithSummary(fmt.Sprintf("%d TUI actions", len(rows))),
	)
}

func cloneKeybindings(keybindings map[string][]string) map[string][]string {
	cloned := make(map[string][]string, len(keybindings))
	for action, keys := range keybindings {
		if len(keys) == 0 {
			cloned[action] = nil
			continue
		}
		cloned[action] = slices.Clone(keys)
	}
	return cloned
}

func resolvedKeys(action string) ([]string, error) {
	if err := cfg.TUI.Error(); err != nil {
		return nil, err
	}
	keys, err := tuikeymap.Resolve(cfg.TUI.Keybindings)
	if err != nil {
		return nil, err
	}
	return keys.Keys(action), nil
}
