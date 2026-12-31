# xGov delegation Voter

The Voter votes in the xGov program for one xGov. This is a translation to TealGo, checked against the original program.

| | |
|---|---|
| Original | [ValarStaking/xgov-delegation](https://github.com/ValarStaking/xgov-delegation) at `3344fe50eba40b0c63a684c84582706e743e3141`, `projects/xgov-delegation/smart_contracts/voter/contract.py` and helpers |
| Authors | Copyright (c) 2026 Valar Solutions GmbH |
| License | `MIT` |

The [license](LICENSE) is that of the original. [SOURCES.md](SOURCES.md) lists two programs of the authors that the tests use.

## Programs

The digests are the SHA-256 of the approval programs. Those of the port are for AVM 14.

| Contract | Options of the build | Program of the port | Program of the original |
|---|---|---|---|
| [Voter](voter.go) | none | `9ea1cb8b3d2ae1816923a42fc0d8c0cbc0999329f600d70d3d950e5c0c139b9a` | `e733d198be59d07ecde82e06348b87eb09e4b2e2ef3f1db7c34b48c62a301dbe` |

## What was compared

Each test group ran twice on the ledger of go-algorand, once with the original program and once with the port. Both must have the same outcome, state, boxes, logs, inner transactions and fees, and fail at the same check.

| Contract | Compared | Limits |
|---|---|---|
| Voter | 2,057 groups | The xGov Registry and the Proposal are test programs; stored values of the wrong kind not tested |

Low scratch slots can hold other values at the end of a call. Only another application call of the same group could read them. 14 broken copies of the port in the scripts beside this file must fail the comparison. The table of failures ([pilots.csv](pilots.csv)) names each operation of the original that can fail, with the test that reaches it or the reason why none can.

```sh
tests/run.sh <go-algorand> <originals> <new directory> MIT/xgov-delegation
```

[README.md](../../README.md#run-the-tests) says what this needs.

## Our part

The translation is under the terms above, as is every file here that names the original. The TealGo contributors wrote the tests, scripts and tables. Those without the notice of an original are under the MIT License.
