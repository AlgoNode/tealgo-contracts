# DonorIssuer

DonorIssuer calls another application as often as the caller asks for. Each of these inner calls adds 700 units to the opcode budget of the group. This is a translation to TealGo, checked against the original program.

| | |
|---|---|
| Original | [m-reynaldo35/eth-avm-light-client](https://github.com/m-reynaldo35/eth-avm-light-client) at `a7da8de0`, `contracts/sync_committee/bench_app.py` |
| Authors | Copyright (c) 2026 m-reynaldo35 |
| License | `MIT` |

The [license](LICENSE) is that of the original.

## Programs

The digests are the SHA-256 of the approval programs. Those of the port are for AVM 14.

| Contract | Options of the build | Program of the port | Program of the original |
|---|---|---|---|
| [DonorIssuer](issuer.go) | none | `11bce248826ba430d9faeb4765b9263ab899c85f5d35f59a42bde87c33850d2b` | `e9a262c034240536a1fc65f5fd832d032b4e21984219d9b9792f607d2a8e13fd` |

## What was compared

Each test group ran twice on the ledger of go-algorand, once with the original program and once with the port. Both must have the same outcome, state, boxes, logs, inner transactions and fees, and fail at the same check.

| Contract | Compared | Limits |
|---|---|---|
| DonorIssuer | 399 groups | The called application is a test program |

Low scratch slots can hold other values at the end of a call. Only another application call of the same group could read them. 7 broken copies of the port in the scripts beside this file must fail the comparison. The table of failures ([pilots.csv](pilots.csv)) names each operation of the original that can fail, with the test that reaches it or the reason why none can.

```sh
tests/run.sh <go-algorand> <originals> <new directory> MIT/donor-issuer
```

[README.md](../../README.md#run-the-tests) says what this needs.

## Our part

The translation is under the terms above, as is every file here that names the original. The TealGo contributors wrote the tests, scripts and tables. Those without the notice of an original are under the MIT License.
