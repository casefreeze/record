//go:build js && wasm

// Command appeal runs the holder's page. The page calls casefreeze.look, casefreeze.appeal, casefreeze.release
// and casefreeze.practice, each of which returns a promise. Keys stay in the holder's wallet: what has to be signed
// is handed to a function the page gives.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"syscall/js"
	"time"

	"github.com/casefreeze/kit/chain"
	"github.com/stellar/go-stellar-sdk/network"
	"github.com/stellar/go-stellar-sdk/txnbuild"

	"github.com/casefreeze/record/internal/holder"
	"github.com/casefreeze/record/internal/tryit"
)

// timeToAct is long enough for a practice freeze, with the holder's approval in the middle of it.
const timeToAct = 10 * time.Minute

func main() {
	js.Global().Set("casefreeze", js.ValueOf(map[string]any{
		"look": promised(look), "appeal": promised(appeal), "release": promised(release),
		"practice": promised(practice),
	}))
	js.Global().Call("casefreezeReady")
	select {}
}

// promised makes a function of the page's that returns a promise of the result as JSON.
func promised(do func(context.Context, []js.Value) (any, error)) js.Func {
	return js.FuncOf(func(_ js.Value, args []js.Value) any {
		var start js.Func
		start = js.FuncOf(func(_ js.Value, promise []js.Value) any {
			defer start.Release()
			resolve, reject := promise[0], promise[1]
			// The network is slow, so this must not hold up the page.
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), timeToAct)
				defer cancel()
				result, err := do(ctx, args)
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
		})
		return js.Global().Get("Promise").New(start)
	})
}

// look(token, address) says how the holder at address stands.
func look(ctx context.Context, args []js.Value) (any, error) {
	rules, err := chain.FindRules(ctx, chain.TestnetRPC, args[0].String())
	if err != nil {
		return nil, err
	}
	client, err := chain.New(chain.TestnetRPC, rules)
	if err != nil {
		return nil, err
	}
	view, err := holder.Look(ctx, client, args[1].String())
	if err != nil {
		return nil, err
	}
	return struct {
		Rules string `json:"rules"`
		holder.View
	}{rules, view}, nil
}

// appeal(rules, address, case, fingerprint, sign) appeals one case.
func appeal(ctx context.Context, args []js.Value) (any, error) {
	client, err := chain.New(chain.TestnetRPC, args[0].String())
	if err != nil {
		return nil, err
	}
	address, sent := args[1].String(), ""
	wallet := client.Wallet(address, signWith(args[4], &sent))
	if err := holder.Appeal(ctx, client, wallet, address, uint64(args[2].Int()), args[3].String()); err != nil {
		return nil, err
	}
	return map[string]string{"tx": sent}, nil
}

// release(rules, address, case, sign) lifts a freeze whose time has run out.
func release(ctx context.Context, args []js.Value) (any, error) {
	client, err := chain.New(chain.TestnetRPC, args[0].String())
	if err != nil {
		return nil, err
	}
	address, sent := args[1].String(), ""
	wallet := client.Wallet(address, signWith(args[3], &sent))
	if err := holder.Release(ctx, client, wallet, address, uint64(args[2].Int())); err != nil {
		return nil, err
	}
	return map[string]string{"tx": sent}, nil
}

// practice(address, example, sign, say) freezes the visitor's own account on rules made for the visit.
func practice(ctx context.Context, args []js.Value) (any, error) {
	address, example, sign, say := args[0].String(), args[1].String(), args[2], args[3]
	accept := func(ctx context.Context, rules, code, issuer string) error {
		client, err := chain.New(chain.TestnetRPC, rules)
		if err != nil {
			return err
		}
		var sent string
		return client.Wallet(address, signWith(sign, &sent)).Accept(ctx, code, issuer)
	}
	token, err := tryit.Practice(ctx, tryit.NewTestnet(chain.TestnetRPC), example, address, accept,
		func(said string) { say.Invoke(said) })
	if err != nil {
		return nil, err
	}
	return map[string]string{"token": token}, nil
}

// signWith has the page's wallet sign, and notes the hash of what it was given.
func signWith(sign js.Value, sent *string) chain.SignElsewhere {
	return func(ctx context.Context, unsigned string) (string, error) {
		if parsed, err := txnbuild.TransactionFromXDR(unsigned); err == nil {
			if tx, ok := parsed.Transaction(); ok {
				*sent, _ = tx.HashHex(network.TestNetworkPassphrase)
			}
		}
		signed, err := await(ctx, sign.Invoke(unsigned))
		if err != nil {
			return "", err
		}
		return signed.String(), nil
	}
}

// await waits for one of the page's promises.
func await(ctx context.Context, promise js.Value) (js.Value, error) {
	kept, broken := make(chan js.Value, 1), make(chan js.Value, 1)
	then := js.FuncOf(func(_ js.Value, args []js.Value) any { kept <- args[0]; return nil })
	otherwise := js.FuncOf(func(_ js.Value, args []js.Value) any { broken <- args[0]; return nil })
	promise.Call("then", then, otherwise)
	// The functions are released only once one has run: the page may still call them after the time is up.
	release := func() { then.Release(); otherwise.Release() }
	select {
	case value := <-kept:
		release()
		return value, nil
	case reason := <-broken:
		release()
		if reason.Type() == js.TypeObject && reason.Get("message").Type() == js.TypeString {
			reason = reason.Get("message")
		}
		return js.Value{}, errors.New(js.Global().Get("String").Invoke(reason).String())
	case <-ctx.Done():
		return js.Value{}, ctx.Err()
	}
}
