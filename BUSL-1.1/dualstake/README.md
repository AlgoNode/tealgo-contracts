# dualSTAKE farm

DualstakeFarm adds a reward in some asset to the blocks that a dualSTAKE application proposes. This is a translation to TealGo, checked against the original program.

| | |
|---|---|
| Original | [MythFinance/dualSTAKE-farm](https://github.com/MythFinance/dualSTAKE-farm) at `039e9cd4e1b2f6d368e902c49cad4e88beef0fde`, `projects/dualstakefarm-contracts/smart_contracts/dualstakefarm/contract.py` and common |
| Authors | (c) 2025 Myth Finance |
| License | `BUSL-1.1` |

**Production use is not allowed, apart from the uses that Myth Finance lists at the Algorand mainnet application 2921310717.** The [license](LICENSE) allows copies, changes and use that is not in production. On 2028-01-01 at the latest it changes to the GPL 2.0 or later.

## Programs

The digests are the SHA-256 of the approval programs. Those of the port are for AVM 14.

| Contract | Options of the build | Program of the port | Program of the original |
|---|---|---|---|
| [DualstakeFarm](farm.go) | none | `7328883da815df708e0e5fba5c2b3a57f31c3020c968999633afd1f533c7d3f0` | `492db80e262c3af9bbf99bb73fbc45228b4bd2f876c4b338498d7723a3d01dc4` |

## What was compared

Each test group ran twice on the ledger of go-algorand, once with the original program and once with the port. Both must have the same outcome, state, boxes, logs, inner transactions and fees, and fail at the same check.

| Contract | Compared | Limits |
|---|---|---|
| DualstakeFarm | 5,281 groups | The dualSTAKE application and the pool are one test program |

Low scratch slots can hold other values at the end of a call. Only another application call of the same group could read them. 21 broken copies of the port in the scripts beside this file must fail the comparison. The table of failures ([farm.csv](farm.csv)) names each operation of the original that can fail, with the test that reaches it or the reason why none can.

```sh
tests/run.sh <go-algorand> <originals> <new directory> BUSL-1.1/dualstake
```

[README.md](../../README.md#run-the-tests) says what this needs.

## Our part

The translation is under the terms above, as is every file here that names the original. The TealGo contributors wrote the tests, scripts and tables. Those without the notice of an original are under the MIT License.
