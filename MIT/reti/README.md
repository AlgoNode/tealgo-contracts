# Réti

Two contracts of the Réti open pooling protocol: the staking pool and the registry of the validators that creates the pools. These are translations to TealGo, checked against the original programs.

| | |
|---|---|
| Original | [algorandfoundation/reti](https://github.com/algorandfoundation/reti) at `4caca165`, `contracts/contracts/stakingPool.algo.ts` and `validatorRegistry.algo.ts` |
| Authors | Copyright (c) 2024 Algorand Foundation |
| License | `MIT` |

The [license](LICENSE) is that of the original.

## Programs

The digests are the SHA-256 of the approval programs. Those of the ports are for AVM 14.

| Contract | Options of the build | Program of the port | Program of the original |
|---|---|---|---|
| [Staking pool](reti.go) | none | `5dfa0e3cce4fb895624cf2ba1943bd9b2d846c5ebe4eaf2a15876b39469215c5` | `a1a45e1c67c03ee4bcf3c6fe614b4020d70e40516002fb7378d71e4271000f37` |
| [ValidatorRegistry](registry.go) | `-D CLEAR=0x0b` | `b5b91ee8978d7a28a813e58019c9608a47bb806843ca43c4ce53a6932b7f8ce0` | `e8f578bc97e9ba5a4bfdce0a2f446dc438c5a134defb49b94db81cd50773333c` |
| [ValidatorRegistry](registry.go) | `-D CLEAR=0x0e` | `0c2c2640d8319a27ddc631284d98fe98a9bfb944c28b6104c8645884e2d738a2` | see below |

The option `CLEAR` is the clear program of the pools that the registry creates. The second build of the registry goes with the port of the pool, the first with the original pool. Both contracts need AVM 14 here.

## What was compared

Each test group ran twice on the ledger of go-algorand, once with the original program and once with the port. Both must have the same outcome, state, boxes, logs, inner transactions and fees, and fail at the same check.

| Contract | Compared | Limits |
|---|---|---|
| Staking pool | 2,561 groups, other number of budget calls | Number of budget calls differs |
| ValidatorRegistry | 12,568 groups, and a life with the port of the pool | The number of budget calls can differ; the NFD contracts are test programs; absent stored values not tested |

Low scratch slots can hold other values at the end of a call. Only another application call of the same group could read them. 34 broken copies of the ports in the scripts beside this file must fail the comparison. The table of failures ([pilots.csv](pilots.csv)) names each operation of the original that can fail, with the test that reaches it or the reason why none can.

```sh
tests/run.sh <go-algorand> <originals> <new directory> MIT/reti
```

[README.md](../../README.md#run-the-tests) says what this needs.

## Our part

The translations are under the terms above, as is every file here that names the original. The TealGo contributors wrote the tests, scripts and tables. Those without the notice of an original are under the MIT License.
