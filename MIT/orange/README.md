# OrangeCoin and OrangeMiner

OrangeCoin issues the token ORA to those who pay high transaction fees. OrangeMiner is a pool of deposits for that. These are translations to TealGo, checked against the original programs.

| | |
|---|---|
| Original | [grzracz/Orange](https://github.com/grzracz/Orange), `src/OrangeCoin.algo.ts` at `bf90cae6` and `src/OrangeMiner.algo.ts` at `0470135b` |
| Authors | Copyright (c) 2023 Grzegorz Raczek |
| License | `MIT` |

The [license](LICENSE) is that of the original.

## Programs

The digests are the SHA-256 of the approval programs. Those of the ports are for AVM 14.

| Contract | Options of the build | Program of the port | Program of the original |
|---|---|---|---|
| [OrangeCoin](coin.go) | none | `f10a60ade1001ff0ca66f36508ad79019a31ff0ca2ddb85fe81dbde23f655db2` | `f1cb5293aab435a7b60d8108147cc6458bfabfea047332f70360136ff0c1ddc5` |
| [OrangeMiner](miner.go) | none | `f5c45df6d68743e5b6735eac1a29d61e5d332658ee46c25217ccfc6a4ba2840d` | `a87f6c68cf3ef91bc23803e80e9d8ef9180282f8fdb2989f2cbe8989d7c412a0` |

## What was compared

Each test group ran twice on the ledger of go-algorand, once with the original program and once with the port. Both must have the same outcome, state, boxes, logs, inner transactions and fees, and fail at the same check.

| Contract | Compared | Limits |
|---|---|---|
| OrangeCoin | 3,607 groups | Stored values of the wrong kind not tested |
| OrangeMiner | 6,724 groups | The pool is a test program; the port writes a box once and the original in parts; stored values of the wrong kind not tested |

Low scratch slots can hold other values at the end of a call. Only another application call of the same group could read them. 53 broken copies of the ports in the scripts beside this file must fail the comparison. The tables of failures ([coin.csv](coin.csv), [miner.csv](miner.csv)) name each operation of the original that can fail, with the test that reaches it or the reason why none can.

```sh
tests/run.sh <go-algorand> <originals> <new directory> MIT/orange
```

[README.md](../../README.md#run-the-tests) says what this needs.

## Our part

The translations are under the terms above, as is every file here that names the original. The TealGo contributors wrote the tests, scripts and tables. Those without the notice of an original are under the MIT License.
