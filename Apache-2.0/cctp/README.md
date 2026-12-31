# Circle CCTP v1 and v2 on TealGo

Each domain runs three independent applications. A separate [local integration token](Token.go)
implements allowances, transfers, restricted mint and burn, balances and supply.
These examples have not been audited for use as a live bridge.

| Circle contracts | v1 | v2 | Original constructors and public methods, v1 / v2 |
|---|---|---|---:|
| MessageTransmitter | [source](MessageTransmitter.go) | [source](MessageTransmitterV2.go) | 32 / 32 |
| TokenMessenger | [source](TokenMessenger.go) | [source](TokenMessengerV2.go) | 20 / 29 |
| TokenMinter | [source](TokenMinter.go) | [source](TokenMinterV2.go) | 26 / 27 |

[The ABI test](tests/history_test.go.txt) checks all 166 signatures against
the pinned solc builds, including read-only status, creation and each contract's
events with fields. The zero-field Pause and Unpause events use their ARC-28
selectors directly. Each app has a bare NoOp for budget pooling. TokenMessengerV2
adds one AVM-only authorization method for indirect deposits. Both messengers
and the v1 transmitter offer an explicit native creation route.

## How the applications communicate

- Local contracts are AVM application IDs. Public ARC-4 methods use `uint64`
  for them. The protocol payload carries these IDs as zero-padded big-endian
  words. Other `bytes32` fields stay `byte[32]`, including remote identities.
  Attesters use the last 20 bytes of Keccak of the recovered public key,
  left-padded to 32 bytes. Both versions reject zero and non-padded
  attesters when installing them, including during creation or initialization.
  The v1 constructor silently sets the manager. Later changes and the v2
  initializer emit `AttesterManagerUpdated`.
- The [transmission library](transmit/transmit.go) checks low s,
  signature count, strict signer order, membership, caller, domain, version and
  replay. The transmitter marks a nonce before invoking the destination handler.
  A rejected inner transaction rolls back the entire group. V2 uses the current
  AVM round for expiration. AVM argument, log, group, fee and resource limits
  still apply even where the configured maximum body size is larger.
- The [messenger](relay/relay.go) transfers from the actual depositor
  to the minter account. The [minter](issue/issue.go) checks the
  configured caller application, pause state, burn limit or remote token
  mapping. Its v2 six-argument Solidity mint overload is `mintWithFee` in
  ARC-4. The four-argument method retains the name `mint`.
- [Role checks](roles/roles.go) use the signed sender. The rescuer
  calls the standard `transfer(address,uint256)bool` selector and accepts
  missing return data, including event-only success. An explicit ARC-4 result
  must be true. A separate `void` selector would be a different token ABI.

### Address conversion and replacement

Both transmitters authenticate the original message before converting its
header recipient to the low 20 bytes. A local handler must be representable
as a nonzero 64-bit application ID. Any higher bits **within those 20 bytes**
cause rejection. This check is separate from the destination caller word,
which must be zero or match the complete wire identity of the caller.

Use the same address model for the v1 transmitter and messenger in a domain.

- Standard `create` accepts new v1 sends and burns from zero-padded
  Ethereum accounts or from apps identified by their padded IDs. This stops
  the domain issuing messages for a native account whose suffix another
  account could claim. V1 replacement checks the low 20 bytes of the
  original sender and depositor against the entire local caller identity.
  The outbound message preserves both original 32-byte words, including
  any high bytes. A burn uses the configured local body version.
- `createNative` retains full-width wallet identities. V1 replacement
  requires an exact match, including the first 12 bytes. Both native
  messengers also retain the full mint destination on receipt. Other
  domain, caller, amount and signature checks still apply.

For an inner deposit the wire depositor and event field are the padded
caller app ID. Token funding and spending authorization use the actual
sender account. The v1 `DepositForBurn` event now uses an ARC-4 `address`
for the burn token. An ordinary deposit supplies the padded local app ID.
Replacement preserves the signed token word in the burn body and logs
its low 20 bytes, padded to the ARC-4 address width. V2 retains its
`uint64` local token event field.

### Initialization

Both v2 proxy-facing applications provide the original public, one-shot
initializer. **Initialize in the same group that creates the application. Until
then anyone can call the initializer and become the owner.** For an atomic deployment, a creator app can create each target by inner call,
read its created ID, fund that account for minimum balance and boxes, and
invoke initialize by another inner call in the same outer group. The tests
use isolated ledgers with separate create and initialize calls. They include
a non-creator initializer and a rejected second initialization. The TealGo
deployment has no upgradeable proxy or implementation lock. Initialization
installs the supplied attester list. The history test includes the direct
deployment factory in that list to match the pinned reference.

### V2 deposit origin

The pinned puya-sol compiler [rejects tx.origin](https://github.com/algorandfoundation/puya-sol/blob/8285292d4197c786ec7d5c4c5635bb8f69b29cbc/tests/solidity-semantic-tests/tests/puyasolRegression/test_tx_origin_refused.py).
Its [historical build](https://github.com/algorandfoundation/puya-sol/blob/8285292d4197c786ec7d5c4c5635bb8f69b29cbc/tests/chainwide-historical-diff/build_v2_avm.py)
removes the distinct-origin branch under patch P1 because those deposits
are direct. Direct TealGo calls check the sender's denylist entry.

For an indirect deposit, put `authorizeDeposit(byte[][])void` immediately
before the top-level application call. Each element in the path is the
eight-byte big-endian child index followed by the child transaction's
canonical msgpack. The contract reads the next transaction's actual sender
and ID and applies the pinned node's [InnerID](https://github.com/algorand/go-algorand/blob/ea4fb39a870de590de6a06064944d6fdb0a04f05/data/transactions/transaction.go#L298)
at each step. An inner deposit must have that exact transaction ID, and
both the origin and immediate sender must pass the denylist. Success
consumes the binding. For multiple deposits under that same outer call,
separate complete paths with one empty `byte[]` element, in execution order.
Each path starts at the same outer transaction ID. Every deposit consumes
its own ID once. Changing the order or omitting a path rejects the group.
The queue stores at most 21 IDs in seven global values. The encoded path
argument must still fit a single AVM stack value. The signed
[forwarding test](tests/full_test.go.txt) checks one and four deposits,
incorrect and missing paths, rollback, replay, the app ID on the wire and
both denial cases.

## Replaying both windows on the separate applications

[run.sh](run.sh) defaults to `--apps`. It compiles the original pinned inputs,
checks all reference hashes and executes the public methods on signed AVM
14 groups. A discarded simulation discovers resources. The submitted group
declares the needed applications and boxes and pays for its budget.

| Window | Roots | Accepted | Rejected | Reattested | Matched event digests | State checks including configuration |
|---|---:|---:|---:|---:|---:|---:|
| v1 | 300 | 299 | 1 | 268 | 847 | 8,903 |
| v2 | 300 | 300 | 0 | 4 | 850 | 9,042 |

The [history test](tests/history_test.go.txt) preserves ordering, signed
user identities and calldata values subject to these explicit conversions.

- Each padded Ethereum user address has its own synthetic AVM authorization
  key in test genesis. The test maps the local contracts to created IDs.
  It recovers the historical signers from the original signatures, rewrites
  local references in receive and replacement messages, and obtains new
  signatures from two ordered test keys. The unchanged historical signatures
  are checked on the original payload by the [EVM reference](reference/main.go).
  This is an adapted cross-chain replay. There is no replay method in the
  six applications.
- The comparison reconstructs Ethereum log topics and data from raw ARC-28
  events, normalizes local identities, and checks ordered Keccak digests,
  return values, expected rejection and state after each root. On both
  versions, `create` selects Circle's Solidity conversion. The full message
  is authenticated before the mint recipient is narrowed to the low 20
  bytes and zero-extended to an AVM account. A signed benchmark, which is not in this repository,
  checks the raw transfer and both balances at v1 index 62 and both balances
  at the end of the window. For a native AVM destination, `createNative`
  keeps all 32 recipient bytes. The two-domain tests use that separate
  creation route. The choice is fixed for the life of the messenger.
- The external reference stand-in mints deposit funding and its burn fallback
  leaves the funds in the minter. Here the treasury funds each depositor
  from an initial supply of 2^128 and the minter burns the transferred amount.
  The harness checks the additional burn event and adjusts expected supply
  and minter balance by those known differences. Token approvals are signed
  separately by each depositor. These are integration tests, with no fee or
  performance comparison inferred from their groups.

## Two-domain integration

Run `./Apache-2.0/cctp/full.sh "$vm"` to exercise the cooperating
contracts on a fresh signed ledger without any historical input. The
[test](tests/full_test.go.txt) deploys two separate domains per version.
Each domain has its own token, transmitter, messenger and minter. The source
account approves a transfer. The messenger moves the tokens to the minter,
the minter burns them, and the transmitter logs the wire message. The test
compares every byte before using local secp256k1 test keys to attest to it.
For v2 the test fills the nonce, executed finality and fee as the attestation
service would. The destination requires two ordered signatures. The return
trip uses one signature and the plain deposit route.

The v1 and v2 suites passed 80 and 87 signed groups respectively, including
deployments, funding and reads. They check allowance and supply changes,
unauthorized minting, burn limits, v1 message replacement, v2 initialization,
denial, hooks, fee limits, expiry and both finality branches. Pausing the
destination minter makes a valid receive fail. The same message succeeds
after unpausing and fails on replay. The suite also checks two-step ownership
transfer. The groups reserve fee headroom and use explicit resources found
in discarded simulations. These counts do not measure minimum fees.

Both versions accept an attested handler with a nonzero high byte and
reject a zero ID or a nonrepresentable low 20-byte address. Separate v1
tests use two accounts with the same low 20 bytes and different keys.
They check both replacement paths, the complete replacement message,
the full token event, authorization and nonce preservation. Additional
signed groups check the forwarding path and the rescuer's authority. The rescue tests include an event-only transfer and
reject explicit false and malformed return data.

## How to reproduce

Use [Run the tests](../../README.md#run-the-tests) to prepare a private `TMPDIR`
and `vm` with libsodium built in the pinned node tree. The following commands
use Bash, Go 1.27, curl, jq, tar, xxd and Linux amd64 solc. Run from the
repository root. The fetch step reads public transaction lists. The replay
uses local files and requires no RPC account or chain signing key.

```bash
set -euo pipefail
app=Apache-2.0/cctp
mkdir "$TMPDIR/roots" "$TMPDIR/circle"
"$app/fetch.sh" "$TMPDIR/roots"
mkdir -p "$TMPDIR/src/puya-sol-HEAD"
curl -fsSL https://codeload.github.com/algorandfoundation/puya-sol/tar.gz/8285292d4197c786ec7d5c4c5635bb8f69b29cbc |
  tar -xz --strip-components=1 -C "$TMPDIR/src/puya-sol-HEAD"
unpack_cctp_source() {
  mkdir -p "$TMPDIR/circle/$3"
  curl -fsSL "https://codeload.github.com/$1/tar.gz/$2" |
    tar -xz --strip-components=1 -C "$TMPDIR/circle/$3"
}
unpack_cctp_source circlefin/evm-cctp-contracts 6e7513cdb2bee6bb0cddf331fe972600fc5017c9 .
unpack_cctp_source summa-tx/memview-sol 79a08cb25aac047d81c67c5422c9b55abfac8635 lib/memview-sol
unpack_cctp_source OpenZeppelin/openzeppelin-contracts 8e0296096449d9b1cd7c5631e917330635244c37 lib/openzeppelin-contracts
bin=https://binaries.soliditylang.org/linux-amd64
curl -fsSL "$bin/solc-linux-amd64-v0.7.6+commit.7338295f" -o "$TMPDIR/solc07"
curl -fsSL "$bin/solc-linux-amd64-v0.8.39+commit.ce47f2c8" -o "$TMPDIR/solc08"
chmod +x "$TMPDIR/solc07" "$TMPDIR/solc08"
"$app/run.sh" "$vm" "$TMPDIR/src/puya-sol-HEAD" "$TMPDIR/circle" \
  "$TMPDIR/solc07" "$TMPDIR/solc08" "$TMPDIR/roots"
```

[fetch.sh](fetch.sh) merges the first page of ascending Routescan Ethereum
mainnet transactions for each of the three target addresses. It excludes
creations, sorts by numeric block and transaction index, and retains the
first 300 roots. Internal calls are generated during execution. The
[history hashes](history.sha256) cover sender, target, original calldata,
hash, timestamp, block, position and status. Every root has zero value.
The reference cross-checks the 34 overlapping v1 records from the 53 tracked
calls. The other 19 are later. The original joint caches were untracked,
so this is a reconstruction from chain records. Keep the two verified
JSON files to replay offline if the explorer changes.

## Legacy regression only

Append `--legacy` to the same command to run the old [single-application
adapter](cctp.go) and [fixture tests](tests/ledger_test.go.txt).
The following numbers and limits refer exclusively to that adapter. They
do not characterize the six separate applications above.

Both **300-call histories matched** on AVM 14. The comparison covers the
MessageTransmitter, TokenMessenger and TokenMinter paths used in each window.
It uses one replay application per ledger with separate v1 and v2 state.
Only the creator can supply historical identities and seed synthetic balances.
This application is unsuitable for a live bridge.

### Results

| Ethereum window | Roots executed | Accepted | Reverted | Transactions with events | Ordered events | State checks |
|---|---:|---:|---:|---:|---:|---:|
| v1, blocks 16,730,027–17,356,053 | 300 | 299 | 1 | 299 | 847 | 8,879 |
| v2, blocks 21,819,745–21,982,086 | 300 | 300 | 0 | 300 | 850 | 9,014 |

There were zero skipped calls, mismatches or resource failures in either
window. Status was checked three ways using public receipt metadata, the
local Solidity execution and the signed ledger. The return bytes, failure
site, event digests and state checks compare the latter two executions.
Counts exclude setup, token funding, approvals and separate control runs.

**Why v1 has 299 event comparisons.** At block 17,123,958,
[transaction 87](https://etherscan.io/tx/0x7aa6d6a75b6494c452e2baf25908d06211f03010ee64d87ead4ac8f90a362e60)
used source domain 1, nonce 29.
[Transaction 88](https://etherscan.io/tx/0x778eae3a55de0408ad6eadac0f2f90ee29bd9dae74262b0d2abbf4689b3c179f)
tried to consume it again. The EVM reverted with `Nonce already used`
and TealGo rejected at the same guard. No block was committed for that
group. The post-rejection state checks passed. The pinned upstream
`cctp_joint_diff.py` compares events only on successful calls. This accounts
for the difference between the status count and event-bearing transactions.

| Root call | v1 calls | v2 calls | v1 peak units | v2 peak units |
|---|---:|---:|---:|---:|
| receiveMessage | 266 | 4 | 5,081 | 5,399 |
| depositForBurn | 8 | 270 | 779 | 837 |
| replaceDepositForBurn | 2 | 0 | 4,777 | — |
| sendMessage | 0 | 5 | — | 327 |
| Ownership, role, attester, routing and limit changes | 24 | 21 | 334 | 309 |

### Reference and scope

- [Pinned puya-sol inputs](inputs.sha256) come from
  [8285292](https://github.com/algorandfoundation/puya-sol/tree/8285292d4197c786ec7d5c4c5635bb8f69b29cbc/tests/chainwide-historical-diff).
  The v1 reference uses the three verified Solidity 0.7.6 sources and their
  constructor arguments. The two linked Message libraries use local addresses
  0x1001 and 0x1002. Solidity 0.7.6 preserves the original TypedMemView wrap.
- [Circle v2](circle.sha256) uses the [March 11 release](https://github.com/circlefin/evm-cctp-contracts/tree/6e7513cdb2bee6bb0cddf331fe972600fc5017c9)
  with its two pinned dependencies. Its seven-argument TokenMessenger
  initializer matches `joint_config_v2.json`. The October scenario release
  uses a roles tuple and minimum fee. [compile.sh](compile.sh) removes the
  two constructor initializer locks in scratch copies for direct deployment.
  The replay uses the minter factory `0xe7b84d8846c96bb83155da5537625c75e42d6e42`
  as constructor caller for all three v2 implementations. As a result,
  `Attestable(msg.sender)` enables that address before the two historical
  attesters are initialized. Both legs retain this third entry and use
  threshold two. This differs from proxy storage. No proxy upgrades run.
- Solidity targets Istanbul with optimization enabled at 200 runs.
  [Reference hashes](reference.sha256) pin the creation binaries and all
  six observation streams from go-ethereum v1.17.10. The reference runs
  constructor code at the configured home addresses, installs its returned
  runtime, then calls the contracts with the recorded sender, height and
  timestamp. The ABI check round-trips every selector and argument list
  with the compiled target ABI. No upstream scripts or prepared AVM
  binaries execute.
- The [application](cctp.go) accepts a 20-byte sender and target,
  block number and raw Solidity calldata. The zero target selects one-time
  setup. The real AVM caller is always the signed operator. Intra-protocol
  calls become local functions in the same atomic application call. This
  exercises nested state transitions without modeling separate app IDs,
  inner transaction limits or cross-app resource sharing. Origin equals
  sender. The denylist stays empty and the distinct-origin check is omitted.
- All historical signatures and addresses are unchanged. Keccak and
  secp256k1 recovery enforce the threshold, low s, strict signer order and
  enabled membership. V1 keys hash the packed uint32 source and uint64
  nonce. V2 stores a bytes32 nonce with zero reserved. V1 uses the low
  20 recipient bytes for minting while preserving the original signed bytes.
  V2 checks finality, fee bounds and expiration, including the two
  fee-bearing receives in the fixture.
- The pinned MIT StubERC20 runs under solc 0.8.39. Each deposit has a
  separate synthetic mint and approval. The transfer to TokenMinter updates
  balances and allowance. The stand-in's burn fallback leaves supply and
  the minter balance unchanged. V1 has 17 setup calls and v2 has 541,
  including one configuration per version. Denylist changes, pausing,
  arbitrary assets, hook deposits, rescue and other unused entry points
  are outside this replay.

### What the tests compare

Each successful call logs one Keccak digest per event over the emitting
address, topics in order and ABI data. The signed test compares every digest
including token events, followed by the ARC-4 wrapped EVM return bytes.
This keeps the logs within AVM limits. [State probes](reference/state.go)
read the Solidity views after every call, including failures. They check
owners, pending roles, attesters, limits, routes, touched token pairs,
nonces, supply, balances and allowances against named AVM boxes.
Missing numeric or address boxes represent zero. The counts measure repeated
observations of semantic fields. No raw EVM slot equality or address folding
is assumed.

For each version a separate ledger changes the local domain to 9 and
replays through the first signed receive. Another rejects a repeated signer
and an unauthorized mint. It unlinks the remote messenger so a valid receive
fails after recording the nonce. The nonce remains unused. Relinking permits
the same message to succeed once, then the duplicate fails. The signed
harness also varies the operator, fee, box references and opcode budget
individually before that successful retry.

As a sensitivity check, a scratch build changed the receive guard from
requiring an absent nonce box to accepting lengths up to 32 bytes. The
comparison caught the first false acceptance at v1 root index 38, the
second transaction in the race. A second download reproduced both history
hashes, and rebuilding the unmodified reference reproduced all six streams.

### AVM resources

The [ledger test](tests/ledger_test.go.txt) uses the pinned
`ConsensusFuture` profile, zero global and local schema, two extra pages
and 500,000,000 synthetic microAlgos of app funding. A discarded simulation
discovers box references and budget. Acceptance signs a fresh group with
explicit boxes and paid bare calls, without simulation overrides.

| Window | Peak cost | Peak box references | Extra quota calls | Peak fee in microAlgos |
|---|---:|---:|---:|---:|
| v1 | 5,081 | 15 | 7 | 8,000 |
| v2 | 5,399 | 17 | 7 | 8,000 |

Approval uses 4,367 bytes and clear uses 4, leaving 1,773 bytes in three
pages. The observed peaks apply to the historical roots. The compiler
cannot bound the signature loop for arbitrary input. There is no paired
size claim against a multi-application deployment. The compiler and harness
baseline is an earlier TealGo with go-algorand ea4fb39a870de590de6a06064944d6fdb0a04f05.
The measured programs have these SHA-256 digests.

```text
4d12d367a9c8216d148570082b5c57d583633a9ac6e54cdc4ac8377aa21a3f4f  approval.bin
8a133c004200bc9230b774659556549dd9cc3be4fcc2772ef1f91300719e43a1  clear.bin
```

## Terms

Circle's [Apache 2.0 text](LICENSE) and [notices](NOTICES)
accompany the translation. memview-sol offers MIT or Apache 2.0.
The [SafeMath](LICENSE.MIT), [OpenZeppelin](LICENSE.OZ)
and [stand-in](LICENSE.stub) MIT texts are included alongside them.

## Terms

The original is [evm-cctp-contracts](https://github.com/circlefin/evm-cctp-contracts/tree/6e7513cdb2bee6bb0cddf331fe972600fc5017c9) of Circle at `6e7513cdb2bee6bb0cddf331fe972600fc5017c9`, under the [Apache License 2.0](LICENSE). The [notices](NOTICES) of Circle go with it. It uses memview-sol, under the same license, and OpenZeppelin, under the [MIT License](LICENSE.OZ). [Token.go](Token.go) translates a stand-in of the Algorand Foundation under the [MIT License](LICENSE.stub). Each source says what it derives from.

The TealGo contributors wrote the tests, scripts and test contracts without the notice of an original. They are under the MIT License.

## Programs

| Contract | Options of the build | Program for AVM 14 |
|---|---|---|
| [MessageTransmitter](MessageTransmitter.go) | none | `0ae97fb8573d3270113cc8b9013175fd17cef6b447c3d10dbf96c517e4d3fe41` |
| [MessageTransmitterV2](MessageTransmitterV2.go) | none | `fa134a3cd7854cecd68f6888fe6cf13c0fa4cd0cc1da0a6d74ac4cfe46d2f6a8` |
| [TokenMessenger](TokenMessenger.go) | none | `be82cd2b92661915b59cc11d6e500eafa1a5d06bfd7472f733549ab91401b09a` |
| [TokenMessengerV2](TokenMessengerV2.go) | none | `bd08228ed22be39f364f815e614b92c09ad47692d31ea03aaec171a47324bb72` |
| [TokenMinter](TokenMinter.go) | none | `e7de894ef756c15102da339b393be8ac72eeaa9a8fd2e81883a6bc5760c8d487` |
| [TokenMinterV2](TokenMinterV2.go) | none | `3d3810a705c9038b9fad459fb5df901dab28c53f628870967cd1eaed32710ac5` |
| [Token for tests](Token.go) | none | `6232962c7841872cd28d1e7ea8e36c5178e56756c66434fdf979b722e95a0e18` |
| [Single-application adapter](cctp.go) | none | `e25edccccf5f460bc9786477cde7dddd9966160515f6e077e1c87e1fc41848b4` |

The digests are the SHA-256 of the approval programs, or of the program that signs. `./check.sh programs` builds the sources and compares them.
