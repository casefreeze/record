<p align="center"><img src="https://raw.githubusercontent.com/casefreeze/.github/main/profile/logo.svg" alt="CaseFreeze logo" width="128"></p>

# CaseFreeze record: public freeze records for Stellar tokens

[![Built for Stellar](https://img.shields.io/badge/built%20for-Stellar-000000?logo=stellar&logoColor=white)](https://stellar.org)
[![Soroban](https://img.shields.io/badge/smart%20contract-Soroban-7B61FF)](https://developers.stellar.org/docs/build/smart-contracts/overview)
![Go](https://img.shields.io/badge/written%20in-Go-00ADD8)
[![CI](https://github.com/casefreeze/record/actions/workflows/ci.yml/badge.svg)](https://github.com/casefreeze/record/actions/workflows/ci.yml)
[![Documentation](https://img.shields.io/badge/read-documentation-blue)](https://github.com/casefreeze/contracts/blob/main/docs/README.md)
[![Try it](https://img.shields.io/badge/try%20it-in%20your%20browser-brightgreen)](https://casefreeze.github.io/record/try/)

**Documentation:** [All documents](https://github.com/casefreeze/contracts/blob/main/docs/README.md) · [What a freeze does](https://github.com/casefreeze/contracts/blob/main/docs/FREEZES.md) · [Architecture](https://github.com/casefreeze/contracts/blob/main/docs/ARCHITECTURE.md) ·
[Limitations](https://github.com/casefreeze/contracts/blob/main/docs/LIMITATIONS.md) · [Roadmap](ROADMAP.md) · [Contributing](CONTRIBUTING.md)

**Built for Stellar.** A public page showing the freeze cases of a Stellar token that were opened through one
[CaseFreeze](https://github.com/casefreeze/contracts) Soroban contract: what happened, when, and who decided. Written
in Go, it reads them from that contract on Stellar testnet, with no key.

## The problem

A holder, a wallet or an investor cannot see how often an issuer freezes, why cases are still open, or how each one
ended.

## Who it is for

- **A holder whose account was frozen**, to see where their case stands.
- **Anyone deciding whether to hold the token**, to see how the issuer uses freezes.
- **Issuers**, to show that they follow their own rules.

## See it

**[casefreeze.github.io/record](https://casefreeze.github.io/record/)** shows made-up example cases on Stellar testnet:
one lifted by two officers, one appeal won, one refused, one not answered yet, one taken back early, and one the issuer
had also stopped for its own reason, which stayed stopped after its release. It also shows one account the issuer froze
with no case. A new reading is scheduled daily, which is not a promise that one happens every day: each page says when
it was read.

## Try it yourself

**[casefreeze.github.io/record/try](https://casefreeze.github.io/record/try/)**: you get made-up tokens, an officer
freezes them, you try to send and are refused, you appeal, and you answer as the reviewer. Nothing to install.

Every step is a real call on Stellar testnet. The page makes new accounts for each visit and sets up a rules contract
of its own, running the same code as the example cases. The keys stay in the tab and are gone when it closes, so the
visitor plays every part and nobody else holds a key to it. It downloads about 4 MB the first time, and starting
takes about a minute.

The page is the Go program in `cmd/try`, built for the browser:

```sh
go run . -contract C... -new-history -try
bash scripts/build-try.sh
cd public && python3 -m http.server
```

To run the same story without a browser: `CASEFREEZE_EXAMPLE=C... go test -run Testnet -v ./internal/tryit`

## Appeal from your wallet

**[Open the holder's page](https://casefreeze.github.io/record/appeal/)**, on the Stellar test network.

The page where a real holder acts. Connect the [Varial wallet](https://varialwallet.com) (once called Freighter), give
the token as `CODE:ISSUER`, and the page finds the rules contract from the token itself. It shows why you are frozen,
what happens next and by when, and lets you appeal: it works out the fingerprint of your document in the browser, and
your wallet signs. No secret key is typed anywhere.

It asks the wallet to sign the appeal call and nothing under it, and sends only that same transaction. Anyone without a
case can get a **practice freeze**: a made-up token on testnet, which your wallet accepts, and two officers made for
the visit who freeze you.

On 31 December 2026 it was run on testnet twice over: a practice freeze and an appeal signed
in the Varial wallet, and the same with a throwaway key standing in for the wallet, which also checked that a second
appeal and another account's are refused. To run it on your own computer, with
[Node](https://nodejs.org) 24:

```sh
go run . -contract C... -new-history -appeal
bash scripts/build-appeal.sh
cd public && python3 -m http.server --bind 127.0.0.1
```

Then open http://127.0.0.1:8000/appeal/. When a case's time has run out, because no order came or the appeal got no answer, the page has a button that releases
it, sent by your wallet. Each open case in the record links here.

It covers accounts, not holders that are contracts.

## Make the record

You need [Go](https://go.dev/dl/) and the address of a [case rules contract](https://github.com/casefreeze/contracts)
on Stellar testnet. No key and no account.

```sh
go run . -contract C... -new-history
```

It reads every case and writes the pages to `public/`. Open `public/index.html`. `-note "..."` puts a sentence at the
top of every page.

It also writes `public/outside.json`, what it found around the rules. `-new-history` is for the first run only. From
then on, give the address or file of the last one with `-earlier`, so that nothing is forgotten when it leaves the
network's log. Run it at least every few days:

```sh
go run . -contract C... -earlier https://example.org/record/outside.json
```

One of the two has to be given. If the earlier report is missing, empty, broken or for another contract, the run
stops and no pages are written. `-new-history` also refuses to write over an `outside.json` in the folder it writes to.

The RPC server has to publish the events of ordinary transactions, not only of contracts. Without them a freeze made
with the issuer's key leaves no trace, so the run stops when it finds no fee event near the start or the end of what
the server keeps. Finding them there does not show that every ledger in between is complete.

## What it shows

- Every case of that contract, newest first, and how many are open.
- One page for each case, with what happened in order.
- The rules the cases follow: how long a freeze lasts without a second officer, how long before the same officer can
  freeze again, and how long the reviewer has to answer.
- The officers, the reviewer and the issuer, with links to look them up.
- **What needs attention.** An appeal whose time for an answer has passed, so anyone can release the holder, a freeze
  that is not complete, so offers made before it can still be taken and tokens in a liquidity pool can still be bought, and an open case whose account has removed its
  trustline.
- **A stop the issuer kept.** When the issuer has also stopped an account for a reason of its own and recorded a
  [hold](https://github.com/casefreeze/contracts/blob/main/docs/LIMITATIONS.md), closing the case does not let it send
  again, and the page says until when.
- **What was done around the rules.** An account frozen with no case, one let go while its case said frozen, and tokens
  taken back outside a case, each with a link to the transaction. An open case whose account can send again says so.

## What it does not show

- **Cases of any other contract.** It reads one. An issuer that sets up a new contract starts a new list, and a freeze
  made without the contract is not a case.
- **What the documents say.** Only their fingerprints are on the chain.
- **What was done around the rules long ago.** This comes from the network's event log, which keeps about a week. Each
  reading carries on what the last one found, and the page says from when it has looked and any days nobody looked.
- **Where the tokens went.** Tokens that leave an account while its case is open are not looked for, and neither is an
  account that removed the token and added it again. A frozen holder
  [can move tokens placed elsewhere beforehand](https://github.com/casefreeze/contracts/blob/main/docs/LIMITATIONS.md).
- **Everything that happened.** It shows what one server's log held.
- **Which way an answer went on a court order.** The contract does not keep it.
- **Anything after the moment it was read.** The pages are a copy. Each one says when it was read, and to treat it as
  old after two days.

If any case cannot be read, no pages are written, so a case is never left out without a word.

Testnet only. Not audited.

## Licence

[MIT](LICENSE)
