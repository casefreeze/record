package page

import (
	"strings"

	"github.com/casefreeze/kit/contract"
	"github.com/casefreeze/kit/history"

	"github.com/casefreeze/record/internal/outside"
	"github.com/casefreeze/record/internal/read"
)

// named says what kind of thing an address is. Tokens can sit in more than accounts and contracts.
func named(address string) string {
	switch {
	case strings.HasPrefix(address, "G"), strings.HasPrefix(address, "M"):
		return "account"
	case strings.HasPrefix(address, "C"):
		return "contract"
	case strings.HasPrefix(address, "B"):
		return "claimable balance"
	}
	return "liquidity pool"
}

// linked says whether the explorer has a page for the address under its kind.
func linked(address string) bool {
	return strings.HasPrefix(address, "G") || strings.HasPrefix(address, "C")
}

// done says in words what was done around the rules.
func done(f outside.Finding, token string) string {
	switch f.Kind {
	case history.Stopped:
		return "was stopped from sending " + token + ", with no case"
	case history.Allowed:
		return "was allowed to send " + token + " again, while a case said it was frozen"
	}
	return "had " + units(f.Amount) + " " + token + " taken back, not through a case"
}

// during is what was done around the rules to the case's account while the case was open.
func during(report outside.Report, c read.Case) []outside.Finding {
	var found []outside.Finding
	for _, f := range report.Found {
		if f.Account == c.Holder && f.At >= c.OpenedAt && (c.Ending == contract.Open || f.At <= c.ClosedAt) {
			found = append(found, f)
		}
	}
	return found
}
