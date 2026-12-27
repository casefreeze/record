package tryit

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/casefreeze/kit/chain"
)

// The whole story on the real test network. It takes a minute or two and needs the network, so it runs
// only when asked: CASEFREEZE_EXAMPLE=C... go test -run Testnet -v ./internal/tryit
func TestTheStoryOnTestnet(t *testing.T) {
	example := os.Getenv("CASEFREEZE_EXAMPLE")
	if example == "" {
		t.Skip("set CASEFREEZE_EXAMPLE to the address of a rules contract to run this")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	story, err := Start(ctx, NewTestnet(chain.TestnetRPC), example, func(said string) { t.Log(said) })
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		do      Action
		refused bool
		frozen  bool
		balance int64
		next    Action
	}{
		{Send, false, false, 90, Freeze},
		{Freeze, false, true, 90, Confirm},
		{Send, true, true, 90, Confirm},
		{Confirm, false, true, 90, Appeal},
		{Appeal, false, true, 90, Accept},
		{Accept, false, false, 90, ""},
		{Send, false, false, 80, ""},
	} {
		outcome, err := story.Do(ctx, step.do)
		if err != nil {
			t.Fatalf("%s: %v", step.do, err)
		}
		view, err := story.View(ctx)
		if err != nil {
			t.Fatalf("%s: %v", step.do, err)
		}
		t.Logf("%s: %s %+v", step.do, outcome.Text, view)
		if outcome.Refused != step.refused || view.Frozen != step.frozen || view.Balance != step.balance || view.Next != step.next {
			t.Fatalf("%s: got refused=%v %+v", step.do, outcome.Refused, view)
		}
	}
}
