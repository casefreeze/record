package page

import (
	"strings"
	"testing"

	"github.com/casefreeze/kit/contract"
	"github.com/casefreeze/kit/history"

	"github.com/casefreeze/record/internal/outside"
	"github.com/casefreeze/record/internal/read"
)

// Tokens can sit in more than accounts, and the list must say what each address is. It links only
// those the explorer has a page for.
func TestAnAddressIsNamedForWhatItIs(t *testing.T) {
	const (
		muxed   = "MA7QYNF7SOWQ3GLR2BGMZEHXAVIRZA4KVWLTJJFC7MGXUA74P7UJUAAAAAAAAAAACJUQ"
		balance = "BAAD6DBUX6J22DMZOHIEZTEQ64CVCHEDRKWZONFEUL5Q26QD7R76RGR4TU"
		pool    = "LA7QYNF7SOWQ3GLR2BGMZEHXAVIRZA4KVWLTJJFC7MGXUA74P7UJUPJN"
	)
	var found []outside.Finding
	for _, address := range []string{holder, muxed, rules, balance, pool} {
		found = append(found, outside.Finding{Kind: history.Stopped, Account: address, At: noon, Tx: strings.Repeat("cd", 32)})
	}
	dir := t.TempDir()
	if err := Write(dir, read.Record{Contract: rules, Token: "FAIR", Issuer: issuer, Rules: contract.Config{Reviewer: issuer}}, outside.Report{Found: found}, "", Pages{}); err != nil {
		t.Fatal(err)
	}
	list := contents(t, dir, "index.html")
	short := func(address string) string { return address[:6] + "..." + address[len(address)-6:] }
	for address, want := range map[string]string{
		holder:  `account <a href="https://stellar.expert/explorer/testnet/account/` + holder + `">`,
		muxed:   "account " + short(muxed) + " was stopped",
		rules:   `contract <a href="https://stellar.expert/explorer/testnet/contract/` + rules + `">`,
		balance: "claimable balance " + short(balance) + " was stopped",
		pool:    "liquidity pool " + short(pool) + " was stopped",
	} {
		if !strings.Contains(list, want) {
			t.Errorf("%s: the list does not have %q", address, want)
		}
	}
}
