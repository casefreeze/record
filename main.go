// Command record writes a public page of the freeze cases opened through one CaseFreeze contract.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/casefreeze/kit/chain"

	"github.com/casefreeze/record/internal/outside"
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
	earlier := flag.String("earlier", "", "address or file of the outside.json published last time, to carry it on")
	newHistory := flag.Bool("new-history", false, "start a new history of what was done around the rules, instead of -earlier")
	tryIt := flag.Bool("try", false, "also write the try-it-yourself page; build its program with scripts/build-try.sh")
	appeal := flag.Bool("appeal", false, "also write the page where a holder appeals; build it with scripts/build-appeal.sh")
	flag.Parse()
	if err := run(*rpc, *contract, *out, *note, *earlier, *newHistory, page.Pages{Try: *tryIt, Appeal: *appeal}); err != nil {
		fmt.Fprintln(os.Stderr, "record:", err)
		os.Exit(1)
	}
}

// run reads everything before it writes anything, so a failed read leaves the old pages as they were.
// What was found around the rules leaves the network's log after a week, so a run either carries on an
// earlier report or is told to start a history: it never starts one because a report was not there.
func run(rpc, contract, out, note, earlier string, newHistory bool, pages page.Pages) error {
	if (earlier != "") == newHistory {
		return errors.New("give either -earlier, with the outside.json published last time, or -new-history to start one")
	}
	if newHistory {
		last := filepath.Join(out, "outside.json")
		if _, err := os.Stat(last); err == nil {
			return fmt.Errorf("%s is already there: carry it on with -earlier %s, or choose another -out", last, last)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	client, err := chain.New(rpc, contract)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeToRead)
	defer cancel()
	var before *outside.Report
	if !newHistory {
		if before, err = outside.Load(ctx, earlier, contract); err != nil {
			return err
		}
	}
	// The token's log is read before the cases, so that a freeze made while this runs has its case.
	log, err := client.Changes(ctx)
	if err != nil {
		return fmt.Errorf("could not read what was done to the token: %w", err)
	}
	record, err := read.All(ctx, contract, client)
	if err != nil {
		return fmt.Errorf("could not read %w", err)
	}
	report := outside.Merge(before, contract, log, outside.Find(log.Changes, record.Cases))
	return page.Write(out, record, report, note, pages)
}
