package page

import (
	"fmt"
	"strings"
	"time"

	"github.com/casefreeze/kit/contract"
	"github.com/casefreeze/kit/watch"

	"github.com/casefreeze/record/internal/read"
)

// Step is one thing that happened in a case.
type Step struct {
	What string
	// When is zero if the contract does not keep the moment.
	When time.Time
	// Note explains the step in a sentence.
	Note string
	// Document is the fingerprint of the document behind the step, if there is one.
	Document *contract.Fingerprint
}

// story tells what happened in a case, in order. It uses only what the contract keeps.
func story(c read.Case, answerTime uint64) []Step {
	steps := []Step{{
		What: "The account was frozen", When: moment(c.OpenedAt), Document: &c.Reason,
		Note: "One of the issuer's officers opened the case and gave a reason.",
	}}
	if c.Order != nil {
		order := Step{What: "An order was attached", When: moment(c.OrderedAt), Document: c.Order,
			Note: "A second officer agreed, so the freeze no longer runs out."}
		if c.Court {
			order.Note += " The officers marked it as an order from a court or agency."
		}
		steps = append(steps, order)
	}
	if c.Appeal != nil {
		appeal := Step{What: "The holder appealed", When: moment(c.AppealedAt), Document: c.Appeal,
			Note: "The holder asked the reviewer to look at the case."}
		// The reviewer's time starts when there is both an appeal and an order.
		switch {
		case c.Court || c.Decision != nil || c.Ending != contract.Open:
		case c.Order == nil:
			appeal.Note += " The time limit for an answer starts once there is an order."
		default:
			due := max(c.AppealedAt, c.OrderedAt) + answerTime
			appeal.Note += " The time limit for an answer is " + date(moment(due)) + "."
		}
		steps = append(steps, appeal)
	}
	if c.Decision != nil {
		steps = append(steps, Step{What: "The reviewer answered", Document: c.Decision, Note: answer(c)})
	}
	if c.Ending != contract.Open {
		steps = append(steps, Step{What: "The case was closed", When: moment(c.ClosedAt), Note: endings[c.Ending]})
	}
	return steps
}

func answer(c read.Case) string {
	switch {
	case c.Ending == contract.AppealAccepted:
		return "The reviewer agreed with the holder."
	case c.Court:
		// The contract keeps the answer's fingerprint, and not which way it went.
		return "The answer did not end the freeze. The reviewer cannot lift a court order."
	}
	return "The answer did not end the freeze."
}

var endings = map[contract.Ending]string{
	contract.Expired:        "No second officer attached an order in time, so the freeze ran out.",
	contract.Withdrawn:      "An officer took the freeze back before there was an order.",
	contract.Released:       "Two officers agreed to lift the freeze.",
	contract.AppealAccepted: "The holder won the appeal.",
	contract.Unanswered:     "The reviewer did not answer the appeal in time, so the holder was released.",
}

// now says in one sentence where a case stood when it was read.
func now(c read.Case, at time.Time) string {
	switch {
	case c.Ending != contract.Open:
		if says, ok := endings[c.Ending]; ok {
			return "Closed. " + says
		}
		return "Closed."
	case c.Warned(watch.Bypassed):
		return "Open, but the account's trustline is authorized, so it can send again."
	case c.Warned(watch.AnswerOverdue):
		return "Open, but the reviewer did not answer the appeal in time, so anyone can now release the account " +
			"with the kit's release-late command."
	case c.Order != nil:
		return "Open, with an order. It stays open until two officers or an accepted appeal end it."
	}
	limit := moment(c.ExpiresAt)
	if !at.Before(limit) {
		// The contract keeps the case open until somebody ends it.
		return "Open, with no order. The time limit for one passed on " + date(limit) + ", so anyone can end the case."
	}
	return "Open, with no order yet. The time limit for one is " + date(limit) + "."
}

// alert is what else is wrong with a case, beyond where it stands. It is empty if nothing is.
func alert(c read.Case) string {
	if c.Warned(watch.Incomplete) {
		return "This freeze is not complete: the account cannot send, but offers it made before can still be taken, " +
			"and tokens it put in a liquidity pool can still be bought. " +
			"The issuer's own key has to finish it with a full revoke."
	}
	if c.Warned(watch.NoTrustline) {
		return "The account has removed its trustline while this case is open. If it adds it again, the new one may " +
			"not be frozen."
	}
	return ""
}

// held says what the issuer's hold on the account of a case means. It is empty if there is none.
func held(c read.Case, window uint64, at time.Time) string {
	switch {
	case c.Hold == nil:
		return ""
	case c.Hold.Until == 0:
		return "The issuer has also stopped this account for a reason of its own. After its last case closes, the " +
			"account stays stopped for " + span(window) + "."
	case c.Ending == contract.Open:
		return "The issuer also has a hold on this account until " + date(moment(c.Hold.Until)) + "."
	case at.Before(moment(c.Hold.Until)):
		return "The issuer has a hold on this account, so closing its last case left it stopped, until " +
			date(moment(c.Hold.Until)) + ". After that anyone can lift the hold."
	}
	return "The issuer's hold on this account ended on " + date(moment(c.Hold.Until)) + ". The account stays " +
		"stopped until somebody lifts the hold, which anyone can do with the kit's release-held command."
}

func moment(seconds uint64) time.Time {
	if seconds == 0 {
		return time.Time{}
	}
	return time.Unix(int64(seconds), 0).UTC()
}

func date(t time.Time) string { return t.Format("2 January 2006, 15:04 UTC") }

// units writes an amount given in the token's smallest unit. Every classic Stellar token has seven decimals.
func units(n int64) string {
	whole := fmt.Sprint(n / 10_000_000)
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	rest := strings.TrimRight(fmt.Sprintf("%07d", n%10_000_000), "0")
	if rest == "" {
		return whole
	}
	return whole + "." + rest
}

// span writes a number of seconds in the largest unit that fits it exactly, such as "3 days".
func span(seconds uint64) string {
	for _, unit := range []struct {
		size uint64
		name string
	}{{86400, "day"}, {3600, "hour"}, {60, "minute"}, {1, "second"}} {
		if seconds >= unit.size && seconds%unit.size == 0 {
			n := seconds / unit.size
			if n == 1 {
				return "1 " + unit.name
			}
			return fmt.Sprint(n) + " " + unit.name + "s"
		}
	}
	return "no time"
}
