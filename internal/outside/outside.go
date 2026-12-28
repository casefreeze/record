// Package outside finds what was done to the token around the case rules, and keeps it: the network's
// own log only goes back about a week, so what one reading finds is carried on to the next.
package outside

import (
	"cmp"
	"slices"

	"github.com/casefreeze/kit/contract"
	"github.com/casefreeze/kit/history"

	"github.com/casefreeze/record/internal/read"
)

// Finding is one thing done around the rules.
type Finding struct {
	Kind    history.Kind `json:"kind"`
	Account string       `json:"account"`
	// Amount is what was taken, in the token's smallest unit.
	Amount int64 `json:"amount,omitempty"`
	// At is the ledger time, in seconds.
	At uint64 `json:"at"`
	Tx string `json:"tx"`
}

// Gap is a stretch of time nobody looked at.
type Gap struct {
	From uint64 `json:"from"`
	To   uint64 `json:"to"`
}

// Report is everything found so far, and the time it covers.
type Report struct {
	Contract string `json:"contract"`
	Since    uint64 `json:"since"`
	Until    uint64 `json:"until"`
	Gaps     []Gap  `json:"gaps,omitempty"`
	// Carried says that an earlier report is carried on here, and that this is not the first reading.
	Carried bool `json:"carried,omitempty"`
	// Found is newest first.
	Found []Finding `json:"found"`
}

// Find picks out of the log what was done around the rules. The log must have been read before the
// cases, so that every case opened while it was read is among them.
//
// The issuer's full revoke is the second step of a freeze, so stopping an account that is under a case
// is part of the rules. Allowing an account that has no case is ordinary business for some issuers.
func Find(changes []history.Change, cases []read.Case) []Finding {
	var found []Finding
	for _, change := range changes {
		if change.ByRules {
			continue
		}
		switch change.Kind {
		case history.Stopped:
			if under(cases, change.Account, change.At, true) {
				continue
			}
		case history.Allowed:
			if !under(cases, change.Account, change.At, false) {
				continue
			}
		}
		found = append(found, Finding{Kind: change.Kind, Account: change.Account, Amount: change.Amount, At: change.At, Tx: change.Tx})
	}
	return found
}

// under says whether the account had an open case at that time. atClose counts the very moment a case
// closed as still under it.
func under(cases []read.Case, account string, at uint64, atClose bool) bool {
	return slices.ContainsFunc(cases, func(c read.Case) bool {
		if c.Holder != account || at < c.OpenedAt {
			return false
		}
		return c.Ending == contract.Open || at < c.ClosedAt || atClose && at == c.ClosedAt
	})
}

// Merge adds what this reading found to what was found before. An earlier report of another contract is
// left out: it is another record.
func Merge(earlier *Report, address string, log history.Log, found []Finding) Report {
	report := Report{Contract: address, Since: log.Since, Until: log.Until, Found: slices.Clone(found)}
	if earlier != nil && earlier.Contract == address {
		report.Since, report.Gaps, report.Carried = earlier.Since, slices.Clone(earlier.Gaps), true
		report.Until = max(earlier.Until, log.Until)
		if log.Since > earlier.Until {
			report.Gaps = append(report.Gaps, Gap{From: earlier.Until, To: log.Since})
		}
		for _, old := range earlier.Found {
			if !slices.Contains(report.Found, old) {
				report.Found = append(report.Found, old)
			}
		}
	}
	slices.SortStableFunc(report.Found, func(a, b Finding) int {
		return cmp.Or(cmp.Compare(b.At, a.At), cmp.Compare(a.Tx, b.Tx), cmp.Compare(a.Account, b.Account))
	})
	if report.Found == nil {
		report.Found = []Finding{}
	}
	return report
}
