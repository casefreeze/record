// Package page writes the record as web pages.
package page

import (
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/casefreeze/kit/contract"

	"github.com/casefreeze/record/internal/outside"
	"github.com/casefreeze/record/internal/read"
)

//go:embed templates static
var files embed.FS

var helpers = template.FuncMap{
	"date":   date,
	"at":     func(seconds uint64) string { return date(moment(seconds)) },
	"units":  units,
	"done":   done,
	"named":  named,
	"linked": linked,
	"short":  func(address string) string { return address[:6] + "..." + address[len(address)-6:] },
	"span":   span,
	"now":    now,
	"alert":  alert,
	"held":   held,
	"open":   func(c read.Case) bool { return c.Ending == contract.Open },
	"day":    func(seconds uint64) string { return moment(seconds).Format("2 January 2006") },
	"hex":    func(f *contract.Fingerprint) string { return hex.EncodeToString(f[:]) },
	"iso":    func(t time.Time) string { return t.Format(time.RFC3339) },
	"count": func(n int, one, many string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprint(n) + " " + many
	},
	// explorer is a page where anyone can look an address up.
	"explorer": func(address string) string {
		kind := "contract"
		if strings.HasPrefix(address, "G") {
			kind = "account"
		}
		return "https://stellar.expert/explorer/testnet/" + kind + "/" + address
	},
}

// Pages says which pages that act on the network to write beside the record. Each needs its program built too.
type Pages struct {
	// Try is where a visitor walks through a freeze, playing every part.
	Try bool
	// Appeal is where a holder sees their case and appeals with their own wallet.
	Appeal bool
}

// Write writes the list and one page for each case into dir, and what was found around the rules, both
// on the list and as outside.json for the next reading. A note, if given, heads every page. The list links
// to each page that pages asks for.
func Write(dir string, record read.Record, report outside.Report, note string, pages Pages) error {
	list := map[string]any{"Root": "./", "Record": record, "Note": note, "Outside": report, "Pages": pages}
	if err := write(dir, "index.html", "list.html", list); err != nil {
		return err
	}
	for _, c := range record.Cases {
		data := map[string]any{"Root": "../../", "Record": record, "Note": note, "Case": c,
			"Appeal": appealLink(record, c, pages),
			"Story":  story(c, record.Rules.AnswerTime), "Around": during(report, c)}
		if err := write(dir, fmt.Sprintf("case/%d/index.html", c.ID), "case.html", data); err != nil {
			return err
		}
	}
	for _, live := range []struct {
		wanted       bool
		name, layout string
	}{{pages.Try, "try/index.html", "try.html"}, {pages.Appeal, "appeal/index.html", "appeal.html"}} {
		if !live.wanted {
			continue
		}
		// No note here: the page is not the record, and says itself what it is.
		data := map[string]any{"Root": "../", "Record": record, "Note": "", "Live": true}
		if err := write(dir, live.name, live.layout, data); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(report)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "outside.json"), raw, 0o644); err != nil {
		return err
	}
	static, err := fs.ReadDir(files, "static")
	if err != nil {
		return err
	}
	for _, entry := range static {
		content, err := files.ReadFile("static/" + entry.Name())
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, entry.Name()), content, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// appealLink leads from an open case to the page where its holder acts, when that page is written.
func appealLink(record read.Record, c read.Case, pages Pages) string {
	if !pages.Appeal || c.Ending != contract.Open {
		return ""
	}
	return "../../appeal/?token=" + url.QueryEscape(record.Token+":"+record.Issuer)
}

func write(dir, name, page string, data any) error {
	t, err := template.New("frame.html").Funcs(helpers).ParseFS(files, "templates/frame.html", "templates/"+page)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := t.Execute(out, data); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
