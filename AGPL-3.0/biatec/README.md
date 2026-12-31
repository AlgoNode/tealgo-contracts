# Biatec CLAMM

Two versions of the concentrated liquidity pool of Biatec and the provider that creates pools. These are translations to TealGo, checked against the original programs.

| | |
|---|---|
| Original | [scholtz/BiatecCLAMM](https://github.com/scholtz/BiatecCLAMM), `contracts/BiatecClammPool.algo.ts` at `76d847ea` and at `4e2fd246`, and `contracts/BiatecPoolProvider.algo.ts` at `595a7bdd` |
| Authors | Biatec. The files have no copyright line |
| License | `AGPL-3.0-only` |

The `package.json` of the original says `AGPL-3.0-only` in its list of licenses at all three revisions. [Additional terms](LICENSE-ADDITIONAL-TERMS.md) after section 7e apply. They give no right to the trademarks of Biatec. The pool at `76d847ea` comes with the [license](LICENSE) and these terms in two files, the other two revisions have [both in one](LICENSE-2025). Who lets others use a changed version over a network has to offer them its source.

## Programs

The digests are the SHA-256 of the approval programs. Those of the ports are for AVM 14.

| Contract | Options of the build | Program of the port | Program of the original |
|---|---|---|---|
| [Pool](biatec.go) | none | `70ecf0123ad59591c6a9590ea1473c0da778943d55dea6ea3108baed7d37a296` | `89a555f1d2d16122f71752e19a3e6d1d011d6ef8a508c7e9aea6259f732bb07b` |
| [Pool, version 01-06-04](biatec0604.go) | none | `028e690f5570ae922185824b2b38c3c3065df93b1832d4a74897a64e88a6bee3` | `d5af0104faa636835883acc9096d9908b4a1e2caa6fe8d662e62b141ec8b41b1` |
| [Pool provider](biatecprovider.go) | none | `2180aa11a9a929c418435b5d58c3b45db5d90917348d0f6fe1967f98a5c8f313` | `09abfe8cd68d1c1079c29d24479136253e35d8677e749c9afb060d2cff34cef5` |

## What was compared

Each test group ran twice on the ledger of go-algorand, once with the original program and once with the port. Both must have the same outcome, state, boxes, logs, inner transactions and fees, and fail at the same check.

| Contract | Compared | Limits |
|---|---|---|
| Pool | 6,124 groups | Companion applications are test programs |
| Pool, version 01-06-04 | 6,812 groups | Companion applications are test programs; some state is synthetic |
| Pool provider | 4,851 groups | Most pools and the configuration are test programs; some state is synthetic |

Low scratch slots can hold other values at the end of a call. Only another application call of the same group could read them. 39 broken copies of the ports in the scripts beside this file must fail the comparison. The table of failures ([pilots.csv](pilots.csv)) names each operation of the original that can fail, with the test that reaches it or the reason why none can.

```sh
tests/run.sh <go-algorand> <originals> <new directory> AGPL-3.0/biatec
```

[README.md](../../README.md#run-the-tests) says what this needs.

## Our part

The translations are under the terms above, as is every file here that names the original. The TealGo contributors wrote the tests, scripts and tables. Those without the notice of an original are under the MIT License.
