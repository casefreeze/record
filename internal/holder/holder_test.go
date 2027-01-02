package holder

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/casefreeze/kit/casework"
	"github.com/casefreeze/kit/contract"
	"github.com/casefreeze/kit/trustline"
)

const holder = "GC3SVGA573SVB55W6LHKSDP5T3MBH4DZI5PIXR6L7I25V2IOQCNAKNEP"

var ctx = context.Background()

// chain is a rules contract with at most one case.
type chain struct {
	c        *contract.Case
	state    trustline.State
	now      uint64
	fail     error
	appealed []contract.Fingerprint
	released []string
	// unread makes reading the case fail once it has been released.
	unread bool
	// hold is the issuer's hold on the holder; nil is none.
	hold *contract.Hold
}

func (c *chain) Held(context.Context, string) (*contract.Hold, error) { return c.hold, nil }
func (c *chain) Deletable(context.Context, string) (bool, error)      { return false, nil }

func (c *chain) TokenCode(context.Context) (string, error) { return "DEMO", nil }
func (c *chain) Config(context.Context) (contract.Config, error) {
	return contract.Config{AnswerTime: 100}, nil
}
func (c *chain) LedgerTime(context.Context) (uint64, error) { return c.now, nil }
func (c *chain) CaseCount(context.Context) (uint64, error) {
	if c.c == nil {
		return 0, nil
	}
	return 1, nil
}
func (c *chain) OpenCases(ctx context.Context, _ string) (uint32, error) {
	n, _ := c.CaseCount(ctx)
	return uint32(n), c.fail
}
func (c *chain) Case(context.Context, uint64) (contract.Case, error) {
	if c.unread && len(c.released) > 0 {
		return contract.Case{}, errors.New("no answer")
	}
	return *c.c, nil
}
func (c *chain) ReleaseExpired(context.Context, string, uint64) error {
	c.released = append(c.released, "expired")
	return nil
}
func (c *chain) ReleaseUnanswered(context.Context, string, uint64) error {
	c.released = append(c.released, "unanswered")
	return nil
}
func (c *chain) Trustline(context.Context, string) (trustline.State, error) {
	return c.state, nil
}
func (c *chain) Appeal(_ context.Context, _ uint64, appeal contract.Fingerprint) error {
	c.appealed = append(c.appealed, appeal)
	return nil
}

// With no case open, a hold is the reason the holder is stopped, and saying there is none would be wrong.
func TestAHoldIsSaidToItsHolder(t *testing.T) {
	for _, tt := range []struct {
		now  uint64
		want string
	}{{100, "a hold on your account until"}, {500, "anyone can lift it"}} {
		view, err := Look(context.Background(), &chain{state: trustline.Revoked, now: tt.now, hold: &contract.Hold{Until: 500}}, holder)
		if err != nil {
			t.Fatal(err)
		}
		if !view.Frozen || !strings.Contains(view.Says, tt.want) || strings.Contains(view.Says, "no case says why") {
			t.Errorf("at %d: %+v", tt.now, view)
		}
	}
}

func opened() *contract.Case {
	return &contract.Case{Holder: holder, ExpiresAt: 200, Ending: contract.Open, Reason: contract.Fingerprint{0xaa}}
}

func ordered() *contract.Case {
	c := opened()
	c.Order, c.OrderedAt = &contract.Fingerprint{0xbb}, 100
	return c
}

func appealed() *contract.Case {
	c := ordered()
	c.Appeal, c.AppealedAt = &contract.Fingerprint{0xcc}, 110
	return c
}

func TestLookSaysHowTheHolderStands(t *testing.T) {
	court := ordered()
	court.Court = true
	for _, tt := range []struct {
		name              string
		chain             chain
		frozen, canAppeal bool
		says, next        string
	}{
		{"nothing against them", chain{state: trustline.Authorized}, false, false, "not frozen", ""},
		{"frozen with no case", chain{state: trustline.Revoked}, true, false, "no case says why", ""},
		{"never took the token", chain{state: trustline.Missing}, false, false, "not accepted", ""},
		{"no order yet", chain{c: opened(), state: trustline.Revoked, now: 100}, true, true, "You are frozen", "If no order comes by"},
		{"no order came", chain{c: opened(), state: trustline.Revoked, now: 200}, true, false, "You are frozen", "time has run out"},
		{"ordered", chain{c: ordered(), state: trustline.Revoked, now: 300}, true, true, "You are frozen", "starts the reviewer's time"},
		{"appealed", chain{c: appealed(), state: trustline.Revoked, now: 150}, true, false, "You are frozen", "The reviewer has until"},
		{"no answer came", chain{c: appealed(), state: trustline.Revoked, now: 210}, true, false, "You are frozen", "time has run out"},
		{"a court order", chain{c: court, state: trustline.Revoked, now: 300}, true, true, "You are frozen", "from a court"},
		{"offers left open", chain{c: ordered(), state: trustline.Limited, now: 150}, true, true, "can still be taken", "starts"},
		{"a case, but free", chain{c: ordered(), state: trustline.Authorized, now: 150}, false, true, "although a case is open", "starts"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			view, err := Look(ctx, &tt.chain, holder)
			if err != nil {
				t.Fatal(err)
			}
			if view.Frozen != tt.frozen || !strings.Contains(view.Says, tt.says) || view.Token != "DEMO" {
				t.Errorf("got %+v", view)
			}
			if tt.next == "" {
				if len(view.Cases) != 0 {
					t.Errorf("cases: %+v", view.Cases)
				}
				return
			}
			if len(view.Cases) == 1 && view.Cases[0].CanRelease != strings.Contains(tt.next, "time has run out") {
				t.Errorf("can release: %v", view.Cases[0].CanRelease)
			}
			if len(view.Cases) != 1 || view.Cases[0].CanAppeal != tt.canAppeal || !strings.Contains(view.Cases[0].Next, tt.next) {
				t.Errorf("got %+v", view.Cases)
			}
		})
	}
}

func TestAFailedReadIsNotNotFrozen(t *testing.T) {
	failed := errors.New("no answer")
	view, err := Look(ctx, &chain{fail: failed, state: trustline.Authorized}, holder)
	if !errors.Is(err, failed) || view.Says != "" {
		t.Errorf("got %+v, %v", view, err)
	}
}

func TestAppealSendsTheFingerprint(t *testing.T) {
	rules := &chain{c: ordered(), state: trustline.Revoked}
	if err := Appeal(ctx, rules, rules, holder, 1, strings.Repeat("ab", 32)); err != nil {
		t.Fatal(err)
	}
	if len(rules.appealed) != 1 || rules.appealed[0][0] != 0xab {
		t.Errorf("sent %x", rules.appealed)
	}
}

func TestNoAppealIsSentThatShouldNotBe(t *testing.T) {
	good := strings.Repeat("ab", 32)
	someoneElse := ordered()
	someoneElse.Holder = "GBYTA2DSAZHBJEZFDYKW57MJSN6VH5B3PXPF3KFSBO7ZBQQTXBT4GBAP"
	for _, tt := range []struct {
		name        string
		c           *contract.Case
		fingerprint string
		want        error
	}{
		{"not hexadecimal", ordered(), "zz", ErrNotAFingerprint},
		{"too short", ordered(), "abcd", ErrNotAFingerprint},
		{"an empty file", ordered(), "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855", ErrEmptyDocument},
		{"already appealed", appealed(), good, contract.ErrAlreadyAppealed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rules := &chain{c: tt.c}
			if err := Appeal(ctx, rules, rules, holder, 1, tt.fingerprint); !errors.Is(err, tt.want) {
				t.Errorf("got %v, want %v", err, tt.want)
			}
			if len(rules.appealed) != 0 {
				t.Error("something was sent")
			}
		})
	}
	rules := &chain{c: someoneElse}
	if err := Appeal(ctx, rules, rules, holder, 1, good); err == nil || len(rules.appealed) != 0 {
		t.Errorf("appealed someone else's case: %v", err)
	}
}

func TestReleaseSendsTheOneThatFits(t *testing.T) {
	for _, tt := range []struct {
		name  string
		chain chain
		want  string
	}{
		{"no order came", chain{c: opened(), now: 200}, "expired"},
		{"no answer came", chain{c: appealed(), now: 210}, "unanswered"},
		{"sent, and not read back", chain{c: opened(), now: 200, unread: true}, "expired"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := Release(ctx, &tt.chain, &tt.chain, holder, 1); err != nil {
				t.Fatal(err)
			}
			if len(tt.chain.released) != 1 || tt.chain.released[0] != tt.want {
				t.Errorf("sent %v, want %s", tt.chain.released, tt.want)
			}
		})
	}
}

func TestNothingIsReleasedEarly(t *testing.T) {
	rules := &chain{c: appealed(), now: 150}
	err := Release(ctx, rules, rules, holder, 1)
	if !errors.Is(err, casework.ErrNotLate) || len(rules.released) != 0 {
		t.Errorf("got %v, sent %v", err, rules.released)
	}
}
