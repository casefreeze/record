// Package read collects everything the record shows about one CaseFreeze deployment.
package read

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/casefreeze/kit/contract"
	"github.com/casefreeze/kit/trustline"
	"github.com/casefreeze/kit/watch"
)

// Source is what has to be read. The kit's chain.Client is one.
type Source interface {
	Config(ctx context.Context) (contract.Config, error)
	TokenCode(ctx context.Context) (string, error)
	Issuer(ctx context.Context) (string, error)
	CaseCount(ctx context.Context) (uint64, error)
	Case(ctx context.Context, id uint64) (contract.Case, error)
	Trustline(ctx context.Context, holder string) (trustline.State, error)
	Held(ctx context.Context, holder string) (*contract.Hold, error)
	LedgerTime(ctx context.Context) (uint64, error)
}

// Case is one case, its number, and what needs attention about it.
type Case struct {
	ID uint64
	contract.Case
	// Warnings is as the kit's watch command would say it. A closed case has none.
	Warnings []watch.Warning
	// Hold is the issuer's hold on the account. It is set on the account's open cases, or on its newest
	// case if none is open, which is where a reader looks to learn how the account stands.
	Hold *contract.Hold
}

// Warned says whether the case has the warning.
func (c Case) Warned(w watch.Warning) bool { return slices.Contains(c.Warnings, w) }

// Record is every case of one token, newest first, and the rules they follow.
type Record struct {
	Contract string // the contract that holds the cases
	Token    string // the token's code, such as USDC
	Issuer   string
	Rules    contract.Config
	Cases    []Case
	// At is the network's time just before reading began, so nothing shown is older.
	At time.Time
}

// Open is how many cases are open.
func (r Record) Open() int {
	open := 0
	for _, c := range r.Cases {
		if c.Ending == contract.Open {
			open++
		}
	}
	return open
}

// All reads every case. Any failed read fails the whole thing, so that a case we could not read is never left out
// without a word.
func All(ctx context.Context, address string, from Source) (Record, error) {
	record := Record{Contract: address}
	now, err := from.LedgerTime(ctx)
	if err != nil {
		return Record{}, err
	}
	record.At = time.Unix(int64(now), 0).UTC()
	if record.Rules, err = from.Config(ctx); err != nil {
		return Record{}, fmt.Errorf("the rules: %w", err)
	}
	if record.Token, err = from.TokenCode(ctx); err != nil {
		return Record{}, fmt.Errorf("the token's name: %w", err)
	}
	if record.Issuer, err = from.Issuer(ctx); err != nil {
		return Record{}, fmt.Errorf("the issuer: %w", err)
	}
	count, err := from.CaseCount(ctx)
	if err != nil {
		return Record{}, fmt.Errorf("the number of cases: %w", err)
	}
	for id := count; id > 0; id-- {
		c, warnings, err := watch.Look(ctx, from, id, now, record.Rules.AnswerTime)
		if err != nil {
			return Record{}, fmt.Errorf("case %d: %w", id, err)
		}
		record.Cases = append(record.Cases, Case{ID: id, Case: c, Warnings: warnings})
	}
	if err := holds(ctx, from, record.Cases); err != nil {
		return Record{}, err
	}
	return record, nil
}

// holds reads the issuer's hold on each account that has had a case. cases are newest first.
func holds(ctx context.Context, from Source, cases []Case) error {
	open := map[string]bool{}
	for _, c := range cases {
		open[c.Holder] = open[c.Holder] || c.Ending == contract.Open
	}
	read, shown := map[string]*contract.Hold{}, map[string]bool{}
	for i, c := range cases {
		hold, seen := read[c.Holder]
		if !seen {
			var err error
			if hold, err = from.Held(ctx, c.Holder); err != nil {
				return fmt.Errorf("the hold on the account of case %d: %w", c.ID, err)
			}
			read[c.Holder] = hold
		}
		if c.Ending == contract.Open || !open[c.Holder] && !shown[c.Holder] {
			cases[i].Hold, shown[c.Holder] = hold, true
		}
	}
	return nil
}
