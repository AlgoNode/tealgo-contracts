# Valar

Three contracts of the Valar staking platform: the Noticeboard, the ValidatorAd and the DelegatorContract. These are translations to TealGo, checked against the original programs.

| | |
|---|---|
| Original | [ValarStaking/valar](https://github.com/ValarStaking/valar) at `a5331f52a0d7029f13f5c83abb9c32f1bb08f720`, `projects/valar-smart-contracts/smart_contracts` |
| Authors | (c) 2025 Valar Solutions GmbH |
| License | `BUSL-1.1` |

**Production use is not allowed without a license from Valar Solutions GmbH.** The [license](LICENSE) allows copies, changes and use that is not in production, and grants nothing more. On 2029-01-15 at the latest it changes to the GPL 2.0 or later.

## Programs

The digests are the SHA-256 of the approval programs. Those of the ports are for AVM 14.

| Contract | Options of the build | Program of the port | Program of the original |
|---|---|---|---|
| [Noticeboard](noticeboard.go) | `-D CLEAR=0x0b810143` | `1a72e2b61cc2f3a1e06a439562ad1a754e358545685a0fe07715e6c57ef019ee` | `c988e099df715e619caa6c33ca7df9d3d5aeeca3f767b6d4aa49b28a863a5dc4` |
| [Noticeboard](noticeboard.go) | `-D CLEAR=0x0e810143` | `0a43f281aaaf8738cc27bc58c97f0abbe23491e420b506ade0d35150ff7494ff` | see below |
| [ValidatorAd](validatorad.go) | `-D CLEAR=0x0b810143` | `b0ccf7842020e0b7e577291f2851fd77f3045c85b8c6625736cedbfbc5176168` | `1b300b78cdfd4b8679c33adf8496d6862f0371e12c10c569065ca8b6401fd2ad` |
| [ValidatorAd](validatorad.go) | `-D CLEAR=0x0e810143` | `cae07044c5b3a7a502af94299ff1b10d3c2f3ed9f7aa789e07ee90c7f5fd2720` | see below |
| [DelegatorContract](delegator.go) | none | `3c84095339c92f8ba863b016bfd222f6c089917c250a580f781f7319c26233a5` | `31d70d459c2d43f967b2b3f7da5807cdbb49bab0bdbf4164fd7cbf226897ea9c` |

The option `CLEAR` is the clear program of the applications that the contract creates. The second build goes with the other ports, the first with the originals.

## What was compared

Each test group ran twice on the ledger of go-algorand, once with the original program and once with the port. Both must have the same outcome, state, boxes, logs, inner transactions and fees, and fail at the same check.

| Contract | Compared | Limits |
|---|---|---|
| Noticeboard | 72,638 groups, and the chain of all three ports | Synthetic state |
| ValidatorAd | 49,660 groups, and the chain of all three ports | Synthetic state |
| DelegatorContract | 58,719 groups, and the chain of all three ports | Synthetic state |

Low scratch slots can hold other values at the end of a call. Only another application call of the same group could read them. 24 broken copies of the ports in the scripts beside this file must fail the comparison. The table of failures ([pilots.csv](pilots.csv)) names each operation of the original that can fail, with the test that reaches it or the reason why none can.

```sh
tests/run.sh <go-algorand> <originals> <new directory> BUSL-1.1/valar
```

[README.md](../../README.md#run-the-tests) says what this needs.

## Our part

The translations are under the terms above, as is every file here that names the original. The TealGo contributors wrote the tests, scripts and tables. Those without the notice of an original are under the MIT License.
