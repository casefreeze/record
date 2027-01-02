package page

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/casefreeze/kit/contract"
	"github.com/casefreeze/kit/history"
	"github.com/casefreeze/kit/watch"

	"github.com/casefreeze/record/internal/outside"
	"github.com/casefreeze/record/internal/read"
)

const (
	rules    = "CDA6YEL4OU2JXSHRNYPCIYVIIXFERJN3GB2XYQS3T677LTNIIWESGGXU"
	issuer   = "GBYTA2DSAZHBJEZFDYKW57MJSN6VH5B3PXPF3KFSBO7ZBQQTXBT4GBAP"
	officer  = "GBLA47MXCKETDGTBLO5VW76MJXSQZPMTQAFHXCE5W6GYUTLNCADBSTMR"
	holder   = "GC3SVGA573SVB55W6LHKSDP5T3MBH4DZI5PIXR6L7I25V2IOQCNAKNEP"
	noon     = 1_798_286_400 // 26 December 2026, 12:00 UTC
	anHour   = 3600
	oneToken = 10_000_000
)

func opened() read.Case {
	return read.Case{ID: 1, Case: contract.Case{Holder: holder, OpenedBy: officer, Reason: contract.Fingerprint{0xaa},
		OpenedAt: noon, ExpiresAt: noon + 72*anHour}}
}

func ordered() read.Case {
	c := opened()
	c.Order, c.OrderedAt, c.ExpiresAt = &contract.Fingerprint{0xbb}, noon+anHour, 0
	return c
}

func appealed() read.Case {
	c := ordered()
	c.Appeal, c.AppealedAt = &contract.Fingerprint{0xcc}, noon+2*anHour
	return c
}

func answered() read.Case {
	c := appealed()
	c.Decision = &contract.Fingerprint{0xdd}
	return c
}

func ended(c read.Case, how contract.Ending) read.Case {
	c.Ending, c.ClosedAt = how, noon+3*anHour
	return c
}

func court(c read.Case) read.Case { c.Court = true; return c }

func TestStory(t *testing.T) {
	const frozen, order, appeal, answer, closed = "The account was frozen", "An order was attached", "The holder appealed", "The reviewer answered", "The case was closed"
	for name, tt := range map[string]struct {
		c     read.Case
		steps []string
		notes []string
	}{
		"just opened":        {opened(), []string{frozen}, []string{"opened the case"}},
		"ran out":            {ended(opened(), contract.Expired), []string{frozen, closed}, []string{"ran out"}},
		"taken back early":   {ended(opened(), contract.Withdrawn), []string{frozen, closed}, []string{"before there was an order"}},
		"ordered":            {ordered(), []string{frozen, order}, []string{"no longer runs out"}},
		"by a court":         {court(ordered()), []string{frozen, order}, []string{"marked it as an order from a court"}},
		"lifted by officers": {ended(ordered(), contract.Released), []string{frozen, order, closed}, []string{"Two officers agreed to lift"}},
		"appealed":           {appealed(), []string{frozen, order, appeal}, nil},
		"appeal refused":     {answered(), []string{frozen, order, appeal, answer}, []string{"did not end the freeze"}},
		"appeal won":         {ended(answered(), contract.AppealAccepted), []string{frozen, order, appeal, answer, closed}, []string{"agreed with the holder", "won the appeal"}},
		"appeal and a court": {court(answered()), []string{frozen, order, appeal, answer}, []string{"cannot lift a court order"}},
	} {
		t.Run(name, func(t *testing.T) {
			var got []string
			notes := ""
			for _, step := range story(tt.c, anHour) {
				got = append(got, step.What)
				notes += step.Note + " "
			}
			if strings.Join(got, "|") != strings.Join(tt.steps, "|") {
				t.Errorf("got %q, want %q", got, tt.steps)
			}
			for _, want := range tt.notes {
				if !strings.Contains(notes, want) {
					t.Errorf("the notes do not say %q: %s", want, notes)
				}
			}
		})
	}
}

// TestCourtAnswerNeverSaysWhichWay: the contract does not keep it, so the page must not guess.
func TestCourtAnswerNeverSaysWhichWay(t *testing.T) {
	note := answer(court(answered()))
	for _, guess := range []string{"agreed", "refused", "upheld"} {
		if strings.Contains(note, guess) {
			t.Errorf("the page guesses: %s", note)
		}
	}
}

func TestMomentsNotKept(t *testing.T) {
	for _, step := range story(answered(), anHour) {
		known := step.What != "The reviewer answered"
		if known == step.When.IsZero() {
			t.Errorf("%s: the time is %v", step.What, step.When)
		}
	}
}

func TestNow(t *testing.T) {
	for want, c := range map[string]read.Case{
		"limit for one is 29 December 2026, 12:00 UTC": opened(),
		"Open, with an order":                          ordered(),
		"Closed. The holder won":                       ended(answered(), contract.AppealAccepted),
		"Closed.":                                      ended(ordered(), contract.Ending(99)),
	} {
		if got := now(c, time.Unix(noon, 0)); !strings.Contains(got, want) {
			t.Errorf("got %q, want %q in it", got, want)
		}
	}
}

// A freeze without an order is still open after its time limit, until somebody ends it. The page must not
// write the limit as if it were still ahead.
func TestATimeLimitThatPassed(t *testing.T) {
	c := opened()
	for at, want := range map[int64]string{
		noon + 72*anHour - 1: "The time limit for one is 29 December 2026, 12:00 UTC.",
		noon + 72*anHour:     "passed on 29 December 2026, 12:00 UTC, so anyone can end the case.",
	} {
		if got := now(c, time.Unix(at, 0)); !strings.Contains(got, want) {
			t.Errorf("read at %d: %q does not have %q", at, got, want)
		}
	}
}

func TestANoteHeadsEveryPage(t *testing.T) {
	dir := t.TempDir()
	record := read.Record{Contract: rules, Token: "FAIR", Issuer: issuer, Cases: []read.Case{opened()},
		At: time.Unix(noon, 0).UTC(), Rules: contract.Config{Reviewer: issuer}}
	if err := Write(dir, record, outside.Report{}, "Examples <b>only</b>.", Pages{}); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"index.html", "case/1/index.html"} {
		if got := contents(t, dir, file); !strings.Contains(got, `<p class="note">Examples &lt;b&gt;only&lt;/b&gt;.</p>`) {
			t.Errorf("%s does not carry the note as text", file)
		}
	}
	if strings.Contains(contents(t, written(t, "FAIR"), "index.html"), `class="note"`) {
		t.Error("an empty note was written")
	}
}

func TestUnits(t *testing.T) {
	for n, want := range map[int64]string{
		1: "0.0000001", oneToken: "1", 15_000_000: "1.5", 999 * oneToken: "999", 1000 * oneToken: "1,000",
		9223372036854775807: "922,337,203,685.4775807",
	} {
		if got := units(n); got != want {
			t.Errorf("%d: got %s, want %s", n, got, want)
		}
	}
}

func TestSpan(t *testing.T) {
	for seconds, want := range map[uint64]string{
		0: "no time", 1: "1 second", 90: "90 seconds", 60: "1 minute", 5400: "90 minutes", anHour: "1 hour",
		72 * anHour: "3 days", 86400: "1 day", 25 * anHour: "25 hours",
	} {
		if got := span(seconds); got != want {
			t.Errorf("%d: got %s, want %s", seconds, got, want)
		}
	}
}

func written(t *testing.T, token string, cases ...read.Case) string {
	t.Helper()
	dir := t.TempDir()
	record := read.Record{Contract: rules, Token: token, Issuer: issuer, Cases: cases, At: time.Unix(noon, 0).UTC(),
		Rules: contract.Config{Officers: []string{officer, holder}, Reviewer: issuer, EmergencyWindow: 72 * anHour, Cooldown: 24 * anHour, AnswerTime: 100 * anHour}}
	if err := Write(dir, record, outside.Report{Since: noon - anHour, Until: noon}, "", Pages{}); err != nil {
		t.Fatal(err)
	}
	return dir
}

func contents(t *testing.T, path ...string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(path...))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestPages(t *testing.T) {
	second := ended(answered(), contract.AppealAccepted)
	second.ID = 2
	dir := written(t, "FAIR", second, opened())
	for file, wants := range map[string][]string{
		"index.html": {"Freezes of FAIR", "<b>2</b> cases so far, <b>1</b> open", ">one CaseFreeze contract</a>", `href="case/2/"`, "Opened 26 December 2026", "3 days", "1 day",
			"testnet/contract/" + rules, "testnet/account/" + issuer, "None of the three was found in what was read", "This history is new", "from 26 December 2026, 11:00 UTC", "does not follow the tokens", "100 hours", "test network", "Read from the network on 26 December 2026, 12:00 UTC"},
		"case/1/index.html": {"The account was frozen", "aa00000000", "testnet/account/" + holder, "This page cannot tell you what it says"},
		"case/2/index.html": {"won the appeal", "dd00000000", `datetime="2026-12-26T14:00:00Z"`},
	} {
		got := contents(t, dir, file)
		for _, want := range wants {
			if !strings.Contains(got, want) {
				t.Errorf("%s does not have %q", file, want)
			}
		}
		if strings.Contains(got, "ZgotmplZ") || strings.Contains(got, "0001") && strings.Contains(got, "1 January 0001") {
			t.Errorf("%s has a value that was blocked or a date that is not there", file)
		}
	}
	if first, last := strings.Index(contents(t, dir, "index.html"), "Case 2"), strings.Index(contents(t, dir, "index.html"), "Case 1"); first > last {
		t.Error("the newest case is not first")
	}
}

func TestOneCaseAndNoCases(t *testing.T) {
	if got := contents(t, written(t, "FAIR", opened()), "index.html"); !strings.Contains(got, "<b>1</b> case so far") {
		t.Error("one case is written as if there were more")
	}
	if got := contents(t, written(t, "FAIR"), "index.html"); !strings.Contains(got, "<b>No case</b> had been opened") || strings.Contains(got, "cases so far") {
		t.Error("the page without cases does not say so in words")
	}
}

// A page that was not rebuilt still looks like a page, so every one says when it was read and when to doubt it.
func TestEveryPageSaysWhenItIsOld(t *testing.T) {
	dir := written(t, "FAIR", opened())
	for _, file := range []string{"index.html", "case/1/index.html"} {
		got := contents(t, dir, file)
		warning := strings.Index(got, "Read from the network on 26 December 2026, 12:00 UTC. This page does not update by itself")
		if warning < 0 || !strings.Contains(got, "more than two days ago, treat it as old") {
			t.Errorf("%s does not say when it is old", file)
		} else if warning > strings.Index(got, "<main") {
			t.Errorf("%s says so only after what it warns about", file)
		}
	}
}

// Closing a case does not mean the account can send again when the issuer has a hold on it.
func TestAHoldIsSaid(t *testing.T) {
	closed := ended(opened(), contract.Released)
	for _, tt := range []struct {
		name string
		c    read.Case
		want string
	}{
		{"beside an open case", opened(), "After its last case closes, the account stays stopped for 3 days."},
		{"running", closed, "left it stopped, until 26 December 2026, 13:00 UTC"},
		{"over", closed, "ended on 26 December 2026, 11:00 UTC"},
	} {
		tt.c.Hold = &contract.Hold{}
		switch tt.name {
		case "running":
			tt.c.Hold.Until = noon + anHour
		case "over":
			tt.c.Hold.Until = noon - anHour
		}
		dir := written(t, "FAIR", tt.c)
		for _, file := range []string{"index.html", "case/1/index.html"} {
			if !strings.Contains(contents(t, dir, file), tt.want) {
				t.Errorf("%s, %s does not have %q", tt.name, file, tt.want)
			}
		}
	}
	if got := contents(t, written(t, "FAIR", closed), "index.html"); strings.Contains(got, "has a hold") {
		t.Error("a hold is said where there is none")
	}
}

func TestTokenNameIsEscaped(t *testing.T) {
	dir := written(t, "<script>x", ordered())
	for _, file := range []string{"index.html", "case/1/index.html"} {
		if strings.Contains(contents(t, dir, file), "<script>") {
			t.Errorf("%s runs what a token is called", file)
		}
	}
}

// TestLinksInsideTheRecord follows every link that stays on the site.
func TestLinksInsideTheRecord(t *testing.T) {
	dir := written(t, "FAIR", opened())
	link := regexp.MustCompile(`href="([^"]*)"`)
	for _, from := range []string{"index.html", "case/1/index.html"} {
		for _, m := range link.FindAllStringSubmatch(contents(t, dir, from), -1) {
			if strings.HasPrefix(m[1], "https://") || strings.HasPrefix(m[1], "#") {
				continue
			}
			if _, err := os.Stat(filepath.Join(dir, filepath.Dir(from), m[1])); err != nil {
				t.Errorf("%s links to %q, which is not there", from, m[1])
			}
		}
	}
}

func TestNothingComesFromOtherSites(t *testing.T) {
	for _, name := range []string{"templates/frame.html", "templates/list.html", "templates/case.html", "static/style.css"} {
		raw, err := files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{"<script", "@import", "url(", "src=", "<iframe"} {
			if strings.Contains(string(raw), bad) {
				t.Errorf("%s has %s", name, bad)
			}
		}
	}
}

func TestAnAppealAndItsTimeLimit(t *testing.T) {
	c := appealed()
	if note := story(c, anHour)[2].Note; !strings.Contains(note, "26 December 2026, 15:00 UTC") {
		t.Errorf("the page does not say when the answer is due: %s", note)
	}
	if note := story(court(c), anHour)[2].Note; strings.Contains(note, "time limit") {
		t.Errorf("a court order waits for nobody: %s", note)
	}
	later := c
	later.OrderedAt = noon + 4*anHour
	if note := story(later, anHour)[2].Note; !strings.Contains(note, "26 December 2026, 17:00 UTC") {
		t.Errorf("the time is not counted from the order: %s", note)
	}
	none := c
	none.Order = nil
	if steps := story(none, anHour); !strings.Contains(steps[1].Note, "starts once there is an order") {
		t.Errorf("a freeze with no order has no date yet: %+v", steps)
	}
	if steps := story(ended(c, contract.Unanswered), anHour); !strings.Contains(steps[len(steps)-1].Note, "did not answer") {
		t.Errorf("got %+v", steps)
	}
}

func TestAnOpenCaseWhoseAccountCanSend(t *testing.T) {
	c := ordered()
	c.Warnings = []watch.Warning{watch.Bypassed}
	dir := written(t, "FAIR", c)
	for _, file := range []string{"index.html", "case/1/index.html"} {
		got := contents(t, dir, file)
		if !strings.Contains(got, "trustline is authorized") {
			t.Errorf("%s does not say so", file)
		}
		if strings.Contains(got, "went around the case") {
			t.Errorf("%s says how it happened, which the page cannot know", file)
		}
	}
}

// The holder can add the trustline again and it may not be frozen, so the page must not read as if the freeze holds.
func TestADeletedTrustlineIsSaid(t *testing.T) {
	c := ordered()
	c.Warnings = []watch.Warning{watch.NoTrustline}
	dir := written(t, "FAIR", c)
	for _, file := range []string{"index.html", "case/1/index.html"} {
		if !strings.Contains(contents(t, dir, file), "removed its trustline") {
			t.Errorf("%s does not say so", file)
		}
	}
}

// An appeal whose time has passed must not read as if the freeze simply stands, and a half-done freeze
// must be said on the list and on the case.
func TestWhatNeedsAttentionIsSaid(t *testing.T) {
	late := appealed()
	late.Warnings = []watch.Warning{watch.AnswerOverdue}
	half := ordered()
	half.ID, half.Warnings = 2, []watch.Warning{watch.Incomplete}
	fine := appealed()
	fine.ID, fine.Warnings = 3, []watch.Warning{watch.AppealWaiting}
	dir := written(t, "FAIR", late, half, fine)
	for file, says := range map[string][2]bool{
		"index.html":        {true, true},
		"case/1/index.html": {true, false},
		"case/2/index.html": {false, true},
		"case/3/index.html": {false, false},
	} {
		page := contents(t, dir, file)
		if got := strings.Contains(page, "anyone can now release the account"); got != says[0] {
			t.Errorf("%s says the answer is overdue: %v", file, got)
		}
		if got := strings.Contains(page, "This freeze is not complete"); got != says[1] {
			t.Errorf("%s says the freeze is not complete: %v", file, got)
		}
	}
}

func TestWhatWasDoneAroundTheRules(t *testing.T) {
	tx := strings.Repeat("cd", 32)
	report := outside.Report{Contract: rules, Since: noon, Until: noon + 9*anHour, Gaps: []outside.Gap{{From: noon + anHour, To: noon + 2*anHour}},
		Found: []outside.Finding{
			{Kind: history.Taken, Account: issuer, Amount: 5 * oneToken, At: noon + 4*anHour, Tx: tx},
			{Kind: history.Allowed, Account: holder, At: noon + 3*anHour, Tx: tx},
			{Kind: history.Stopped, Account: officer, At: noon + 2*anHour, Tx: tx},
		}}
	dir := t.TempDir()
	record := read.Record{Contract: rules, Token: "FAIR", Issuer: issuer, Cases: []read.Case{opened()}, At: time.Unix(noon, 0).UTC(), Rules: contract.Config{Reviewer: issuer}}
	report.Carried = true
	if err := Write(dir, record, report, "", Pages{}); err != nil {
		t.Fatal(err)
	}
	for file, wants := range map[string][]string{
		"index.html": {"had 5 FAIR taken back, not through a case", "was allowed to send FAIR again", "was stopped from sending FAIR, with no case",
			"testnet/tx/" + tx, "Nobody looked from 26 December 2026, 13:00 UTC", "carried on from earlier readings"},
		"case/1/index.html": {"Someone went around the rules", "was allowed to send FAIR again"},
		"outside.json":      {`"kind":"allowed"`, `"contract":"` + rules + `"`},
	} {
		for _, want := range wants {
			if !strings.Contains(contents(t, dir, file), want) {
				t.Errorf("%s does not have %q", file, want)
			}
		}
	}
	if strings.Contains(contents(t, dir, "case/1/index.html"), "taken back, not through") {
		t.Error("another account's finding is on the case page")
	}
}

func TestTheTryPage(t *testing.T) {
	record := read.Record{Contract: rules, Token: "DEMO", Issuer: issuer, At: time.Unix(noon, 0).UTC(),
		Rules: contract.Config{Officers: []string{officer, holder}, Reviewer: issuer}}
	for _, tryIt := range []bool{false, true} {
		dir := t.TempDir()
		if err := Write(dir, record, outside.Report{}, "A note.", Pages{Try: tryIt}); err != nil {
			t.Fatal(err)
		}
		if linked := strings.Contains(contents(t, dir, "index.html"), `href="try/"`); linked != tryIt {
			t.Errorf("tryIt %v: the list links to the page: %v", tryIt, linked)
		}
		if !tryIt {
			if _, err := os.Stat(filepath.Join(dir, "try")); !os.IsNotExist(err) {
				t.Error("wrote the page without being asked")
			}
			continue
		}
		page := contents(t, dir, "try", "index.html")
		// The visitor's copy runs the code of the contract whose record this is.
		for _, want := range []string{`data-example="` + rules + `"`, `src="../try.js"`, `src="wasm_exec.js"`} {
			if !strings.Contains(page, want) {
				t.Errorf("the page has no %s", want)
			}
		}
		// What heads and ends the record's pages is about a reading of the chain, not about this one.
		if strings.Contains(page, "A note.") || strings.Contains(page, "Read from the network") {
			t.Error("the record's note or reading time is on the try page")
		}
		// Every button the page has is an action the program knows.
		for _, action := range []string{"start", "send", "freeze", "confirm", "appeal", "accept", "keep"} {
			if !strings.Contains(page, `data-action="`+action+`"`) {
				t.Errorf("no button for %s", action)
			}
		}
	}
}

func TestTheHoldersPage(t *testing.T) {
	record := read.Record{Contract: rules, Token: "DEMO", Issuer: issuer, At: time.Unix(noon, 0).UTC(),
		Rules: contract.Config{Officers: []string{officer, holder}, Reviewer: issuer}}
	for _, asked := range []bool{false, true} {
		dir := t.TempDir()
		if err := Write(dir, record, outside.Report{}, "A note.", Pages{Appeal: asked}); err != nil {
			t.Fatal(err)
		}
		if linked := strings.Contains(contents(t, dir, "index.html"), `href="appeal/"`); linked != asked {
			t.Errorf("asked %v: the list links to the page: %v", asked, linked)
		}
		if !asked {
			if _, err := os.Stat(filepath.Join(dir, "appeal")); !os.IsNotExist(err) {
				t.Error("wrote the page without being asked")
			}
			continue
		}
		page := contents(t, dir, "appeal", "index.html")
		for _, want := range []string{`data-example="` + rules + `"`, `src="../appeal.js"`, `src="wallet.js"`,
			`src="wasm_exec.js"`, "Stellar test network only"} {
			if !strings.Contains(page, want) {
				t.Errorf("the page has no %s", want)
			}
		}
		if strings.Contains(page, "A note.") || strings.Contains(page, "Read from the network") {
			t.Error("the record's note or reading time is on the holder's page")
		}
		// The script looks up what the page must have.
		script := contents(t, dir, "appeal.js")
		for _, class := range []string{"holder", "said", "busy", "connect", "you", "token", "standing", "practice"} {
			if !strings.Contains(page, `class="`+class) && !strings.Contains(page, " "+class+`"`) {
				t.Errorf("the page has nothing of class %s", class)
			}
			if !strings.Contains(script, "."+class) {
				t.Errorf("the script does not use .%s", class)
			}
		}
	}
}

func TestAnOpenCaseLeadsToTheHoldersPage(t *testing.T) {
	open, closed := opened(), ended(answered(), contract.AppealAccepted)
	open.ID, closed.ID = 1, 2
	record := read.Record{Contract: rules, Token: "DEMO", Issuer: issuer, Cases: []read.Case{open, closed},
		At: time.Unix(noon, 0).UTC(), Rules: contract.Config{Reviewer: issuer}}
	link := `href="../../appeal/?token=DEMO%3a` + issuer + `"`
	for _, asked := range []bool{false, true} {
		dir := t.TempDir()
		if err := Write(dir, record, outside.Report{}, "", Pages{Appeal: asked}); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(strings.ToLower(contents(t, dir, "case", "1", "index.html")), strings.ToLower(link)); got != asked {
			t.Errorf("asked %v: the open case links to the page: %v", asked, got)
		}
		if strings.Contains(contents(t, dir, "case", "2", "index.html"), "appeal/?token=") {
			t.Error("a closed case links to the holder's page")
		}
	}
}
