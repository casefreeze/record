package tryit

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/casefreeze/kit/contract"
	"github.com/casefreeze/kit/setup"
	"github.com/stellar/go-stellar-sdk/keypair"
	"github.com/stellar/go-stellar-sdk/txnbuild"
)

// walking is a network and a rules contract that only write down what they are asked to do.
type walking struct {
	request setup.Request
	asked   []string
	// exists answers for the visitor's account, and made counts the accounts created.
	exists bool
	made   int
}

func (w *walking) Fund(context.Context, string) error { return nil }
func (w *walking) Exists(context.Context, string) (bool, error) {
	return w.exists, nil
}
func (w *walking) Send(_ context.Context, _ *keypair.Full, ops []txnbuild.Operation, _ ...*keypair.Full) (string, error) {
	for _, op := range ops {
		if _, ok := op.(*txnbuild.CreateAccount); ok {
			w.made++
		}
	}
	return "abc", nil
}
func (w *walking) Deploy(_ context.Context, _ *keypair.Full, request setup.Request, _ string, _ func(setup.Step)) (string, error) {
	w.request = request
	return "CRULES", nil
}
func (w *walking) Rules(string) (Rules, error) { return walkingRules{network: w}, nil }

type walkingRules struct {
	Rules
	network *walking
}

func (r walkingRules) Writer(keys ...*keypair.Full) Writer {
	return writer{network: r.network, signer: keys[0].Address()}
}

type writer struct {
	Writer
	network *walking
	signer  string
}

func (w writer) note(format string, args ...any) {
	w.network.asked = append(w.network.asked, w.signer+" "+fmt.Sprintf(format, args...))
}

func (w writer) Freeze(_ context.Context, officer, holder string, _ contract.Fingerprint) (uint64, error) {
	w.note("freeze by %s of %s", officer, holder)
	return 1, nil
}

func (w writer) Confirm(_ context.Context, officer string, id uint64, _ contract.Fingerprint, court bool) error {
	w.note("confirm %d by %s court=%v", id, officer, court)
	return nil
}

func (w writer) Appeal(_ context.Context, id uint64, _ contract.Fingerprint) error {
	w.note("appeal %d", id)
	return nil
}

func (w writer) Decide(_ context.Context, id uint64, upheld bool, _ contract.Fingerprint) error {
	w.note("decide %d upheld=%v", id, upheld)
	return nil
}

// Each button asks the contract for what its words say, signed by the one they name. Both of the
// reviewer's answers are walked: the test on testnet takes only one.
func TestEachStepIsSignedByTheOneItNames(t *testing.T) {
	network := &walking{}
	story, err := Start(context.Background(), network, "CEXAMPLE", func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	first, second := story.cast.First.Address(), story.cast.Second.Address()
	reviewer, holder := story.cast.Reviewer.Address(), story.cast.Holder.Address()
	if !slices.Equal(network.request.Officers, []string{first, second}) || network.request.Reviewer != reviewer {
		t.Errorf("the rules were set up with %+v", network.request)
	}

	for _, tt := range []struct {
		do    Action
		asked string
		says  string
	}{
		{Freeze, first + " freeze by " + first + " of " + holder, "Officer 1 froze"},
		{Confirm, second + " confirm 1 by " + second + " court=false", "Officer 2 attached"},
		{Appeal, holder + " appeal 1", "You appealed"},
		{Accept, reviewer + " decide 1 upheld=false", "agreed with you"},
		{Keep, reviewer + " decide 1 upheld=true", "agreed with the officers"},
	} {
		network.asked = nil
		outcome, err := story.Do(context.Background(), tt.do)
		if err != nil {
			t.Fatalf("%s: %v", tt.do, err)
		}
		if !slices.Equal(network.asked, []string{tt.asked}) {
			t.Errorf("%s asked for %q, want %q", tt.do, network.asked, tt.asked)
		}
		if !strings.Contains(outcome.Text, tt.says) {
			t.Errorf("%s says %q", tt.do, outcome.Text)
		}
	}
}
