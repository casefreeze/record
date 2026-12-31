package tryit

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/casefreeze/kit/chain"
	"github.com/casefreeze/kit/setup"
	"github.com/stellar/go-stellar-sdk/clients/rpcclient"
	"github.com/stellar/go-stellar-sdk/keypair"
	protocol "github.com/stellar/go-stellar-sdk/protocols/rpc"
	"github.com/stellar/go-stellar-sdk/txnbuild"
	"github.com/stellar/go-stellar-sdk/xdr"
)

const faucet = "https://friendbot.stellar.org/?addr="

// Testnet is Stellar's test network.
type Testnet struct{ rpc string }

// NewTestnet works through the given RPC server.
func NewTestnet(rpcURL string) *Testnet { return &Testnet{rpc: rpcURL} }

// Fund asks the faucet for a new account, a few times, since it now and then drops a request.
func (t *Testnet) Fund(ctx context.Context, address string) error {
	var err error
	for attempt := range 3 {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(3 * time.Second):
			}
		}
		if err = askFaucet(ctx, address); err == nil {
			return nil
		}
	}
	return err
}

func askFaucet(ctx context.Context, address string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, faucet+address, nil)
	if err != nil {
		return err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, response.Body)
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("it answered %s", response.Status)
	}
	return nil
}

// Exists says whether there is an account at the address.
func (t *Testnet) Exists(ctx context.Context, address string) (bool, error) {
	id, err := xdr.AddressToAccountId(address)
	if err != nil {
		return false, fmt.Errorf("%q is not an account: %w", address, err)
	}
	key, err := xdr.MarshalBase64(xdr.LedgerKey{Type: xdr.LedgerEntryTypeAccount, Account: &xdr.LedgerKeyAccount{AccountId: id}})
	if err != nil {
		return false, err
	}
	found, err := rpcclient.NewClient(t.rpc, nil).GetLedgerEntries(ctx, protocol.GetLedgerEntriesRequest{Keys: []string{key}})
	if err != nil {
		return false, err
	}
	return len(found.Entries) > 0, nil
}

// Send puts ordinary operations on the chain.
func (t *Testnet) Send(ctx context.Context, payer *keypair.Full, ops []txnbuild.Operation,
	cosigners ...*keypair.Full) (string, error) {
	return chain.NewSender(t.rpc).Send(ctx, payer, ops, cosigners...)
}

// Deploy sets up a rules contract running the same code as example.
func (t *Testnet) Deploy(ctx context.Context, issuer *keypair.Full, request setup.Request, example string,
	done func(setup.Step)) (string, error) {
	source, err := chain.New(t.rpc, example)
	if err != nil {
		return "", err
	}
	if request.Wasm, err = source.Code(ctx); err != nil {
		return "", fmt.Errorf("reading the rules' code: %w", err)
	}
	deployer := chain.NewDeployer(t.rpc, issuer)
	plan, err := setup.Look(ctx, deployer, request)
	if err != nil {
		return "", err
	}
	if err := setup.Apply(ctx, deployer, plan, done); err != nil {
		return "", err
	}
	return plan.Rules, nil
}

// Rules opens a rules contract.
func (t *Testnet) Rules(address string) (Rules, error) {
	client, err := chain.New(t.rpc, address)
	if err != nil {
		return nil, err
	}
	return testnetRules{client}, nil
}

type testnetRules struct{ *chain.Client }

func (r testnetRules) Writer(keys ...*keypair.Full) Writer { return r.Client.Writer(keys...) }
