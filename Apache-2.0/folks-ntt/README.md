# NTT of Folks Finance

Five contracts for native token transfers between chains: the token, the manager, the manager of the transceivers and two that also pay an executor. These are translations to TealGo, checked against the original programs.

| | |
|---|---|
| Original | [Folks-Finance/algorand-ntt-contracts](https://github.com/Folks-Finance/algorand-ntt-contracts) at `57d784c69ec7e5b54e2409bb2b05af84a7378450` and [Folks-Finance/executor-contracts](https://github.com/Folks-Finance/executor-contracts) at `224286a87141072e7ade51c67d8b213e814adcb8`. Each source names its files |
| Authors | Copyright 2025 Folks Finance Private Foundation |
| License | `Apache-2.0` |

The [notice of the authors](LICENSE) and the [text of the license](LICENSE.apache) are those of the originals. Neither repository has a NOTICE file. The packages [folks](folks), [limits](limits), [roles](roles) and [upgrade](upgrade) come from the library of the same authors and are under the [MIT License](LICENSE.library). Each file says which license it has.

## Programs

The digests are the SHA-256 of the approval programs. Those of the ports are for AVM 14.

| Contract | Options of the build | Program of the port | Program of the original |
|---|---|---|---|
| [NttTokenExisting](token.go) | none | `3fa68b0700794f7e1e0bea60b70f9ec5f9f47117808ebdfb014c5b65ac1537ae` | `4aed24ec4175d5eda40f5b9a8dbed0f44cb5ef9b64d7dd6ff14e61ea5839dbec` |
| [NttManager](manager.go) | none | `a442e1e492df4b6bac092bbcbd86f83efa555eedcd28a9a826b1e1a344b6ee62` | `62f733024100a73e355d4b4e334948af3213c4729f2073ce40ed1cd74ada425f` |
| [NttManagerWithExecutor](executor.go) | none | `09bd59647e3b55836ab3e7157e37ed12afe51cb8bf83d66f42e6c636b4616794` | `d8a26462ebf1c53590c398d9ba4984cf6253ea408ccb8eef3b64f42a40ed87b6` |
| [NttManagerWithTokenPaymentExecutor](tokenexecutor.go) | none | `38fcd6e6e9615531084a0a03e8588c003899c8f1d868ba0832db3aea8bb542a8` | `a770aec8bda79b28488e03a3b63aef0270b5315d304c8c57009f1c819752f8c6` |
| [TransceiverManager](transceivers.go) | none | `72eecaef44e617c7ed0bd51d0f4a532c2b2ce3abb01b5d171eed2069e42450bf` | `7db4b1367ef73e2bda3c095bda6302da7aa3a942e10cb79e5ef02a59eaaafe1a` |

## What was compared

Each test group ran twice on the ledger of go-algorand, once with the original program and once with the port. Both must have the same outcome, state, boxes, logs, inner transactions and fees, and fail at the same check.

| Contract | Compared | Limits |
|---|---|---|
| NttTokenExisting | 1,654 groups | Stored values of the wrong kind not tested |
| NttManager | 9,715 groups with the deployed token | The manager of the transceivers is a test program |
| NttManagerWithExecutor | 2,508 groups, some with the deployed manager and token | The executor is a test program; the highest cost is 31 above the original |
| NttManagerWithTokenPaymentExecutor | 2,572 groups, some with the deployed manager and token | The executor is a test program; the highest cost is 35 above the original |
| TransceiverManager | 4,560 groups, some with the deployed manager and token | The transceivers are test programs; the highest cost is 1,129 above the original, for the prices of 32 transceivers |

Low scratch slots can hold other values at the end of a call. Only another application call of the same group could read them. 78 broken copies of the ports in the scripts beside this file must fail the comparison. The tables of failures ([executor.csv](executor.csv), [manager.csv](manager.csv), [token.csv](token.csv), [tokenexecutor.csv](tokenexecutor.csv), [transceivers.csv](transceivers.csv)) name each operation of the original that can fail, with the test that reaches it or the reason why none can.

```sh
tests/run.sh <go-algorand> <originals> <new directory> Apache-2.0/folks-ntt
```

[README.md](../../README.md#run-the-tests) says what this needs.

## Our part

The translations are under the terms above, as is every file here that names the original. The TealGo contributors wrote the tests, scripts and tables. Those without the notice of an original are under the MIT License.
