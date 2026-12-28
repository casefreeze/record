package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const rules = "CBOQX7LFBLGSQEQU7ZUBEXPUMRD4C6RM2F3XBBCYEJRV4ZHWUU7MM5QV"

// nowhere answers nothing: every case here has to stop before the network is asked.
const nowhere = "http://127.0.0.1:1"

// A run that cannot carry its history on stops, and leaves what was written before as it was.
func TestAHistoryIsCarriedOnOrStartedOnPurpose(t *testing.T) {
	out := t.TempDir()
	written := map[string]string{"index.html": "the last good page", "outside.json": `{"contract":"another","since":1,"until":2,"found":[]}`}
	for name, content := range written {
		if err := os.WriteFile(filepath.Join(out, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, c := range map[string]struct {
		earlier    string
		newHistory bool
		says       string
	}{
		"neither":          {"", false, "give either -earlier"},
		"both":             {filepath.Join(out, "outside.json"), true, "give either -earlier"},
		"a report missing": {filepath.Join(out, "none.json"), false, "the earlier report"},
		"another's report": {filepath.Join(out, "outside.json"), false, "is for the contract"},
		"over a report":    {"", true, "is already there"},
	} {
		err := run(nowhere, rules, out, "", c.earlier, c.newHistory, false)
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: got %v", name, err)
		}
		for file, content := range written {
			if got, err := os.ReadFile(filepath.Join(out, file)); err != nil || string(got) != content {
				t.Errorf("%s: %s was changed", name, file)
			}
		}
	}
}
