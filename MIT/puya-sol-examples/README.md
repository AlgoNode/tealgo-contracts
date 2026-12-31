# Solidity examples in TealGo

These ten programs translate [Counter.sol](https://github.com/algorandfoundation/puya-sol/blob/8285292d4197c786ec7d5c4c5635bb8f69b29cbc/examples/counter/Counter.sol)
and all five Solidity snippets from the [AVM library guide](https://github.com/algorandfoundation/puya-sol/blob/8285292d4197c786ec7d5c4c5635bb8f69b29cbc/docs/src/content/docs/reference/avm-library.md).
Tally comes from the page on [calling and testing](https://github.com/algorandfoundation/puya-sol/blob/8285292d4197c786ec7d5c4c5635bb8f69b29cbc/docs/src/content/docs/getting-started/calling-and-testing.md)
and the three signature programs from the page on [logic signatures](https://github.com/algorandfoundation/puya-sol/blob/8285292d4197c786ec7d5c4c5635bb8f69b29cbc/docs/src/content/docs/reference/logic-signatures.md).
These are all complete contracts of the example directory and the documentation at that revision.
The compiler itself is under the GPL. Its examples and the snippets carry their own MIT line.
Each source records its origin. See the [MIT license](LICENSE).
Build from the repository root with a new output directory.

```sh
mkdir -p out
tealgo build -o out/counter -avm 13 MIT/puya-sol-examples/counter.go
```

[Counter](counter.go) follows the upstream example's two-stage start.
Create by bare NoOp, then have the creator call `__postInit(uint256)void` with 5.
Another caller can invoke `increment(uint256)uint256` with 2. The logs carry
`Incremented(address,uint256)` for that caller and 7, followed by the ABI result 7.
The two getters return 7 and the original creator. Repeated initialization,
initialization by anyone else, early reads and uint256 overflow fail. The tests
verify the stored value after the failed increment by reading the count again.

| Source | Behavior checked | Groups per target | Approval bytes v13 / v14 | Peak group units v13 / v14 |
|---|---|---:|---:|---:|
| [Counter](counter.go) | Initialization, owner, event, result and rollback | 11 | 227 / 227 | 73 / 70 |
| [Admin](admin.go) | Creator-only increment, rejected stranger, getter | 6 | 125 / 125 | 41 / 45 |
| [Issuer](issuer.go) | One asset, creator checks, opt-in and transfer with a pooled fee | 10 | 354 / 354 | 110 / 116 |
| [BitMath](bitmath.go) | Most and least significant bits of a 256-bit value and zero failures | 7 | 183 / 183 | 71 / 59 |
| [Staged](staged.go) | Earlier group member's slot 11, rejected self-read | 5 | 115 / 115 | 64 / 72 |
| [Wire](wire.go) | ARC-4 tuple round trip, short input | 5 | 126 / 126 | 68 / 68 |
| [Tally](tally.go) | Sum and getter with the numbers of the page, overflow, short argument | 13 | 144 / 144 | 66 / 59 |
| [LowFeeOnly](lowfee.go) | Signature: fee limit on two transaction types, and that a holder can close the account | 4 | 8 / 8 | 4 / 4 |
| [HashLock](hashlock.go) | Signature: preimage, malformed and missing arguments, close, rekey, other type | 12 | 72 / 72 | 61 / 35 |
| [CallOneApp](callone.go) | Signature: fee, rekey, other application, other action, other type | 8 | 44 / 47 | 22 / 22 |

The seven applications also refuse a payment right before a call. Each clear
program is four bytes. A signature program has none. To reproduce,
follow [Run the tests](../../README.md#run-the-tests) and run
`MIT/puya-sol-examples/run.sh "$vm"`. The [Go tests](tests/ledger_test.go.txt) use disposable
ledgers, synthetic accounts and no external network.

### Comparison with puya-sol

The original sources, compiled by [puya-sol](https://github.com/algorandfoundation/puya-sol/tree/8285292d4197c786ec7d5c4c5635bb8f69b29cbc)
at the same revision, run the same groups on a second ledger. The outcome, the failing
transaction of the group, logs with return values and events, messages of `require`, inner transactions,
created assets, balances of all accounts and the decoded state variables are equal
after every group, apart from the differences below. Half of the runs use AVM 13
with consensus v43, the others AVM 14 with the future protocol. The programs of
puya-sol are for AVM 13 in both.

The groups are random with a fixed seed: one to four calls, limits of each type, missing,
short and long arguments, other actions, unknown selectors, payments between the
calls, calls through another application and too small fees. The signature programs
also decide 4,000 transactions each without a ledger, where a last round after
60,000,000 is possible.

| Contract | Groups, approved | Bytes of puya-sol | TealGo v13 / v14 | Highest cost of a call, puya-sol | TealGo v13 / v14 |
|---|---:|---:|---:|---:|---:|
| Counter | 552, 164 | 427 | 227 / 227 | 147 | 73 / 70 |
| Admin | 510, 246 | 321 | 125 / 125 | 98 | 60 / 64 |
| Issuer | 540, 116 | 550 | 354 / 354 | 135 | 119 / 125 |
| BitMath | 510, 272 | 199 | 183 / 183 | 156 | 112 / 100 |
| Staged | 516, 158 | 110 | 115 / 115 | 80 | 64 / 68 |
| Wire | 510, 351 | 133 | 126 / 126 | 129 | 105 / 105 |
| Tally | 510, 231 | 240 | 144 / 144 | 168 | 107 / 100 |
| LowFeeOnly | 403, 259 | 8 | 8 / 8 | 4 | 4 / 4 |
| HashLock | 403, 103 / 96 | 122 | 72 / 72 | 64 | 61 / 35 |
| CallOneApp | 402, 166 | 98 | 44 / 47 | 24 | 22 / 22 |

[figures.txt](puyasol/figures.txt) has the sums of the costs, and the instructions
that never ran and the assertions that never failed in each program. What is left there cannot fail
in these contracts, or is tested below. An application of
puya-sol has a clear program of four bytes as well.

One difference was ours and is corrected. A function that is not payable refuses
value in Solidity. puya-sol takes a payment to the application right before the
call as `msg.value` and refuses it. The examples kept the money. They now call
[nonpayable.Check](nonpayable/nonpayable.go). `__postInit` accepts a
payment in both, although a Solidity constructor would refuse it. puya-sol
documents this, because the payment funds the boxes.

These differences remain:

- **Storage.** puya-sol keeps the variables as 32-byte words in the order of
  Solidity in one box, named by 32 zero bytes. Its Counter also has the flag
  `__ctor_pending` in global state. The examples keep `count`, `owner`, `calls`,
  `asset` and `total` in global state. A call of the original must name the
  box, and the application must hold the minimum balance for it. The four
  examples with variables need neither.
- **Calling application.** `msg.sender` of the original is 24 zero bytes and the
  number of the calling application. Counter here has its account. The
  `Incremented` event differs in this field. Admin and Issuer use the account in both.
- **Narrow integers.** The original declares `roundTrip(uint64,address)(uint16,address)`
  and refuses values over 65,535. Wire here takes a `uint16`, so the selector differs.
- **Failed calls.** The original logs `Error(string)` before a failed `require` with a message. Only a simulation
  shows it. Here the message is in the source map.
- **Address.** Each signature program has its own address, since that is the hash of the program.

To repeat it, build puya-sol, solc and the Puya backend from their pinned sources
in a directory outside this repository. It needs GCC 13.3, `uv` and 3 GB, no root,
and 68 CPU minutes. There are no releases of puya-sol. The three programs are GPL or AGPL
test tools and nothing of them is copied here. The compiled contracts are not
either: [programs.sha256](puyasol/programs.sha256) pins their digests and those of the sources.

```sh
MIT/puya-sol-examples/puyasol/build.sh "$TMPDIR/puyasol"
MIT/puya-sol-examples/puyasol/run.sh "$vm" "$TMPDIR/puyasol"
```

The second script then repeats the comparison with [68 broken copies](puyasol/faults.sh) of the
examples: a dropped check, a wrong field, another amount. The comparison reports each of them
on both versions and passes the unchanged copy. Without the build
the comparison says that it is skipped.

### Scope

The examples use the default ARC-4 profile. Counter, Admin, Issuer and Tally store values
in TealGo global state instead of the Solidity compiler's box layout. Use the
generated schema. Funding for boxes in the original deployment script is unnecessary
for Counter. Issuer still needs asset reserves and a pooled fee. The examples use
native sender addresses and test ordinary account callers. BitMath exposes two
internal library functions as readonly methods so clients can exercise them.
The two signature programs that leave a field unchecked say so in their
directive: LowFeeOnly lets whoever holds it take over or empty the account, and
HashLock does not limit the fee. The ledger is too young to reject a
CallOneApp transaction for its last round. Only the evaluations without a ledger do.
Staged can read an earlier application's slot, so a caller needing a trusted
producer must check its app ID. No example is a drop-in upgrade for a live
Solidity application. The ledger tests use expected values written by hand, and
the [comparison](#comparison-with-puya-sol) the programs of puya-sol. Both are
finite sets of calls. Applications built with other options of puya-sol, such as
its EVM profile, were not compared.

The TealGo contributors wrote the tests, scripts and test contracts without the notice of an original. They are under the MIT License.

### Programs

| Contract | Options of the build | Program for AVM 14 |
|---|---|---|
| [Counter](counter.go) | none | `525dff4db9fde8d955003f598801f9a140233c0622df5f7fde9dec467ac04ddb` |
| [Admin](admin.go) | none | `3717471a562dfad10949dfc330074d4ac7d5ad8990a357e84d6c979dd83e6ff8` |
| [Issuer](issuer.go) | none | `35c4ad8bd0b48ef1c45b1a588a5b89e756a78c006da5d4974aa95d1c7b2e6a0a` |
| [BitMath](bitmath.go) | none | `3458c697a83abac196c93fb56a159ca84ae755e521d8f6d32af0eb508927db52` |
| [Staged](staged.go) | none | `4d32870c792cb0138fa119a4ce3b95bba6b6674c68f8931f51d862f12d5e14b0` |
| [Wire](wire.go) | none | `ce14be4971738ed51b9ed2aeb10c4e6545541b1d3a8813d9b02a2aea90c9963e` |
| [Tally](tally.go) | none | `bf3f51e23f90d4c48d2da22eada55e5869d36ccdb00bd1f140d5ea7a2516ebcb` |
| [LowFeeOnly](lowfee.go) | none | `fbdccd0499668a9bfdae25f629bf9aa733f186cff88935b5bd2a7cc304a0a711` |
| [HashLock](hashlock.go) | none | `cd33c601af4b811852ea77de47b503ded662c9d7bd1a18c6b037604c219a2fdd` |
| [CallOneApp](callone.go) | none | `4bed7781fdee0018dabfb423fc1ccc05c8eeaaaa4b01e9f189cc952b66e61946` |

The digests are the SHA-256 of the approval programs, or of the program that signs. `./check.sh programs` builds the sources and compares them.
