//go:build js && wasm

// Command try runs the try-it-yourself story inside a web page. The page calls
// caseFreeze(action, example, say) and gets a promise of the outcome and how things stand, as JSON.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"syscall/js"
	"time"

	"github.com/casefreeze/kit/chain"

	"github.com/casefreeze/record/internal/tryit"
)

// timeToAct is long enough for the setup, which is several transactions.
const timeToAct = 5 * time.Minute

// page is the one story the page has open, and whether something is being done with it.
type page struct {
	story *tryit.Story
	busy  bool
}

func (p *page) do(ctx context.Context, action, example string, say js.Value) (tryit.Turn, error) {
	var none tryit.Turn
	switch {
	case action == "start":
		story, err := tryit.Start(ctx, tryit.NewTestnet(chain.TestnetRPC), example,
			func(said string) { say.Invoke(said) })
		if err != nil {
			return none, err
		}
		p.story = story
		view, err := story.View(ctx)
		text := "You have 100 " + tryit.Token + ". They are yours to send."
		return tryit.Turn{Outcome: tryit.Outcome{Text: text}, View: view}, err
	case p.story == nil:
		return none, errors.New("press Start first")
	}
	return p.story.Take(ctx, tryit.Action(action))
}

func main() {
	p := &page{}
	js.Global().Set("caseFreeze", js.FuncOf(func(_ js.Value, args []js.Value) any {
		action, example, say := args[0].String(), args[1].String(), args[2]
		return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, promise []js.Value) any {
			resolve, reject := promise[0], promise[1]
			if p.busy {
				reject.Invoke("something is still being done")
				return nil
			}
			p.busy = true
			// The network is slow, so this must not hold up the page.
			go func() {
				defer func() { p.busy = false }()
				ctx, cancel := context.WithTimeout(context.Background(), timeToAct)
				defer cancel()
				result, err := p.do(ctx, action, example, say)
				if err != nil {
					reject.Invoke(err.Error())
					return
				}
				raw, err := json.Marshal(result)
				if err != nil {
					reject.Invoke(err.Error())
					return
				}
				resolve.Invoke(string(raw))
			}()
			return nil
		}))
	}))
	js.Global().Call("caseFreezeReady")
	select {}
}
