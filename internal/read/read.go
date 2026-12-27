// Package read collects everything the record shows about one CaseFreeze deployment.
package read

import (
	"context"
	"fmt"
	"time"

	"github.com/casefreeze/kit/contract"
)

// Source is what has to be read. The kit's chain.Client is one.
type Source interface {
	Config(ctx context.Context) (contract.Config, error)
	TokenCode(ctx context.Context) (string, error)
	Issuer(ctx context.Context) (string, error)
	CaseCount(ctx context.Context) (uint64, error)
	Case(ctx context.Context, id uint64) (contract.Case, error)
	Bypassed(ctx context.Context, holder string) (bool, error)
	LedgerTime(ctx context.Context) (uint64, error)
}

// Case is one case, its number, and whether someone has gone around it.
type Case struct {
	ID uint64
	contract.Case
	// Bypassed means the case is open and the account can send all the same.
	Bypassed bool
}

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
		c, err := from.Case(ctx, id)
		if err != nil {
			return Record{}, fmt.Errorf("case %d: %w", id, err)
		}
		found := Case{ID: id, Case: c}
		if c.Ending == contract.Open {
			if found.Bypassed, err = from.Bypassed(ctx, c.Holder); err != nil {
				return Record{}, fmt.Errorf("whether case %d was gone around: %w", id, err)
			}
		}
		record.Cases = append(record.Cases, found)
	}
	return record, nil
}
