# OrangePlace

A picture of nine quadrants with 90 by 90 pixels. Who colors a pixel pays in ORA. This is a translation to TealGo, checked against the original program.

| | |
|---|---|
| Original | [grzracz/OrangePlace](https://github.com/grzracz/OrangePlace) at `c49e4b79`, `src/OrangePlace.algo.ts` |
| Authors | Copyright (c) 2023 Grzegorz Raczek |
| License | `MIT` |

The [license](LICENSE) is that of the original.

## Programs

The digests are the SHA-256 of the approval programs. Those of the port are for AVM 14.

| Contract | Options of the build | Program of the port | Program of the original |
|---|---|---|---|
| [OrangePlace](orangeplace.go) | none | `e540dbc283ce0e08b842834a69164fbe1a4ce7f5ee9cdc6019a6b629918afe3d` | `282119807d3f01d54db26a2bd562eeef1d18e6665f30f77b2fc8190135caed8f` |

## What was compared

Each test group ran twice on the ledger of go-algorand, once with the original program and once with the port. Both must have the same outcome, state, boxes, logs, inner transactions and fees, and fail at the same check.

| Contract | Compared | Limits |
|---|---|---|
| OrangePlace | 1,020 groups | None noted |

Low scratch slots can hold other values at the end of a call. Only another application call of the same group could read them. 13 broken copies of the port in the scripts beside this file must fail the comparison. The table of failures ([pilots.csv](pilots.csv)) names each operation of the original that can fail, with the test that reaches it or the reason why none can.

```sh
tests/run.sh <go-algorand> <originals> <new directory> MIT/orangeplace
```

[README.md](../../README.md#run-the-tests) says what this needs.

## Our part

The translation is under the terms above, as is every file here that names the original. The TealGo contributors wrote the tests, scripts and tables. Those without the notice of an original are under the MIT License.
