package read

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/casefreeze/kit/contract"
	"github.com/casefreeze/kit/trustline"
	"github.com/casefreeze/kit/watch"
)

// fake answers from memory, and fails at the call named in failAt.
type fake struct {
	cases  []contract.Case
	failAt string
	holds  map[string]*contract.Hold
}

func (f fake) Held(_ context.Context, holder string) (*contract.Hold, error) {
	return f.holds[holder], f.fail("held")
}

var errDown = errors.New("server is down")

func (f fake) fail(call string) error {
	if f.failAt == call {
		return errDown
	}
	return nil
}

func (f fake) Config(context.Context) (contract.Config, error) {
	return contract.Config{Reviewer: "GREVIEWER", AnswerTime: 100}, f.fail("config")
}
func (f fake) TokenCode(context.Context) (string, error) { return "FAIR", f.fail("token") }
func (f fake) Issuer(context.Context) (string, error)    { return "GISSUER", f.fail("issuer") }
func (f fake) CaseCount(context.Context) (uint64, error) {
	return uint64(len(f.cases)), f.fail("count")
}

// Trustline says that the second holder can send and the third was only half frozen.
func (f fake) Trustline(_ context.Context, holder string) (trustline.State, error) {
	states := map[string]trustline.State{"second": trustline.Authorized, "third": trustline.Limited}
	state, ok := states[holder]
	if !ok {
		state = trustline.Revoked
	}
	return state, f.fail("trustline")
}
func (f fake) LedgerTime(context.Context) (uint64, error) { return 1_800_000_000, f.fail("time") }
func (f fake) Case(_ context.Context, id uint64) (contract.Case, error) {
	if id == 0 || id > uint64(len(f.cases)) {
		return contract.Case{}, contract.ErrNoSuchCase
	}
	if id == 1 {
		return f.cases[0], f.fail("case")
	}
	return f.cases[id-1], nil
}

// A hold is about an account, so it goes where a reader looks: on the account's open cases, or on its
// newest case when none is open.
func TestHoldsGoWhereTheAccountStands(t *testing.T) {
	hold := &contract.Hold{Until: 100}
	from := fake{
		cases: []contract.Case{
			{Holder: "closed", Ending: contract.Released}, {Holder: "closed", Ending: contract.Released},
			{Holder: "open"}, {Holder: "open", Ending: contract.Released}, {Holder: "free", Ending: contract.Released},
		},
		holds: map[string]*contract.Hold{"closed": hold, "open": hold},
	}
	record, err := All(context.Background(), "CRULES", from)
	if err != nil {
		t.Fatal(err)
	}
	// Newest first, so these are cases 5 down to 1.
	for i, want := range []*contract.Hold{nil, nil, hold, hold, nil} {
		if got := record.Cases[i].Hold; got != want {
			t.Errorf("case %d: %v, want %v", record.Cases[i].ID, got, want)
		}
	}
	from.failAt = "held"
	if _, err := All(context.Background(), "CRULES", from); !errors.Is(err, errDown) {
		t.Errorf("a hold that could not be read: %v", err)
	}
}

func TestAll(t *testing.T) {
	from := fake{cases: []contract.Case{{Holder: "first", Ending: contract.Released}, {Holder: "second"}, {Holder: "third"}}}
	record, err := All(context.Background(), "CRULES", from)
	if err != nil {
		t.Fatal(err)
	}
	if len(record.Cases) != 3 || record.Cases[0].ID != 3 || record.Cases[0].Holder != "third" || record.Cases[2].ID != 1 {
		t.Errorf("the cases are not newest first: %+v", record.Cases)
	}
	// Newest first: the third holder, then the second, then the first, whose case is closed.
	for i, want := range [][]watch.Warning{{watch.Incomplete, watch.Expired}, {watch.Bypassed, watch.Expired}, nil} {
		if got := record.Cases[i].Warnings; !slices.Equal(got, want) {
			t.Errorf("case %d has the warnings %q, want %q", record.Cases[i].ID, got, want)
		}
	}
	if record.Open() != 2 {
		t.Errorf("open is %d, want 2", record.Open())
	}
	if record.Contract != "CRULES" || record.Token != "FAIR" || record.Issuer != "GISSUER" || record.Rules.Reviewer != "GREVIEWER" {
		t.Errorf("got %+v", record)
	}
	if record.At.Unix() != 1_800_000_000 {
		t.Errorf("read at %v", record.At)
	}
}

func TestNoCasesIsFine(t *testing.T) {
	record, err := All(context.Background(), "CRULES", fake{})
	if err != nil || len(record.Cases) != 0 || record.Open() != 0 {
		t.Errorf("got %+v, %v", record, err)
	}
}

// The time the reviewer has comes from the rules, and is measured by the network's clock.
func TestAnAppealNobodyAnswered(t *testing.T) {
	said := &contract.Fingerprint{1}
	for waited, overdue := range map[uint64]bool{99: false, 100: true} {
		at := 1_800_000_000 - waited
		from := fake{cases: []contract.Case{{Holder: "first", Order: said, OrderedAt: at, Appeal: said, AppealedAt: at}}}
		record, err := All(context.Background(), "CRULES", from)
		if err != nil {
			t.Fatal(err)
		}
		if got := record.Cases[0].Warned(watch.AnswerOverdue); got != overdue {
			t.Errorf("waited %d: overdue is %v", waited, got)
		}
	}
}

// TestAnyFailedReadFailsAll: a case we could not read must never be left out without a word.
func TestAnyFailedReadFailsAll(t *testing.T) {
	for _, call := range []string{"time", "config", "token", "issuer", "count", "case", "trustline"} {
		record, err := All(context.Background(), "CRULES", fake{cases: make([]contract.Case, 2), failAt: call})
		if !errors.Is(err, errDown) {
			t.Errorf("%s failed, and the error is %v", call, err)
		}
		if len(record.Cases) != 0 {
			t.Errorf("%s failed, and %d cases came back", call, len(record.Cases))
		}
	}
	_, err := All(context.Background(), "CRULES", fake{cases: make([]contract.Case, 2), failAt: "case"})
	if err == nil || !strings.Contains(err.Error(), "case 1") {
		t.Errorf("the error does not say which case: %v", err)
	}
}
