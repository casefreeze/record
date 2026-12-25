# CaseFreeze record

A public page showing every freeze case for a token. **Only the shapes exist so far.**

## The problem

A holder, a wallet or an investor cannot see how often an issuer freezes, why cases are still open, or whether the
issuer goes around its own rules.

## What it will do

- List the cases for an asset and show one case.
- Warn when the issuer went around the contract, a freeze is incomplete or an appeal is overdue.
- Read everything from the chain. No server and no database.

The case rules are in [contracts](https://github.com/casefreeze/contracts) and the calls in [kit](https://github.com/casefreeze/kit).

Plan: [ROADMAP.md](ROADMAP.md).
