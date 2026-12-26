# CaseFreeze record

A public page showing every freeze case for a token: what happened, when, and who decided.

## The problem

A holder, a wallet or an investor cannot see how often an issuer freezes, why cases are still open, or how each one
ended.

## Who it is for

- **A holder whose account was frozen**, to see where their case stands.
- **Anyone deciding whether to hold the token**, to see how the issuer uses freezes.
- **Issuers**, to show that they follow their own rules.

## Try it

You need [Go](https://go.dev/dl/) and the address of a [case rules contract](https://github.com/casefreeze/contracts)
on Stellar testnet. No key and no account.

```sh
go run . -contract C...
```

It reads every case and writes the pages to `public/`. Open `public/index.html`.

## What it shows

- Every case, newest first, and how many are open.
- One page for each case, with what happened in order.
- The rules the cases follow: how long a freeze lasts without a second officer, and the notice before tokens can be
  taken back.
- The officers, the reviewer and the issuer, with links to look them up.

## What it does not show

- **What the documents say.** Only their fingerprints are on the chain.
- **Whether the issuer went around the contract.** That comes next, see [ROADMAP.md](ROADMAP.md).
- **Which way an answer went on a court order.** The contract does not keep it.
- **Anything after the moment it was read.** The pages are a copy, and each one says when it was made.

If any case cannot be read, no pages are written, so a case is never left out without a word.

Testnet only. Not audited.

## Licence

[MIT](LICENSE)
