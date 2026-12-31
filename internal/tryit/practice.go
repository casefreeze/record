package tryit

import (
	"context"
	"fmt"

	"github.com/stellar/go-stellar-sdk/txnbuild"
)

// Trust has the visitor's own wallet accept the token that runs under the rules at this address.
type Trust func(ctx context.Context, rules, code, issuer string) error

// Practice freezes an account that is the visitor's own, so that they can appeal with their own wallet. The issuer,
// the officers and the reviewer are made here and forgotten afterwards. It returns the token, as CODE:ISSUER.
func Practice(ctx context.Context, network Network, example, holder string, accept Trust, say func(string)) (string, error) {
	cast, err := newCast()
	if err != nil {
		return "", err
	}
	exists, err := network.Exists(ctx, holder)
	if err != nil {
		return "", fmt.Errorf("looking for your account: %w", err)
	}
	var missing []string
	if !exists {
		missing = []string{holder}
	}
	address, err := setUp(ctx, network, cast, example, say, missing...)
	if err != nil {
		return "", err
	}

	say("Approve in your wallet: accept the made-up token " + Token)
	if err := accept(ctx, address, Token, cast.Issuer.Address()); err != nil {
		return "", fmt.Errorf("accepting the token: %w", err)
	}

	say("Giving you " + held + " " + Token)
	token := txnbuild.CreditAsset{Code: Token, Issuer: cast.Issuer.Address()}
	pay := &txnbuild.Payment{Destination: holder, Amount: held, Asset: token}
	if _, err := network.Send(ctx, cast.Issuer, []txnbuild.Operation{pay}); err != nil {
		return "", fmt.Errorf("giving you the tokens: %w", err)
	}

	say("Two officers freeze you")
	rules, err := network.Rules(address)
	if err != nil {
		return "", err
	}
	first, second := cast.First, cast.Second
	id, err := rules.Writer(first).Freeze(ctx, first.Address(), holder, fingerprint("reason"))
	if err != nil {
		return "", fmt.Errorf("freezing: %w", err)
	}
	if err := rules.Writer(second).Confirm(ctx, second.Address(), id, fingerprint("order"), false); err != nil {
		return "", fmt.Errorf("adding the order: %w", err)
	}
	return Token + ":" + cast.Issuer.Address(), nil
}
