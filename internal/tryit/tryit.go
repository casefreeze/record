// Package tryit is the story a visitor walks through as the holder of a token that gets frozen. Every
// step happens on Stellar testnet, with accounts made for this one visit. The visitor's page holds the
// keys of everyone in it, so nothing is shared and nothing is kept.
package tryit

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"github.com/casefreeze/kit/chain"
	"github.com/casefreeze/kit/contract"
	"github.com/casefreeze/kit/setup"
	"github.com/casefreeze/kit/trustline"
	"github.com/stellar/go-stellar-sdk/keypair"
	"github.com/stellar/go-stellar-sdk/txnbuild"
	"github.com/stellar/go-stellar-sdk/xdr"
)

const (
	// Token is the made-up token of the story.
	Token = "DEMO"

	// Test XLM for each account, for fees. The testnet faucet gives the first one 10,000.
	allowance = "1000"
	held      = "100"
	sent      = "10"
	// The asset contract and the classic network both count in ten-millionths.
	unit = 10_000_000
)

// Action is something the visitor can do.
type Action string

const (
	Send    Action = "send"
	Freeze  Action = "freeze"
	Confirm Action = "confirm"
	Appeal  Action = "appeal"
	// Accept and Keep are the reviewer's two answers: the appeal is right, or the freeze is.
	Accept Action = "accept"
	Keep   Action = "keep"
)

// Network is what the story needs from the chain.
type Network interface {
	// Fund creates an account with test XLM.
	Fund(ctx context.Context, address string) error
	// Exists says whether there is an account at the address.
	Exists(ctx context.Context, address string) (bool, error)
	// Send puts ordinary operations on the chain and returns the transaction's hash.
	Send(ctx context.Context, payer *keypair.Full, ops []txnbuild.Operation, cosigners ...*keypair.Full) (string, error)
	// Deploy sets up a rules contract of the visitor's own, running the same code as example, hands the
	// token to it and returns its address.
	Deploy(ctx context.Context, issuer *keypair.Full, request setup.Request, example string, done func(setup.Step)) (string, error)
	// Rules opens a rules contract.
	Rules(address string) (Rules, error)
}

// Rules is one rules contract and its token.
type Rules interface {
	CaseCount(ctx context.Context) (uint64, error)
	Case(ctx context.Context, id uint64) (contract.Case, error)
	Balance(ctx context.Context, holder string) (int64, error)
	Trustline(ctx context.Context, holder string) (trustline.State, error)
	Writer(keys ...*keypair.Full) Writer
}

// Writer is the changes to a case that the story makes.
type Writer interface {
	contract.Freezer
	contract.Confirmer
	contract.Appealer
	contract.Decider
}

// Cast is everyone in the story.
type Cast struct {
	Issuer, First, Second, Reviewer, Holder, Friend *keypair.Full
}

func newCast() (Cast, error) {
	var cast Cast
	for _, role := range []**keypair.Full{&cast.Issuer, &cast.First, &cast.Second, &cast.Reviewer, &cast.Holder, &cast.Friend} {
		key, err := keypair.Random()
		if err != nil {
			return Cast{}, err
		}
		*role = key
	}
	return cast, nil
}

// Story is one visitor's run.
type Story struct {
	network Network
	rules   Rules
	address string
	cast    Cast
}

// Start makes the accounts, a rules contract and the tokens. say is told what is being done.
func Start(ctx context.Context, network Network, example string, say func(string)) (*Story, error) {
	cast, err := newCast()
	if err != nil {
		return nil, err
	}

	address, err := setUp(ctx, network, cast, example, say, cast.Holder.Address(), cast.Friend.Address())
	if err != nil {
		return nil, err
	}

	say("Giving you " + held + " " + Token)
	token := txnbuild.CreditAsset{Code: Token, Issuer: cast.Issuer.Address()}
	line, err := token.ToChangeTrustAsset()
	if err != nil {
		return nil, err
	}
	_, err = network.Send(ctx, cast.Issuer, []txnbuild.Operation{
		&txnbuild.ChangeTrust{Line: line, SourceAccount: cast.Holder.Address()},
		&txnbuild.ChangeTrust{Line: line, SourceAccount: cast.Friend.Address()},
		&txnbuild.Payment{Destination: cast.Holder.Address(), Amount: held, Asset: token},
	}, cast.Holder, cast.Friend)
	if err != nil {
		return nil, fmt.Errorf("giving you the tokens: %w", err)
	}

	rules, err := network.Rules(address)
	if err != nil {
		return nil, err
	}
	return &Story{network: network, rules: rules, address: address, cast: cast}, nil
}

// setUp makes the issuer's side of a story: its accounts, any others named, and a copy of the rules that the
// token takes its orders from. It returns the rules contract's address.
func setUp(ctx context.Context, network Network, cast Cast, example string, say func(string), others ...string) (string, error) {
	say("Making your test accounts")
	if err := network.Fund(ctx, cast.Issuer.Address()); err != nil {
		return "", fmt.Errorf("the test network's faucet did not answer: %w", err)
	}
	var accounts []txnbuild.Operation
	for _, account := range append([]string{cast.First.Address(), cast.Second.Address(), cast.Reviewer.Address()}, others...) {
		accounts = append(accounts, &txnbuild.CreateAccount{Destination: account, Amount: allowance})
	}
	if _, err := network.Send(ctx, cast.Issuer, accounts); err != nil {
		return "", fmt.Errorf("making the accounts: %w", err)
	}

	say("Setting up your own copy of the rules")
	address, err := network.Deploy(ctx, cast.Issuer, setup.Request{
		Code:            Token,
		Officers:        []string{cast.First.Address(), cast.Second.Address()},
		Reviewer:        cast.Reviewer.Address(),
		EmergencyWindow: 72 * time.Hour,
		Cooldown:        168 * time.Hour,
		AnswerTime:      336 * time.Hour,
	}, example, func(step setup.Step) { say("Done: " + string(step)) })
	if err != nil {
		return "", fmt.Errorf("setting up the rules: %w", err)
	}
	return address, nil
}

// Outcome is what an action did.
type Outcome struct {
	Text string `json:"text"`
	// Tx is the transaction, where the action was one of the visitor's own payments.
	Tx string `json:"tx,omitempty"`
	// Refused says the network would not do it.
	Refused bool `json:"refused,omitempty"`
}

// Turn is one action and how things stand after it.
type Turn struct {
	Outcome Outcome `json:"outcome"`
	View    View    `json:"view"`
	// Failed says why the action did not work. The view is still how things stand.
	Failed string `json:"failed,omitempty"`
}

// readingTime is how long reading how things stand may take.
const readingTime = time.Minute

// Take carries out one action and then reads how things stand. It reads after a failure too: a step may
// have gone through although the answer to it was lost. The error is a failure to read.
func (s *Story) Take(ctx context.Context, action Action) (Turn, error) {
	var turn Turn
	outcome, err := s.Do(ctx, action)
	turn.Outcome = outcome
	if err != nil {
		turn.Failed = err.Error()
	}
	// Its own time limit, because the failure may have been that the action used up all of ctx.
	reading, cancel := context.WithTimeout(context.WithoutCancel(ctx), readingTime)
	defer cancel()
	turn.View, err = s.View(reading)
	return turn, err
}

// Do carries out one action. The contract, not this program, decides whether it is allowed.
func (s *Story) Do(ctx context.Context, action Action) (Outcome, error) {
	holder := s.cast.Holder.Address()
	switch action {
	case Send:
		return s.send(ctx)
	case Freeze:
		first := s.cast.First
		_, err := s.rules.Writer(first).Freeze(ctx, first.Address(), holder, fingerprint("reason"))
		return Outcome{Text: "Officer 1 froze your tokens and recorded a reason."}, err
	case Confirm:
		second := s.cast.Second
		err := s.rules.Writer(second).Confirm(ctx, second.Address(), 1, fingerprint("order"), false)
		return Outcome{Text: "Officer 2 attached an order. The freeze no longer runs out."}, err
	case Appeal:
		err := s.rules.Writer(s.cast.Holder).Appeal(ctx, 1, fingerprint("appeal"))
		return Outcome{Text: "You appealed. Now the reviewer has to answer."}, err
	case Accept:
		err := s.rules.Writer(s.cast.Reviewer).Decide(ctx, 1, false, fingerprint("answer"))
		return Outcome{Text: "The reviewer agreed with you. The case is closed."}, err
	case Keep:
		err := s.rules.Writer(s.cast.Reviewer).Decide(ctx, 1, true, fingerprint("answer"))
		return Outcome{Text: "The reviewer agreed with the officers. Your tokens stay frozen."}, err
	}
	return Outcome{}, fmt.Errorf("there is no action called %q", action)
}

func (s *Story) send(ctx context.Context) (Outcome, error) {
	hash, err := s.network.Send(ctx, s.cast.Holder, []txnbuild.Operation{&txnbuild.Payment{
		Destination: s.cast.Friend.Address(), Amount: sent,
		Asset: txnbuild.CreditAsset{Code: Token, Issuer: s.cast.Issuer.Address()},
	}})
	var failed *chain.FailedError
	if errors.As(err, &failed) && frozenPayment(failed) {
		return Outcome{Text: "The network refused your payment: your tokens are frozen.", Tx: failed.Hash, Refused: true}, nil
	}
	if err != nil {
		return Outcome{}, err
	}
	return Outcome{Text: "You sent " + sent + " " + Token + " to a friend.", Tx: hash}, nil
}

// frozenPayment says the network refused the payment because the sender may not send.
func frozenPayment(failed *chain.FailedError) bool {
	var result xdr.TransactionResult
	if xdr.SafeUnmarshalBase64(failed.ResultXDR, &result) != nil {
		return false
	}
	results, ok := result.OperationResults()
	if !ok || len(results) != 1 || results[0].Tr == nil {
		return false
	}
	payment, ok := results[0].Tr.GetPaymentResult()
	return ok && payment.Code == xdr.PaymentResultCodePaymentSrcNotAuthorized
}

// View is how things stand, as read from the chain.
type View struct {
	Contract string `json:"contract"`
	Balance  int64  `json:"balance"`
	Frozen   bool   `json:"frozen"`
	// Next is what the story asks for now. It is empty at the end, and Accept stands for the reviewer's
	// choice between Accept and Keep.
	Next Action `json:"next"`
}

// View reads where the story is. It comes from the chain, so that a step which went through, although
// the answer to it was lost, is not asked for again.
func (s *Story) View(ctx context.Context) (View, error) {
	view := View{Contract: s.address}
	holder := s.cast.Holder.Address()
	balance, err := s.rules.Balance(ctx, holder)
	if err != nil {
		return View{}, err
	}
	view.Balance = balance / unit
	state, err := s.rules.Trustline(ctx, holder)
	if err != nil {
		return View{}, err
	}
	view.Frozen = state != trustline.Authorized

	count, err := s.rules.CaseCount(ctx)
	if err != nil {
		return View{}, err
	}
	if count == 0 {
		view.Next = Freeze
		return view, nil
	}
	opened, err := s.rules.Case(ctx, 1)
	if err != nil {
		return View{}, err
	}
	view.Next = next(opened)
	return view, nil
}

func next(c contract.Case) Action {
	switch {
	case c.Ending != contract.Open || c.Decision != nil:
		return ""
	case c.Order == nil:
		return Confirm
	case c.Appeal == nil:
		return Appeal
	default:
		return Accept
	}
}

// fingerprint stands for a document. A real one never goes on the chain, only its fingerprint.
func fingerprint(what string) contract.Fingerprint {
	return sha256.Sum256([]byte("made-up " + what + " for a try-it-yourself case"))
}
