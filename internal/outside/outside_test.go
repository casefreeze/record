package outside

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/casefreeze/kit/contract"
	"github.com/casefreeze/kit/history"

	"github.com/casefreeze/record/internal/read"
)

const holder, other = "GC3SVGA573SVB55W6LHKSDP5T3MBH4DZI5PIXR6L7I25V2IOQCNAKNEP", "GBYTA2DSAZHBJEZFDYKW57MJSN6VH5B3PXPF3KFSBO7ZBQQTXBT4GBAP"

var tx = strings.Repeat("ab", 32)

// A case of holder's that was open from 100 to 200, and one still open from 500.
var cases = []read.Case{
	{ID: 1, Case: contract.Case{Holder: holder, OpenedAt: 100, ClosedAt: 200, Ending: contract.Released}},
	{ID: 2, Case: contract.Case{Holder: holder, OpenedAt: 500}},
}

func change(kind history.Kind, account string, at uint64) history.Change {
	return history.Change{Kind: kind, Account: account, At: at, Tx: tx}
}

func TestFind(t *testing.T) {
	for name, tt := range map[string]struct {
		c     history.Change
		found bool
	}{
		"stopped with no case":          {change(history.Stopped, holder, 50), true},
		"stopped between cases":         {change(history.Stopped, holder, 300), true},
		"another account's case":        {change(history.Stopped, other, 150), true},
		"the second step of a freeze":   {change(history.Stopped, holder, 100), false},
		"revoked as the case closed":    {change(history.Stopped, holder, 200), false},
		"under an open case":            {change(history.Stopped, holder, 9000), false},
		"allowed while under a case":    {change(history.Allowed, holder, 150), true},
		"allowed under the open one":    {change(history.Allowed, holder, 600), true},
		"allowed when the case closed":  {change(history.Allowed, holder, 200), false},
		"allowed with no case":          {change(history.Allowed, other, 150), false},
		"taken, even under a case":      {change(history.Taken, holder, 150), true},
		"done by the rules contract":    {history.Change{Kind: history.Taken, Account: holder, At: 50, ByRules: true}, false},
		"stopped by the rules contract": {history.Change{Kind: history.Stopped, Account: other, At: 50, ByRules: true}, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := len(Find([]history.Change{tt.c}, cases)) == 1; got != tt.found {
				t.Errorf("found: %v", got)
			}
		})
	}
}

func finding(at uint64) Finding {
	return Finding{Kind: history.Stopped, Account: holder, At: at, Tx: tx}
}

func TestMerge(t *testing.T) {
	first := Merge(nil, "C1", history.Log{Since: 10, Until: 100}, []Finding{finding(50)})
	if first.Carried {
		t.Error("a first reading says it carries one on")
	}
	// The next reading overlaps: nothing twice, newest first, and the earlier start is kept.
	second := Merge(&first, "C1", history.Log{Since: 40, Until: 200}, []Finding{finding(50), finding(150)})
	if !second.Carried || second.Since != 10 || second.Until != 200 || len(second.Gaps) != 0 ||
		!slices.Equal(second.Found, []Finding{finding(150), finding(50)}) {
		t.Errorf("got %+v", second)
	}
	// A reading that starts after the last one ended leaves a gap, and keeps what had slipped out of the log.
	third := Merge(&second, "C1", history.Log{Since: 900, Until: 1000}, nil)
	if !slices.Equal(third.Gaps, []Gap{{From: 200, To: 900}}) || len(third.Found) != 2 {
		t.Errorf("got %+v", third)
	}
	other := Merge(&third, "C2", history.Log{Since: 900, Until: 1000}, nil)
	if other.Since != 900 || len(other.Found) != 0 || len(other.Gaps) != 0 {
		t.Errorf("another contract's report was carried on: %+v", other)
	}
}

func TestLoad(t *testing.T) {
	good := `{"contract":"C1","since":1,"until":2,"found":[{"kind":"stopped","account":"` + holder + `","at":1,"tx":"` + tx + `"}]}`
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/good":
			_, _ = w.Write([]byte(good))
		case "/broken":
			w.WriteHeader(http.StatusBadGateway)
		default:
			http.NotFound(w, r)
		}
	}))
	defer web.Close()
	file := filepath.Join(t.TempDir(), "outside.json")
	if err := os.WriteFile(file, []byte(good), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, from := range []string{web.URL + "/good", file} {
		report, err := Load(context.Background(), from, "C1")
		if err != nil || len(report.Found) != 1 {
			t.Errorf("%s: %+v, %v", from, report, err)
		}
	}
	// A report that is not there stops the run: it does not start a new history.
	for _, from := range []string{"", web.URL + "/none", file + ".none"} {
		if report, err := Load(context.Background(), from, "C1"); err == nil {
			t.Errorf("%q was read as a report: %+v", from, report)
		}
	}
	for name, content := range map[string]string{
		"not json": "<html>", "a link that is not one": strings.Replace(good, tx, "javascript:x", 1),
		"a kind nobody knows": strings.Replace(good, "stopped", "eaten", 1),
		"empty":               "", "nothing": "null", "no fields": "{}",
		"another contract": strings.Replace(good, "C1", "C2", 1),
		"no time":          strings.Replace(good, `"since":1,"until":2,`, "", 1),
		"time backwards":   strings.Replace(good, `"since":1`, `"since":3`, 1),
		"no list":          `{"contract":"C1","since":1,"until":2}`,
	} {
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(context.Background(), file, "C1"); err == nil {
			t.Errorf("%s was taken", name)
		}
	}
	if _, err := Load(context.Background(), web.URL+"/broken", "C1"); err == nil {
		t.Error("a server that fails was read as there being nothing")
	}
}
