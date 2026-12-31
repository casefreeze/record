package tryit

import (
	"context"
	"errors"
	"testing"

	"github.com/casefreeze/kit/chain"
	"github.com/casefreeze/kit/contract"
	"github.com/casefreeze/kit/trustline"
	"github.com/stellar/go-stellar-sdk/keypair"
	"github.com/stellar/go-stellar-sdk/txnbuild"
	"github.com/stellar/go-stellar-sdk/xdr"
)

// sending is a network that answers every send with err.
type sending struct {
	Network
	err error
}

func (s sending) Exists(context.Context, string) (bool, error) { return true, nil }
func (s sending) Send(context.Context, *keypair.Full, []txnbuild.Operation, ...*keypair.Full) (string, error) {
	return "abc", s.err
}

// refused is a payment the network put in a ledger and would not carry out.
func refused(t *testing.T, code xdr.PaymentResultCode) error {
	t.Helper()
	results := []xdr.OperationResult{{Code: xdr.OperationResultCodeOpInner, Tr: &xdr.OperationResultTr{
		Type: xdr.OperationTypePayment, PaymentResult: &xdr.PaymentResult{Code: code},
	}}}
	raw, err := xdr.MarshalBase64(xdr.TransactionResult{Result: xdr.TransactionResultResult{
		Code: xdr.TransactionResultCodeTxFailed, Results: &results,
	}})
	if err != nil {
		t.Fatal(err)
	}
	return &chain.FailedError{Hash: "abc", ResultXDR: raw}
}

// Only the network refusing because the sender is frozen may be told as "you are frozen".
func TestOnlyAFrozenPaymentIsCalledFrozen(t *testing.T) {
	cast, err := newCast()
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name    string
		err     error
		refused bool
		failed  bool
	}{
		{"went through", nil, false, false},
		{"frozen", refused(t, xdr.PaymentResultCodePaymentSrcNotAuthorized), true, false},
		{"not enough", refused(t, xdr.PaymentResultCodePaymentUnderfunded), false, true},
		{"lost", errors.New("no answer"), false, true},
	} {
		story := &Story{network: sending{err: tt.err}, cast: cast}
		outcome, err := story.Do(context.Background(), Send)
		if outcome.Refused != tt.refused || (err != nil) != tt.failed {
			t.Errorf("%s: got %+v and %v", tt.name, outcome, err)
		}
	}
}

func TestWhatTheStoryAsksForNext(t *testing.T) {
	said := &contract.Fingerprint{1}
	for _, tt := range []struct {
		name string
		c    contract.Case
		want Action
	}{
		{"frozen by one officer", contract.Case{}, Confirm},
		{"ordered", contract.Case{Order: said}, Appeal},
		{"appealed", contract.Case{Order: said, Appeal: said}, Accept},
		{"answered for the officers", contract.Case{Order: said, Appeal: said, Decision: said}, ""},
		{"closed", contract.Case{Order: said, Appeal: said, Ending: contract.AppealAccepted}, ""},
	} {
		if got := next(tt.c); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestAnUnknownActionIsRefused(t *testing.T) {
	cast, err := newCast()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (&Story{cast: cast}).Do(context.Background(), "dance"); err == nil {
		t.Error("an action that does not exist went through")
	}
}

// frozen is a rules contract with one open case on a frozen holder.
type frozen struct{ Rules }

func (frozen) CaseCount(context.Context) (uint64, error)           { return 1, nil }
func (frozen) Case(context.Context, uint64) (contract.Case, error) { return contract.Case{}, nil }
func (frozen) Balance(context.Context, string) (int64, error)      { return 90 * unit, nil }
func (frozen) Trustline(context.Context, string) (trustline.State, error) {
	return trustline.Limited, nil
}

// A step whose answer was lost may still have gone through, so how things stand is read all the same.
func TestAFailedStepStillSaysHowThingsStand(t *testing.T) {
	cast, err := newCast()
	if err != nil {
		t.Fatal(err)
	}
	story := &Story{network: sending{err: errors.New("no answer")}, rules: frozen{}, cast: cast}
	turn, err := story.Take(context.Background(), Send)
	if err != nil {
		t.Fatal(err)
	}
	if turn.Failed != "no answer" || turn.View.Balance != 90 || !turn.View.Frozen || turn.View.Next != Confirm {
		t.Errorf("got %+v", turn)
	}
}
