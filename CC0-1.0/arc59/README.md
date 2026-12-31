# ARC-59 router

The ASA Inbox Router of ARC-59. It keeps assets for accounts that have not opted in to them. This is a translation to TealGo, checked against the original program.

| | |
|---|---|
| Original | [algorandfoundation/ARCs](https://github.com/algorandfoundation/ARCs) at `9a42d07c`, `assets/arc-0059/contracts/arc59.algo.ts` |
| Authors | The source names its authors but no copyright holder |
| License | `CC0-1.0` |

The [text](LICENSE) is that of the original repository.

## Programs

The digests are the SHA-256 of the approval programs. Those of the port are for AVM 14.

| Contract | Options of the build | Program of the port | Program of the original |
|---|---|---|---|
| [ARC-59 router](arc59.go) | none | `4f4263f9a8930f90ee6406e5aff229f8da90862c2304918bfba6bc4dbca7f827` | `83343cf5061826c78b11d6aeab5a182a32a1a102afe17ac350866fa4ce3336b4` |

## What was compared

Each test group ran twice on the ledger of go-algorand, once with the original program and once with the port. Both must have the same outcome, state, boxes, logs, inner transactions and fees, and fail at the same check.

| Contract | Compared | Limits |
|---|---|---|
| ARC-59 router | 2,222 groups | Damaged boxes are synthetic |

Low scratch slots can hold other values at the end of a call. Only another application call of the same group could read them. 12 broken copies of the port in the scripts beside this file must fail the comparison. The table of failures ([pilots.csv](pilots.csv)) names each operation of the original that can fail, with the test that reaches it or the reason why none can.

```sh
tests/run.sh <go-algorand> <originals> <new directory> CC0-1.0/arc59
```

[README.md](../../README.md#run-the-tests) says what this needs.

## Our part

The translation is under the terms above, as is every file here that names the original. The TealGo contributors wrote the tests, scripts and tables. Those without the notice of an original are under the MIT License.
