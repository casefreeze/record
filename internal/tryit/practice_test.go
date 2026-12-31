package tryit

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stellar/go-stellar-sdk/keypair"
)

// The visitor's own account is frozen by two officers, on rules of its own, after its wallet accepted the token.
func TestPracticeFreezesTheVisitorsOwnAccount(t *testing.T) {
	holder := keypair.MustRandom().Address()
	network := &walking{}
	var accepted []string
	token, err := Practice(context.Background(), network, "CEXAMPLE", holder,
		func(_ context.Context, rules, code, issuer string) error {
			accepted = []string{rules, code, issuer}
			if len(network.asked) != 0 {
				t.Error("frozen before the token was accepted")
			}
			return nil
		}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	first, second := network.request.Officers[0], network.request.Officers[1]
	want := []string{first + " freeze by " + first + " of " + holder, second + " confirm 1 by " + second + " court=false"}
	if !slices.Equal(network.asked, want) {
		t.Errorf("asked for %q, want %q", network.asked, want)
	}
	code, issuer, _ := strings.Cut(token, ":")
	if code != Token || !slices.Equal(accepted, []string{"CRULES", Token, issuer}) {
		t.Errorf("token %q, accepted %q", token, accepted)
	}
}

func TestNobodyIsFrozenWhoDidNotAcceptTheToken(t *testing.T) {
	network := &walking{}
	declined := errors.New("declined")
	_, err := Practice(context.Background(), network, "CEXAMPLE", keypair.MustRandom().Address(),
		func(context.Context, string, string, string) error { return declined }, func(string) {})
	if !errors.Is(err, declined) || len(network.asked) != 0 {
		t.Errorf("got %v, and asked for %q", err, network.asked)
	}
}

// An account that is there already is not made again, which the network would refuse.
func TestOnlyAMissingAccountIsMade(t *testing.T) {
	holder := keypair.MustRandom().Address()
	for _, tt := range []struct {
		exists bool
		made   int
	}{{true, 3}, {false, 4}} {
		network := &walking{exists: tt.exists}
		_, err := Practice(context.Background(), network, "CEXAMPLE", holder,
			func(context.Context, string, string, string) error { return nil }, func(string) {})
		if err != nil {
			t.Fatal(err)
		}
		if network.made != tt.made {
			t.Errorf("with the account there %v: made %d accounts, want %d", tt.exists, network.made, tt.made)
		}
	}
}
