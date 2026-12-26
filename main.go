// Command record writes a public page of every freeze case for one token.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/casefreeze/kit/chain"

	"github.com/casefreeze/record/internal/page"
	"github.com/casefreeze/record/internal/read"
)

// timeToRead is long enough for a few hundred cases, which are read one by one.
const timeToRead = 10 * time.Minute

func main() {
	contract := flag.String("contract", "", "address of the case rules contract (C...)")
	rpc := flag.String("rpc", chain.TestnetRPC, "Stellar testnet RPC server to read from")
	out := flag.String("out", "public", "folder to write the pages to")
	note := flag.String("note", "", "a sentence to put at the top of every page")
	flag.Parse()
	if err := run(*rpc, *contract, *out, *note); err != nil {
		fmt.Fprintln(os.Stderr, "record:", err)
		os.Exit(1)
	}
}

// run reads everything before it writes anything, so a failed read leaves the old pages as they were.
func run(rpc, contract, out, note string) error {
	client, err := chain.New(rpc, contract)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeToRead)
	defer cancel()
	record, err := read.All(ctx, contract, client)
	if err != nil {
		return fmt.Errorf("could not read %w", err)
	}
	return page.Write(out, record, note)
}
