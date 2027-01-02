// Package holder is what the page for a holder says and does: how they stand, their appeal, and their release. It decides nothing
// itself. The kit says what happens next to a case, and the contract says what is allowed.
package holder

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/casefreeze/kit/casework"
	"github.com/casefreeze/kit/contract"
	"github.com/casefreeze/kit/trustline"
)

// Chain is what has to be read about one token's rules.
type Chain interface {
	casework.HolderChain
	TokenCode(ctx context.Context) (string, error)
}

// View is how a holder stands, in words.
type View struct {
	Token  string `json:"token"`
	Says   string `json:"says"`
	Frozen bool   `json:"frozen"`
	// Cases are the holder's open cases, the newest first.
	Cases []Case `json:"cases"`
}

// Case is one open case, in words.
type Case struct {
	ID     uint64 `json:"id"`
	Opened string `json:"opened"`
	// Reason is the fingerprint of the officers' reason.
	Reason    string `json:"reason"`
	Order     string `json:"order"`
	Appeal    string `json:"appeal"`
	Next      string `json:"next"`
	CanAppeal bool   `json:"canAppeal"`
	// CanRelease says the time has run out, so the case can be released now.
	CanRelease bool `json:"canRelease"`
	// Warning is what the holder should know before appealing.
	Warning string `json:"warning,omitempty"`
}

// Look reads how the holder stands. A read that fails is an error, and never reads as "not frozen".
func Look(ctx context.Context, chain Chain, address string) (View, error) {
	code, err := chain.TokenCode(ctx)
	if err != nil {
		return View{}, err
	}
	stand, err := casework.Stand(ctx, chain, address)
	if err != nil {
		return View{}, err
	}
	view := View{Token: code, Says: says(stand), Frozen: stand.State != trustline.Authorized && stand.State != trustline.Missing,
		Cases: []Case{}}
	for _, open := range stand.Open {
		view.Cases = append(view.Cases, inWords(open, stand))
	}
	return view, nil
}

// says is what the holder can do with the token right now.
func says(s casework.Standing) string {
	open := len(s.Open) > 0
	switch {
	case s.State == trustline.Authorized && !open:
		return "You are not frozen. No case is open and you can send."
	case s.State == trustline.Authorized:
		return "You are not frozen, although a case is open: you can send."
	case s.State == trustline.Missing && !open:
		return "Your account has not accepted this token, and no case is open."
	case s.State == trustline.Missing:
		return "A case is open, and your account no longer has a trustline for this token."
	case !open && s.Held != nil && s.Held.Over(s.Now):
		return "You cannot use this token yet. The issuer's hold on your account has ended, and anyone can lift it " +
			"with the kit's release-held command."
	case !open && s.Held != nil:
		return "You cannot use this token: the issuer has a hold on your account until " + casework.Date(s.Held.Until) +
			". After that anyone can lift it. There is no case to appeal."
	case !open:
		return "You cannot use this token, and no case says why. The issuer did this itself, or has not approved you yet. " +
			"Ask the issuer: there is no case to appeal."
	case s.State == trustline.Limited:
		return "You are frozen: you cannot send or receive this token. Offers you made earlier can still be taken, and tokens you put in a liquidity pool can still be bought."
	}
	return "You are frozen: you cannot send or receive this token."
}

func inWords(open casework.Numbered, s casework.Standing) Case {
	c := open.Case
	out := Case{
		ID: open.ID, Opened: casework.Date(c.OpenedAt), Reason: hex.EncodeToString(c.Reason[:]),
		Order: "None yet", Appeal: "None yet", CanAppeal: casework.CanAppeal(c, s.Now),
	}
	if out.CanAppeal && c.Order == nil {
		out.Warning = "There is no order yet. You have one appeal, and cannot add to it once an order comes."
	}
	if c.Order != nil {
		out.Order = "Attached by a second officer"
		if c.Court {
			out.Order += ", from a court or agency, the officers say"
		}
	}
	if c.Appeal != nil {
		out.Appeal = "Sent " + casework.Date(c.AppealedAt) + ", no answer yet"
		if c.Decision != nil {
			out.Appeal = "Answered, and the case stays open"
		}
	}
	step, by := casework.Next(c, s.Config.AnswerTime, s.Now)
	out.CanRelease = step == casework.TimeRanOut
	switch step {
	case casework.TimeRanOut:
		out.Next = "The time has run out, so anyone can release you now. Nothing happens by itself."
	case casework.AnswerPending:
		out.Next = "The reviewer has until " + casework.Date(by) + " to answer. After that anyone can release you."
	case casework.OrderPending:
		out.Next = "If no order comes by " + casework.Date(by) + ", anyone can release you."
	case casework.CourtOrder:
		out.Next = "The order is from a court, so only two officers can release you. An appeal goes on record."
	case casework.Answered:
		out.Next = "Only two officers can release you now."
	case casework.Ordered:
		out.Next = "The freeze no longer runs out by itself. An appeal starts the reviewer's time to answer."
	}
	return out
}

var (
	ErrNotAFingerprint = errors.New("that is not the fingerprint of a document")
	ErrEmptyDocument   = errors.New("the document is empty")
)

// Release lifts the freeze on a case of the holder's whose time has run out, sent by their wallet. A release that
// went through but could not be read back is not an error.
func Release(ctx context.Context, chain casework.HolderChain, wallet contract.LateReleaser, address string, id uint64) error {
	_, err := casework.ReleaseLate(ctx, chain, wallet, address, casework.Target{Case: id, Holder: address})
	if err != nil && !errors.Is(err, casework.ErrUnread) {
		return fmt.Errorf("case %d: %w", id, err)
	}
	return nil
}

// Appeal puts the fingerprint of the holder's document on their case, signed by their wallet.
func Appeal(ctx context.Context, chain casework.Chain, wallet contract.Appealer, address string, id uint64, fingerprint string) error {
	raw, err := hex.DecodeString(fingerprint)
	if err != nil || len(raw) != sha256.Size {
		return ErrNotAFingerprint
	}
	document := contract.Fingerprint(raw)
	if document == sha256.Sum256(nil) {
		return ErrEmptyDocument
	}
	if err := casework.Appeal(ctx, chain, wallet, casework.Target{Case: id, Holder: address}, document); err != nil {
		return fmt.Errorf("case %d: %w", id, err)
	}
	return nil
}
