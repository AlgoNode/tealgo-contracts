# Tinyman order protocol

The registry of the order protocol and the order application that each user has. These are translations to TealGo, checked against the original programs.

| | |
|---|---|
| Original | [tinymanorg/tinyman-order-protocol](https://github.com/tinymanorg/tinyman-order-protocol), the registry at `a1fa5c34c11d1da4a8b26e656fa30d0d0670c40e` and the order at `0963647486bb05b77f371decddf6397a823e74e7` |
| Authors | (c) 2025 TM Distributed Development Ltd |
| License | `BUSL-1.1` |

**Production use is not allowed without a license from TM Distributed Development Ltd.** The [license](LICENSE) allows copies, changes and use that is not in production, and grants nothing more. On 2027-06-01 it changes to the GPL 2.0 or later.

## Programs

The digests are the SHA-256 of the approval programs. Those of the ports are for AVM 14.

| Contract | Options of the build | Program of the port | Program of the original |
|---|---|---|---|
| [Registry](registry.go) | none | `f2662eca62fffd5f26c40aaf9c91f885aae036d2dc59adf56774df546e5308d9` | `edf6bfc25103561fbc53f12e3ed8b9544d48f8d624aec2a308cbe40638aebd6f` |
| [Order](order.go) | none | `86311eee9f2c76e3c229e9e3b1832bb51e15f8750e55e5086396a76b2fa6a68b` | `c3da8b437b74541291221d69fc169b84044a5ad07ae72303bba1d4698372b3fb` |

## What was compared

Each test group ran twice on the ledger of go-algorand, once with the original program and once with the port. Both must have the same outcome, state, boxes, logs, inner transactions and fees, and fail at the same check.

| Contract | Compared | Limits |
|---|---|---|
| Registry | 1,859 groups, and random lives with the port of the order application | The Vault is a test program; stored values of the wrong kind not tested |
| Order | 4,068 groups, and random lives with the port of the registry | The Vault and the swap router are test programs; stored values of the wrong kind not tested |

Low scratch slots can hold other values at the end of a call. Only another application call of the same group could read them. 34 broken copies of the ports in the scripts beside this file must fail the comparison. The table of failures ([pilots.csv](pilots.csv)) names each operation of the original that can fail, with the test that reaches it or the reason why none can.

```sh
tests/run.sh <go-algorand> <originals> <new directory> BUSL-1.1/tinyman-order
```

[README.md](../../README.md#run-the-tests) says what this needs.

## Our part

The translations are under the terms above, as is every file here that names the original. The TealGo contributors wrote the tests, scripts and tables. Those without the notice of an original are under the MIT License.
