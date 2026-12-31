# Tinyman governance, liquid staking and exchange

Seven contracts of Tinyman: the Vault, the Proposal Voting and the Rewards of the governance, tALGO and its staking, the AMM and the swap router. These are translations to TealGo, checked against the original programs.

| | |
|---|---|
| Original | [tinymanorg/tinyman-governance](https://github.com/tinymanorg/tinyman-governance) at `e71136f167c6bf29d00e40f1c87d8cbdd5299033`, [tinyman-consensus-staking](https://github.com/tinymanorg/tinyman-consensus-staking) at `95d9dc26ee0c452849a2c8734527d3475df0dc53`, [tinyman-amm-contracts-v2](https://github.com/tinymanorg/tinyman-amm-contracts-v2) at `1e23f3baabefd7b79bf28e61ab1c4436ab7d1f87` and [tinyman-periphery-contracts-v2](https://github.com/tinymanorg/tinyman-periphery-contracts-v2) at `384c13d7ece16ab8d0b3c6983688614183fed125`. Each source names its files |
| Authors | (c) 2022 to 2024 TM Distributed Development Ltd. Each source has the line of its original |
| License | `GPL-2.0-or-later` |

The originals were published under the Business Source License 1.1, which names the GPL 2.0 or later for the time after its change date. All these dates have passed: 2026-08-01 for the [governance](LICENSE-governance), 2026-12-01 for the [liquid staking](LICENSE-staking), 2026-01-01 for the [AMM](LICENSE-amm) and 2024-10-01 for the [router](LICENSE-periphery). The [text of the GPL](LICENSE-GPL-2.0) is here too.

## Programs

The digests are the SHA-256 of the approval programs. Those of the ports are for AVM 14.

| Contract | Options of the build | Program of the port | Program of the original |
|---|---|---|---|
| [Vault](tinymanvault.go) | none | `4306bf6438923ae43e66eaadb0eed14924ca756fe4eb6f516dd74173078ffd45` | `f22cb710fc04f5f6990805502ec75df801b39df9d3fb28a2b89cb4893f0072ec` |
| [Proposal Voting](tinymanvoting.go) | none | `23e46d7b0a25eddf09beb7ae5716dd76e08bfbed518d1f49205bfa1e99a36d2b` | `9b85841cc3bec3f395ac07333fb292347f67d6072a3cdc40b17ebcf435729209` |
| [Rewards](tinymanrewards.go) | none | `0595bdcd8dbbb4cbdea9051a34574fe6d860298202069faef5a1de14dd141f58` | `7eee857a72b093f809b174ef73d308c95b48f65e69429e25309b59c50cc0dfd1` |
| [tALGO](talgo.go) | none | `29ef7e914e2da514d4d5acf258bee0e8432736d3a0bdd0d4ebf1fd300c404021` | `2e2b4bfc12826113a346b85f8b4d3c9bbf40a490c23267622dd87a21d00be2b8` |
| [tALGO staking](talgostaking.go) | none | `7bbff4242b0be290d7ac5b92a8a0480b791c8bb424ff7052b21562f0688ed5c2` | `89893d698514f57635e0df1fe9c082585c1700b528903f731dec57b325b55505` |
| [AMM](tinymanamm.go) | none | `137e44476592cfabc89ff63e283972cf4b380e91c35a6bed1ce6d9b17f785e5c` | `dd63834ddcd51013ec0a22142497ad4c6d74e421e6c79149422c243346691f56` |
| [Swap router](tinymanrouter.go) | none | `aa2e4b4e072b5d194ca6bfbe0194f66d3985f36c7eb4f45923cd9cb38e65db78` | `b507018ab3b54351fbdc196b2aaab102511299a730ad8eb80e859560e40a81dc` |

## What was compared

Each test group ran twice on the ledger of go-algorand, once with the original program and once with the port. Both must have the same outcome, state, boxes, logs, inner transactions and fees, and fail at the same check.

| Contract | Compared | Limits |
|---|---|---|
| Vault | 2,549 groups, and random lives with the other two ports | Stored values of the wrong kind not tested |
| Proposal Voting | 5,062 groups, and random lives with the other two ports | Executed calls go to test programs; stored values of the wrong kind not tested |
| Rewards | 3,866 groups, and random lives with the other two ports | Stored values of the wrong kind not tested |
| tALGO | 2,377 groups | Some extreme amounts not tested; stored values of the wrong kind not tested |
| tALGO staking | 1,894 groups | Some extreme amounts not tested; stored values of the wrong kind not tested |
| AMM | 5,182 groups | Comparison only, not certified: takes groups that AVM 7 refuses, because it can use what other transactions of the group name; stored values of the wrong kind not tested |
| Swap router | 2,822 groups with the original AMM or a test program, and random lives with the port of the AMM | Comparison only, not certified: takes groups that AVM 7 refuses, because it can use what other transactions of the group name; stored values of the wrong kind not tested |

Low scratch slots can hold other values at the end of a call. Only another application call of the same group could read them. 119 broken copies of the ports in the scripts beside this file must fail the comparison. The table of failures ([pilots.csv](pilots.csv)) names each operation of the original that can fail, with the test that reaches it or the reason why none can.

```sh
tests/run.sh <go-algorand> <originals> <new directory> GPL-2.0-or-later/tinyman
```

[README.md](../../README.md#run-the-tests) says what this needs.

## Our part

The translations are under the terms above, as is every file here that names the original. The TealGo contributors wrote the tests, scripts and tables. Those without the notice of an original are under the MIT License.
