# Translated contracts for coding agents

Ports of contracts of other projects to TealGo. For the language read the [guide for agents](https://tealgo.dev/docs/agents/index.md) first. It has the rules, the errors and the tests. This repository has examples.

## Licenses first

**Look at the first line of the file before you copy from it.** `SPDX-License-Identifier` names its license, and the lines after it name the author. The folder tells what you may do:

| Folder | Into which project may code go? |
|---|---|
| `MIT`, `Apache-2.0` | Any, with the copyright line and the text of the license. For Apache-2.0 also with the NOTICES and a note of your changes |
| `CC0-1.0` | Any |
| `GPL-2.0-or-later`, `GPL-3.0` | Only into one under a GPL that fits, whose source is given to those who get the program |
| `LGPL-3.0` | As for the GPL. Do not count on the exception for linked libraries, since a contract has no linking |
| `AGPL-3.0` | Only into one under the AGPL-3.0. Who lets others use it over a network has to offer its source |
| `BUSL-1.1` | **Not for production.** Do not deploy it and do not put it into a product. Read the parameters at the start of its LICENSE |
| `Akita-BSL` | Read its [LICENSE](Akita-BSL/akita/LICENSE). It excludes some commercial services |

- Never copy from a folder that does not fit the project of the user. Say so and write the part anew from the documentation of the language.
- Keep the first lines of a file that you copy, and take the text of the license along.
- A changed copy is still a derived work. Another name or order does not change that.
- This table is a help and no legal advice. The text of the license counts. If it is not clear, ask the user.

## Learn from a port

Start a new contract from the [guide](https://tealgo.dev/docs/agents/index.md) and its complete example, not from a port. A port keeps the behavior of its original, such as the order of its checks and its error texts, also where a new contract would do it in another way. Take a port to see how a pattern looks in TealGo:

| Pattern | Port | License |
|---|---|---|
| A small contract: owner, event, getter | [counter.go](MIT/puya-sol-examples/counter.go), [admin.go](MIT/puya-sol-examples/admin.go) | MIT |
| Create an asset and send it | [issuer.go](MIT/puya-sol-examples/issuer.go) | MIT |
| Signature programs | [hashlock.go](MIT/puya-sol-examples/hashlock.go), [callone.go](MIT/puya-sol-examples/callone.go) | MIT |
| A staking pool, and a registry that creates pools | [reti.go](MIT/reti/reti.go), [registry.go](MIT/reti/registry.go) | MIT |
| Draws with a randomness beacon | [lottery.go](MIT/daily-lottery/lottery.go) | MIT |
| Vote for others in another application | [voter.go](MIT/xgov-delegation/voter.go) | MIT |
| Check a Groth16 proof, with more budget from inner calls | [verifier.go](MIT/sp1/verifier.go) | MIT |
| Hold assets for accounts that have not opted in | [arc59.go](CC0-1.0/arc59/arc59.go) | CC0-1.0 |
| A token with allowances | [Token.go](Apache-2.0/cctp/Token.go), for tests only | MIT |
| Roles, rate limits and updates with a delay, as shared packages | [roles](Apache-2.0/folks-ntt/roles/roles.go), [limits](Apache-2.0/folks-ntt/limits/limits.go), [upgrade](Apache-2.0/folks-ntt/upgrade/upgrade.go) | MIT |
| Messages between chains | [transceivers.go](Apache-2.0/folks-ntt/transceivers.go), [MessageTransmitterV2.go](Apache-2.0/cctp/MessageTransmitterV2.go) | Apache-2.0 |
| An exchange of two assets, and a router | [tinymanamm.go](GPL-2.0-or-later/tinyman/tinymanamm.go), [tinymanrouter.go](GPL-2.0-or-later/tinyman/tinymanrouter.go) | GPL-2.0-or-later |
| A factory with the program of its children inside | [factory.go](GPL-3.0/uniswap-v2/factory.go), [pair.go](GPL-3.0/uniswap-v2/pair.go) | GPL-3.0-or-later |
| Several releases of a contract with shared packages | [xgov](AGPL-3.0/xgov/README.md#shared-packages) | AGPL-3.0-only |

Look into the [standard library](https://tealgo.dev/docs/stdlib/) before you copy a helper from here. It has tokens, roles, a pause and wide math under the MIT License.

## Build and test

```sh
mkdir -p out
go tool tealgo build -o out/pool MIT/reti/reti.go    # -o must name a new directory
./check.sh                                           # all programs against the digests on the pages
```

- Paths of imports start with `github.com/AlgoNode/tealgo-contracts/`. A contract imports packages of its own project and of `tealgo/`, nothing else.
- `go build` cannot build the contracts. They are TealGo, and `go.mod` hides their folders from the go command.
- The options of a build are in the table on the page of the project.
- The comparison with an original needs go-algorand and the program of the original, see [Run the tests](README.md#run-the-tests). Say that it did not run if you have not run it.
- Say in your answer that nobody has audited the ports.

## Change this repository

- A port must keep the behavior of its original. If its program changes, the comparison has to run again before the digest on the page changes: `go test . -args -write` writes the new digests.
- Never change a file `LICENSE`, `NOTICES` or below `original`, and never the first lines that name an author.
- A new file needs its line `SPDX-License-Identifier` and a row in [LICENSES.tsv](LICENSES.tsv).
- Code of one project does not go into another one.
