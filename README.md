# Contracts translated to TealGo

Contracts of Algorand and Ethereum projects, written again in [TealGo](https://tealgo.dev/) and compared with the original. Read them to see how larger contracts look in the language, or build one and check the comparison yourself.

- **Every folder has its own terms.** It has the name of its license. The MIT License of the compiler does not cover a translated contract.
- **No audit.** Nobody outside of the project has audited the compiler or a translation.
- The names of the projects belong to their owners, who have not reviewed the translations.

## Folders and terms

| Folder | Terms | Projects |
|---|---|---|
| [MIT](MIT) | MIT License | [Algorand Daily Lottery](MIT/daily-lottery/README.md), [DonorIssuer](MIT/donor-issuer/README.md), [OrangeCoin and OrangeMiner](MIT/orange/README.md), [OrangePlace](MIT/orangeplace/README.md), [ten Solidity examples](MIT/puya-sol-examples/README.md), [Réti](MIT/reti/README.md), [SP1 verifier](MIT/sp1/README.md), [xGov delegation Voter](MIT/xgov-delegation/README.md) |
| [Apache-2.0](Apache-2.0) | Apache License 2.0 | [Circle CCTP](Apache-2.0/cctp/README.md), [NTT of Folks Finance](Apache-2.0/folks-ntt/README.md) |
| [CC0-1.0](CC0-1.0) | Creative Commons Zero 1.0 | [ARC-59 router](CC0-1.0/arc59/README.md) |
| [GPL-2.0-or-later](GPL-2.0-or-later) | GNU General Public License 2.0 or later | [Tinyman governance, liquid staking and exchange](GPL-2.0-or-later/tinyman/README.md) |
| [GPL-3.0](GPL-3.0) | GNU General Public License 3.0. The project says if later versions count too | [Uniswap V2](GPL-3.0/uniswap-v2/README.md) |
| [LGPL-3.0](LGPL-3.0) | GNU Lesser General Public License 3.0, as for the GPL | [ConditionalTokens](LGPL-3.0/conditional-tokens/README.md) |
| [AGPL-3.0](AGPL-3.0) | GNU Affero General Public License 3.0, as for the GPL | [Biatec CLAMM](AGPL-3.0/biatec/README.md), [xGov Proposal and Council](AGPL-3.0/xgov/README.md) |
| [BUSL-1.1](BUSL-1.1) | Business Source License 1.1. **Production use is not allowed** without a license from the licensor | [dualSTAKE farm](BUSL-1.1/dualstake/README.md), [Tinyman order protocol](BUSL-1.1/tinyman-order/README.md), [Valar](BUSL-1.1/valar/README.md) |
| [Akita-BSL](Akita-BSL) | Akita Business Source License, a text of its own. Production use is allowed, except for a commercial service for subscriptions or recurring payments that competes with theirs | [Akita](Akita-BSL/akita/README.md) |
| [tests](tests) | MIT License | What the tests of several projects share |

The page of a project names the authors, the source with its revision, the terms, the digest of each program and what was compared. The text of the license lies beside it.

**Our own tests, scripts and lists are under the MIT License** in every folder except [xGov Proposal and Council](AGPL-3.0/xgov/README.md), where all files are under the AGPL-3.0. A file with text or code of an original has the license of the original, and its first lines name both. [LICENSES.tsv](LICENSES.tsv) has the license of every file. [LICENSE](LICENSE) says how the terms fit together.

## Build a contract

You need Go 1.27 and a clone of this repository. The compiler comes as a Go module, in the version that [go.mod](go.mod) names.

```sh
export GOPRIVATE='github.com/AlgoNode/*'    # as long as you need a login for the repositories
mkdir -p out
go tool tealgo build -o out/pool MIT/reti/reti.go
go tool tealgo build -D CLEAR=0x0b -o out/registry MIT/reti/registry.go
```

The first run also builds the compiler. If you have [installed](https://github.com/AlgoNode/tealgo#install) `tealgo` 0.9.0, leave `go tool` out. The directory after `-o` must be new, below one that exists. It gets the programs, the listing `approval.teal`, the interface and a [manifest](https://tealgo.dev/docs/build/) with the costs. A contract that needs options, such as `-D` here, has them in the table on its page.

This builds all of them and compares each program with the digest on its page:

```sh
./check.sh
```

Another version of the compiler can give other bytes. The digests are for AVM 14, without other options than those in the tables. No public network runs AVM 14 yet. Most ports also build for consensus v43 with `-avm 13`, and the compiler says why not if one does not. The pages do not have digests for that.

## What was compared

For most ports, each test group ran twice on the ledger of go-algorand, once with the original program and once with the port. Both had to have the same outcome, state, boxes, logs, inner transactions and fees, and to fail at the same check. Then copies of the port with one mistake each ran too, and the comparison had to notice them.

The ports of Solidity contracts ran against the original in an Ethereum virtual machine or against its recorded results. The page of each says which.

**What that does not say:**

- A port behaves like its original on the tested groups. No number of groups proves that for all of them. Each page has a column or a section with the limits, such as test programs in the place of other applications.
- It does not say whether a contract is safe to use, neither the port nor the original.
- Costs, program sizes and low scratch slots can differ from the original.

## Run the tests

The comparison needs more than Go: Linux on amd64, git, curl, jq, a C compiler, make, autoconf, automake and libtool. This gets go-algorand at `ea4fb39a870de590de6a06064944d6fdb0a04f05` and builds its crypto library, about 200 MB to download once:

```sh
./check.sh node                             # into out/node
vm="$PWD/out/node/go-algorand"
```

**Ports of Algorand contracts** also need the original programs. They belong to others and are not here. Make a directory with each program as `audit/programs/<sha256>`. The pages have the digests, and the first lines of most sources name the application. An algod gives its two programs, as long as nobody has updated it. Put the address of the algod into `ALGOD` and the number of the application into `ID`:

```sh
mkdir -p originals/audit/programs
for part in approval-program clear-state-program; do
  curl -fsS "$ALGOD/v2/applications/$ID" | jq -r ".params[\"$part\"]" | base64 -d >program
  mv program "originals/audit/programs/$(sha256sum program | cut -d ' ' -f 1)"
done
```

A project can need more, such as programs of others that its tests call. The failure names the digest of a missing one. Then compare one or more projects:

```sh
tests/run.sh "$vm" originals out/run MIT/reti CC0-1.0/arc59
```

It builds the ports, compares them for AVM 14 and checks that broken copies fail. It ends with the number of tests and leaves the logs in `out/run`.

**Ports of Solidity contracts** have scripts and inputs of their own, and their pages have the commands. They use `$vm` from above and a directory for temporary files:

```sh
export TMPDIR="$(mktemp -d "$HOME/ports.XXXXXX")"
```

[xGov Proposal and Council](AGPL-3.0/xgov/README.md#run-the-tests) builds the originals from their sources, which are here, and needs `uv` for that.

The tests become a part of a package of go-algorand, which is under the AGPL-3.0. The test program that comes out is under that license too. It stays in the directory of the run. Do not pass it on under other terms.

## Report a mistake

A port that does something else than its original, a wrong license or a missing author: write to security@nodely.io if money can depend on it, or else open an issue here. Name the port, the call and the revision of this repository. Report a wrong program for a correct source to the [compiler](https://github.com/AlgoNode/tealgo/blob/main/SECURITY.md), and a mistake in an original to its authors.

[AGENTS.md](AGENTS.md) is for coding agents. [CHANGELOG.md](CHANGELOG.md) says what changed.

Checked with compiler 0.9.0 and language 0.9.
