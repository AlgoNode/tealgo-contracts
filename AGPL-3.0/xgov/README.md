# xGov Proposal and Council

The three deployed releases of the xGov Proposal contract and the deployed xGov Council. These are translations to TealGo, checked against the original programs. They are a study of equal behavior and are not deployed.

| | |
|---|---|
| Original | [algorandfoundation/xgov-beta-sc](https://github.com/algorandfoundation/xgov-beta-sc), `smart_contracts/proposal/contract.py` at the tags v1.0.0 (`ec0f3c22`), v2.0.0 (`5bbfc2d4`) and v3.0.0 (`e6e3d486`), `smart_contracts/council/contract.py` at council-v1.1.2-mainnet (`591fe306`) |
| Authors | Algorand Foundation, the author that `pyproject.toml` names. The files have no copyright line |
| License | GNU Affero General Public License 3.0, see [LICENSE](LICENSE). The original does not say if later versions count too, so the files here say `AGPL-3.0-only` |

The ports, tests, scripts and tables of this folder are all under this license, also where the tests of other projects are under the MIT License. Who lets others use a changed version over a network has to offer them its source. [original](original/README.md) has the unchanged sources.

## Programs

The digests are the SHA-256 of the approval programs. Those of the ports are for AVM 14. Each original, built with the compiler of its release, gives the bytes that are deployed.

| Contract | Options of the build | Program of the port | Program of the original |
|---|---|---|---|
| [Proposal v1.0.0](v1.go) | none | `81fbff9f6525cd5a70d3a70b90c636675e0d9162253092db5af054b33017d0b9` | `c1327a5a6b87d4d9400e911eb741fcf5c755032b22ffb06adde5e880cd8f656c` |
| [Proposal v2.0.0](v2.go) | none | `eb2fc5ad87b6297dffd75c46d31798d21532e782bc71066e36e8596e8623d201` | `b6e6e4c7cf43a54f4f3141b42b1a55f26fdbf2e926080567128d8c574ef7ad96` |
| [Proposal v3.0.0](v3.go) | none | `415746811a7f005165cabbf932abd3525c747105e1bc719fb4a5945edc866436` | `6eec1b5f1b926d77b618cc06f61ab44860b8ed8434ff2d44b40c77acf8ac64a6` |
| [Council](council.go) | none | `17b9b0944aae5160f02bc5311f56f1cbf6f1b0033e2c3131cdc7a138a2c9681d` | `c462556732cbbe43eeb068dc4ce9f19a976541ddc174ca555172e3fa344c6b95` |

## Shared packages

The three Proposals share most of their steps. Each contract has its own router and the steps in which its release differs. What releases have in common is in two packages:

| Package | Used by | In it |
|---|---|---|
| [`proposal`](proposal/proposal.go) | v1, v2, v3 | The state of all releases, the settings of the Registry, who may call, the payments, the checks of a request and its deposit, the description, the check of the group, `drop` and `delete` |
| [`later`](later/later.go) | v2, v3 | The first values of the state, the checked arguments, the terms that are copied when a draft opens, and `open`, `submit`, `assign_voters`, `review`, `fund`, `finalize` and `get_voter_box` |

## Run the tests

```sh
AGPL-3.0/xgov/run.sh <go-algorand> <new directory>
```

[README.md](../../README.md#run-the-tests) says what this needs. The script also needs `uv` with Python 3.13, about 5 GB of memory and half an hour. The PuyaPy versions come from the cache of `uv`. Set `UV_OFFLINE=0` once to download them. The script builds the originals and stops if one that is deployed has another digest. Then it compares the ports for AVM 14, with and without the optimizer, and for AVM 13. 47 broken copies must fail in the named scenario. The result must be that of [baseline.txt](baseline.txt) and [costs.tsv](costs.tsv). `BASELINE=write` records new ones.

## What was compared

Both programs get the same groups on ledgers with the same history. Each group must have the same result: approval or failure, state and boxes, logs, inner transactions, fees, balances and minimum balances. If a group fails, both programs must fail at the same check. [pilots.csv](pilots.csv) names each operation of the original that can fail and the place in the port that belongs to it, or the reason why it cannot fail. The run must reach every entry that has no reason, and every instruction of the original. [refused.csv](refused.csv) lists the groups that the node refuses before a program runs. They say nothing about a port.

For the Proposals:

- **A small program stands for the Registry.** It holds any global state, creates Proposals and passes calls on. The tests can so store settings that the real Registry would refuse.
- **Lives.** 18 proposals, for three categories and six ends: funded, blocked, rejected, a tie, too few votes, and a vote of the whole committee. State, answers and payments are also checked against values worked out by hand. Two proposals end before a vote.
- **States.** All other scenarios put a proposal in some state and make one or a few calls. They cover every method in every status, finalized and not, from every role, directly and through the Registry. They change each stored value and each setting to absent, extreme and of the other kind. They send each argument in malformed forms, leave out each reference and try short fees.
- **Edges.** The first and last second of each term, amounts at the ends of each category, both quorums, all splits of votes, full counters, groups of up to 16 calls, and a description from 1 to 32,768 bytes in pieces.
- **Random calls.** 24 sequences for each release, half of them on a chain that pays rewards.
- **The real Registry.** The Registry of the same release creates the port and plays five lives and six random sequences with it, with the real Council for v2.0.0 and v3.0.0. The Registry is built from source here. Nobody has compared it with the deployed one.

For the Council:

- **A small program stands for the Registry and for three Proposals.** It holds any state, accepts or refuses what the Council asks, and keeps the decision.
- **A life** with six accounts, three decisions and changing members, checked against values worked out by hand.
- **Every method** from every account, in malformed forms, with absent, extreme and wrongly typed values in all three contracts, without each reference, with short fees and with a balance around the minimum.
- **Votes.** Every split of up to six votes in councils of zero to eight members, all kinds of flag bytes, vote boxes that no council can have written, up to 200 earlier votes, two decisions in one group, and other applications in the place of the Proposal.
- **Random calls.** 24 sequences, half of them on a chain that pays rewards.
- **All ports together.** The Registry of each release works with the ported Proposal of that release and the ported Council, next to the same Registry with both originals. It plays five lives and six random sequences for each release, in which members also leave and join.

The Proposals and the Council refuse every opt-in. To test the clear programs, an account joins an earlier program of the application and then leaves the tested one.

## Differences

Nothing that the comparison sees differs, except what the harness leaves out:

- **Scratch space.** The ports keep values in low scratch slots. The originals do not use any. A later call in the same group could read them.
- **Deletion of the metadata box.** The originals of v2.0.0 and v3.0.0 delete the box twice before they write a new description. The second time does nothing. The ports delete it once.
- **A setting of the wrong kind.** This is about the Proposals. If the Registry held bytes where an integer belongs, the original would fail when it stores the value. The port fails when it checks the kind, just before. The real Registry cannot get into that state.
- **Budget.** No program asks for more budget, so there is nothing to compare. The ports of the Proposals cost more units than the originals in most methods, see below. Every method still fits the 700 units of one call, also with the most voters whose boxes one call can name. A vote in the Council is the exception, in the original too: its cost grows with the votes before it.

## Size and cost

| Program | Original | Port, AVM 14 | Port, AVM 13 | Port, no optimizer | Groups compared |
|---|---:|---:|---:|---:|---:|
| Proposal v1.0.0 | 3,800 | 3,093 | 3,093 | 5,255 | 67,197 |
| Proposal v2.0.0 | 4,027 | 3,565 | 3,565 | 6,261 | 73,795 |
| Proposal v3.0.0 | 4,250 | 3,804 | 3,784 | 6,670 | 75,057 |
| Council | 609 | 577 | 577 | 868 | 12,982 |

The limit is 8,192 bytes for both programs together. No optimizer means `-O 0`. That build is only a check of the compiler. It needs more than 700 units to open a proposal of v2.0.0 or v3.0.0, so the tests give both programs the budget of one more call there.

The next table is for the Proposals. It has the average cost of all successful calls in the tests, original / port, for AVM 14. Calls through the small program include its own cost, which is the same for both. `costs.tsv` also has the highest costs.

| Method | v1.0.0 | v2.0.0 | v3.0.0 |
|---|---:|---:|---:|
| `assign_voters` | 162 / 219 | 192 / 250 | 191 / 242 |
| `create` | 320 / 348 | 339 / 376 | 353 / 359 |
| `delete` | 70 / 115 | 67 / 81 | 67 / 81 |
| `drop` | 118 / 152 | 119 / 151 | 122 / 144 |
| `finalize` | 143 / 177 | 145 / 177 | 148 / 170 |
| `fund` | 111 / 145 | 93 / 123 | 96 / 115 |
| `get_state` | 181 / 210 | 179 / 208 | 187 / 206 |
| `get_voter_box` | | 52 / 73 | 52 / 68 |
| `get_voting_state` | | 197 / 258 | 193 / 277 |
| `op_up` | 22 / 55 | 22 / 53 | 22 / 45 |
| `open` | 299 / 267 | 468 / 576 | 463 / 566 |
| `review` | 68 / 113 | 95 / 146 | 100 / 142 |
| `scrutiny` | 250 / 281 | 158 / 224 | 157 / 227 |
| `submit` | 194 / 218 | 118 / 169 | 118 / 159 |
| `unassign_absentees` | |  | 219 / 231 |
| `unassign_voters` | 192 / 235 | 185 / 217 | 218 / 235 |
| `upload_metadata` | 93 / 123 | 94 / 134 | 95 / 131 |
| `vote` | 254 / 265 | 274 / 304 | 339 / 357 |

In most methods of v1.0.0 and v2.0.0 about 30 units of each call are the price of the `match` that finds the method. AVM 14 charges it by the number of its labels. The port of v3.0.0 has enough methods for the cheaper lookup of the compiler, which saves 10 units in each of them for 20 bytes. The originals are AVM 10 programs and pay one unit. Built for AVM 13, the ports cost between 62 units less and 81 more than the originals on average. The highest cost of a whole group in the tests, in units, original / port, was 1,586 / 2,451 for v1.0.0, 1,714 / 2,467 for v2.0.0 and 1,714 / 2,195 for v3.0.0. The ports for AVM 13 needed 1,843, 1,891 and 1,843.

Assigning and removing voters depends on their number. One call with n voters costs, original / port:

| Release | Assign | Remove |
|---|---|---|
| v1.0.0 | 80 + 54 n / 128 + 60 n | 71 + 50 n / 126 + 51 n |
| v2.0.0 | 87 + 52 n / 131 + 58 n | 79 + 58 n / 127 + 56 n |
| v3.0.0 | 87 + 52 n / 123 + 58 n | 79 + 64 n / 110 + 58 n |

The formulas come from calls with none to six voters. One call can name eight boxes. With eight voters no port needs more than 608 units. A call that uses boxes which other calls in the group name can have more voters. By these formulas the port reaches the limit of the budget earlier there, if no other call adds budget: after 9 instead of 11 voters for an assignment in every release, and after 11 instead of 12 for a removal in v1.0.0. A removal reaches it after 10 voters in both programs of v2.0.0, and in v3.0.0 after 10 in the port and 9 in the original.

The methods of the Council cost, original / port:

| Method | AVM 14 | AVM 13 |
|---|---:|---:|
| `create` | 51 / 59 | 51 / 59 |
| `add_member` | 63 / 75 | 63 / 67 |
| `remove_member` | 62 / 74 | 62 / 66 |
| `update_council` | 35 / 37 | 35 / 37 |
| `op_up` | 17 / 26 | 17 / 18 |
| `vote`, the first on a Proposal | 105 / 114 | 105 / 106 |
| `vote` after n others | 108 + 37 n / 119 + 31 n | 108 + 37 n / 109 + 30 n |
| `vote` after n others that decides | 153 + 37 n / 168 + 31 n | 153 + 37 n / 157 + 30 n |

The votes include the small program that stands for the Registry and the Proposal, which is the same for both. If no other call adds budget, the original takes a vote after up to 16 others, or 15 if it decides. The port takes both after up to 18, and after 19 if it is built for AVM 13.

## Use with a Registry

Do not deploy these programs. For a trial, the Registry sets three conditions:

- **Size.** The Registry of v3.0.0 takes a program in a box and refuses it if it has fewer than 4,096 bytes together with the clear program. The port has fewer, so the test fills it with zero bytes behind the last instruction. That of v2.0.0 takes the port as it is.
- **Program inside.** The Registry of v1.0.0 has the Proposal in its own program. The test replaces it there and fills it up to the same size.
- **Clear program.** Its version must be that of the approval program, so the Registry needs the clear program of the port.

## Gaps

- No deployed application was called, and no state of the main network was used.
- States that a real proposal cannot reach are placed by a test program. They are not evidence that such states exist.
- Combinations of two faults in one call are only tested where the random sequences happen to make them.
- The Registry has no port.
- In the runs of all ports together, the council has at most three members. Larger ones are only tested with the small program.
- The names of the checks compare places, not messages. TealGo programs do not carry the messages of the original.
