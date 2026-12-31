# Algorand Daily Lottery

The daily lottery and the Spin & Win game. These are translations to TealGo, checked against the original programs.

| | |
|---|---|
| Original | [algodailylottery/algo-daily-lottery-verification-public](https://github.com/algodailylottery/algo-daily-lottery-verification-public), `lottery_contract.py` at `adba5054366d9d4059dfd4504d79d4695d66173c` and `spinwin_contract.py` at `1c8d4096f734eb2a12134bc61a60613658f8eabd` |
| Authors | Copyright (c) 2026 Algorand Daily Lottery |
| License | `MIT` |

The [license](LICENSE) is that of the original.

## Programs

The digests are the SHA-256 of the approval programs. Those of the ports are for AVM 14.

| Contract | Options of the build | Program of the port | Program of the original |
|---|---|---|---|
| [Daily Lottery](lottery.go) | none | `9e9ab2fab290933abc63cbec97459ef176fa02e281746d33bff1c132955dee3e` | `8a8f392d61cc5df28238e79cf58e9e37e50e8391314de5f7d7047be47b03ae73` |
| [Spin & Win](spinwin.go) | none | `abf4bcd972488fbde61ad889469bafe3fd964782d041b1c393ae425be9a10c96` | `5fff5ce8e7995740023ad5bf652d7897d27e0fdb176059025dc4624e67ee1a50` |

## What was compared

Each test group ran twice on the ledger of go-algorand, once with the original program and once with the port. Both must have the same outcome, state, boxes, logs, inner transactions and fees, and fail at the same check.

| Contract | Compared | Limits |
|---|---|---|
| Daily Lottery | 6,472 groups | The randomness beacon is a test program; stored values of the wrong kind not tested |
| Spin & Win | 9,530 groups | The randomness beacon is a test program; stored values of the wrong kind not tested |

Low scratch slots can hold other values at the end of a call. Only another application call of the same group could read them. 28 broken copies of the ports in the scripts beside this file must fail the comparison. The table of failures ([pilots.csv](pilots.csv)) names each operation of the original that can fail, with the test that reaches it or the reason why none can.

```sh
tests/run.sh <go-algorand> <originals> <new directory> MIT/daily-lottery
```

[README.md](../../README.md#run-the-tests) says what this needs.

## Our part

The translations are under the terms above, as is every file here that names the original. The TealGo contributors wrote the tests, scripts and tables. Those without the notice of an original are under the MIT License.
