# CaseFreeze record

A public page showing every freeze case for a token: what happened, when, and who decided.

## The problem

A holder, a wallet or an investor cannot see how often an issuer freezes, why cases are still open, or how each one
ended.

## Who it is for

- **A holder whose account was frozen**, to see where their case stands.
- **Anyone deciding whether to hold the token**, to see how the issuer uses freezes.
- **Issuers**, to show that they follow their own rules.

## See it

**[casefreeze.github.io/record](https://casefreeze.github.io/record/)** shows made-up example cases on Stellar testnet:
one lifted by two officers, one appeal won, one refused, one not answered yet and one taken back early. It also shows one account the issuer froze with no case. It is read
again once a day.

## Try it

You need [Go](https://go.dev/dl/) and the address of a [case rules contract](https://github.com/casefreeze/contracts)
on Stellar testnet. No key and no account.

```sh
go run . -contract C...
```

It reads every case and writes the pages to `public/`. Open `public/index.html`. `-note "..."` puts a sentence at the
top of every page.

It also writes `public/outside.json`, what it found around the rules. Give the address or file of the last one with
`-earlier`, so that nothing is forgotten when it leaves the network's log. Run it at least every few days:

```sh
go run . -contract C... -earlier https://example.org/record/outside.json
```

If the earlier report cannot be read, no pages are written. One that is not there yet is fine.

## What it shows

- Every case, newest first, and how many are open.
- One page for each case, with what happened in order.
- The rules the cases follow: how long a freeze lasts without a second officer, and the notice before tokens can be
  taken back.
- The officers, the reviewer and the issuer, with links to look them up.
- **What was done around the rules.** An account frozen with no case, one let go while its case said frozen, and tokens
  taken back outside a case, each with a link to the transaction. An open case whose account can send again says so.

## What it does not show

- **What the documents say.** Only their fingerprints are on the chain.
- **What was done around the rules long ago.** This comes from the network's event log, which keeps about a week. Each
  reading carries on what the last one found, and the page says from when it has looked and any days nobody looked.
- **Which way an answer went on a court order.** The contract does not keep it.
- **Anything after the moment it was read.** The pages are a copy, and each one says when it was made.

If any case cannot be read, no pages are written, so a case is never left out without a word.

Testnet only. Not audited.

## Licence

[MIT](LICENSE)
