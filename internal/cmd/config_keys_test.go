package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/basecamp/hey-cli/internal/config"
	"github.com/basecamp/hey-cli/internal/output"
	"github.com/basecamp/hey-cli/internal/tuikeymap"
)

func setupConfigKeysTest(t *testing.T, globalConfig string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("XDG_STATE_HOME", home)
	t.Setenv("XDG_CACHE_HOME", home)
	t.Setenv("HEY_NO_KEYRING", "1")
	t.Setenv("HEY_BASE_URL", "")
	dir := filepath.Join(home, "hey-cli")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(globalConfig), 0600); err != nil {
		t.Fatal(err)
	}
	previousCfg := cfg
	loaded, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	cfg = loaded
	t.Cleanup(func() { cfg = previousCfg })
}

func runConfigKeysCLI(t *testing.T, args ...string) (output.Response, error) {
	t.Helper()
	resetRootFlagsForTrustTest(t)
	root := newRootCmd()
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs(append([]string{"--json", "config", "keys"}, args...))
	err := root.Execute()
	var response output.Response
	if stdout.Len() > 0 {
		if decodeErr := json.Unmarshal(stdout.Bytes(), &response); decodeErr != nil && err == nil {
			t.Fatalf("decode output %q: %v", stdout.String(), decodeErr)
		}
	}
	return response, err
}

func assertConfigKeysError(t *testing.T, err error, fragment string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), fragment) {
		t.Fatalf("error = %v, want one containing %q", err, fragment)
	}
}

func TestConfigKeysListsResolvedBindings(t *testing.T) {
	setupConfigKeysTest(t, `{"tui":{"keybindings":{"mail.list.reply_later":["R"],"mail.reader.mark_unseen":["U"]}}}`)

	resp, err := runConfigKeysCLI(t, "--json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	data, err := json.Marshal(resp.Data)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatalf("decode data %s: %v", data, err)
	}
	status := map[string]string{}
	for _, row := range rows {
		status[row["action"].(string)] = row["status"].(string)
	}
	if status[tuikeymap.ActionMailReaderMarkUnseen] != "overridden" {
		t.Errorf("mark_unseen status = %q, want overridden", status[tuikeymap.ActionMailReaderMarkUnseen])
	}
	if status[tuikeymap.ActionBack] != "default" {
		t.Errorf("back status = %q, want default", status[tuikeymap.ActionBack])
	}
	for _, row := range rows {
		if row["action"] == tuikeymap.ActionMailReaderMarkUnseen {
			hasU := false
			for _, key := range row["keys"].([]any) {
				if key == "U" {
					hasU = true
				}
			}
			if !hasU {
				t.Errorf("mark_unseen resolved keys missing U: %v", row["keys"])
			}
		}
	}
}

func TestConfigKeysRejectsInvalidConfig(t *testing.T) {
	setupConfigKeysTest(t, `{"tui":{"keybindings":{"esc":["x"]}}}`)

	_, err := runConfigKeysCLI(t)
	assertConfigKeysError(t, err, "unknown TUI action")
}

func TestConfigKeysDefaultsListsActions(t *testing.T) {
	setupConfigKeysTest(t, `{}`)

	resp, err := runConfigKeysCLI(t, "--json", "defaults")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(resp.Data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"mail.list.reply_later"`) {
		t.Errorf("defaults output lacks reply later: %s", data)
	}
	if !strings.Contains(string(data), `"context":"mail.list"`) {
		t.Errorf("defaults output lacks action contexts: %s", data)
	}
}

func TestConfigKeysValidatePassesAndFails(t *testing.T) {
	setupConfigKeysTest(t, `{"tui":{"keybindings":{"mail.reader.mark_unseen":["U"]}}}`)

	if _, err := runConfigKeysCLI(t, "--json", "validate"); err != nil {
		t.Fatalf("validate of a valid config: %v", err)
	}

	setupConfigKeysTest(t, `{"tui":{"keybindings":123}}`)
	_, err := runConfigKeysCLI(t, "--json", "validate")
	assertConfigKeysError(t, err, "invalid TUI configuration")

	setupConfigKeysTest(t, `{"tui":{"keybindings":{"mail.list.reply_later":[]}}}`)
	_, err = runConfigKeysCLI(t, "--json", "validate")
	assertConfigKeysError(t, err, "must have at least one key")
}

func TestConfigKeysSetPersistsOverride(t *testing.T) {
	setupConfigKeysTest(t, `{}`)

	if _, err := runConfigKeysCLI(t, "--json", "set", "mail.reader.mark_unseen", "U"); err != nil {
		t.Fatal(err)
	}

	reloaded, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.TUI.Keybindings["mail.reader.mark_unseen"]; len(got) != 1 || got[0] != "U" {
		t.Errorf("saved override = %v, want [U]", got)
	}

	resp, err := runConfigKeysCLI(t, "--json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mustJSON(t, resp.Data)), `"status":"overridden"`) {
		t.Errorf("listed status after set does not reflect the override: %s", string(mustJSON(t, resp.Data)))
	}
}

func TestConfigKeysSetRejectsBadKeysAndActions(t *testing.T) {
	setupConfigKeysTest(t, `{}`)

	_, err := runConfigKeysCLI(t, "--json", "set", "mail.list.next", "ctrl+c")
	assertConfigKeysError(t, err, "is reserved")

	_, err = runConfigKeysCLI(t, "--json", "set", "mail.list.teleport", "t")
	assertConfigKeysError(t, err, "unknown TUI action")
}

func TestConfigKeysUnbindRejectsRequiredAndUnbindsOptional(t *testing.T) {
	setupConfigKeysTest(t, `{}`)

	_, err := runConfigKeysCLI(t, "--json", "unbind", "mail.list.reply_later")
	assertConfigKeysError(t, err, "must have at least one key")

	if _, err := runConfigKeysCLI(t, "--json", "unbind", "mail.list.reload"); err != nil {
		t.Fatal(err)
	}
	reloaded, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	got, present := reloaded.TUI.Keybindings["mail.list.reload"]
	if !present || got != nil {
		t.Errorf("unbound reload override = %v (present %v), want explicit empty", got, present)
	}

	resp, err := runConfigKeysCLI(t, "--json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(mustJSON(t, resp.Data), &rows); err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row["action"] == tuikeymap.ActionMailListReload && row["status"] != "unbound" {
			t.Errorf("reload status = %v, want unbound", row["status"])
		}
	}
}

func TestConfigKeysResetClearsOverride(t *testing.T) {
	setupConfigKeysTest(t, `{"tui":{"keybindings":{"mail.reader.mark_unseen":["U"]}}}`)

	if _, err := runConfigKeysCLI(t, "--json", "reset", "mail.reader.mark_unseen"); err != nil {
		t.Fatal(err)
	}
	reloaded, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, present := reloaded.TUI.Keybindings["mail.reader.mark_unseen"]; present {
		t.Error("reset left the override behind")
	}
	keys, err := tuikeymap.Resolve(reloaded.TUI.Keybindings)
	if err != nil {
		t.Fatal(err)
	}
	if got := keys.Primary(tuikeymap.ActionMailReaderMarkUnseen); got != "u" {
		t.Errorf("reset did not restore the default: primary = %q", got)
	}
}

func mustJSON(t *testing.T, data any) []byte {
	t.Helper()
	encoded, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}
