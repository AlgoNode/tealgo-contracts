# ConditionalTokens

[TealGo source](conditional.go) · [Signed replay](tests/ledger_test.go.txt)

The AVM 14 application matched **33 of 33 preparations and 534 of 534 probes**
against the frozen EVM results. There were no skips or unexpected outcomes.
A second ledger accepted all 33 original Polygon inputs. That run restores
the oracle bytes changed by the fixture in 32 calls.

The same program exposes all 18 public functions and an additional chunked
payout entry for large vectors. The history never resolves a condition.
[Separate signed tests](tests/full_test.go.txt) exercise the token economy
on a fresh ledger. They use independent expected balances and events. They
are additional examples, outside the frozen EVM comparison.

## Trading and settlement

Run [full.sh](full.sh) with the pinned node. Its first 112 signed groups deploy the
[collateral token](../../Apache-2.0/cctp/Token.go), ConditionalTokens and a
[receiver app](fixtures/receiver.go). The test spends an allowance,
splits and merges complete and partial partitions, then splits a parent
position on another condition. A nested redemption pays in parent tokens.
A root redemption pays out collateral, rounding down per position before
adding. Repeated index sets cannot collect twice. Losing positions burn too.

The suite checks approval and revocation, unauthorized transfers, repeated
IDs, receiver acceptance and rejection for single and batch calls, and
rollback of both token and position state. Single and batch transfers to
the unused app ID 9029 and a transfer to the reserved address 1 check
that a recipient without code receives its balance without a hook.
It exercises both interface IDs,
oracle binding, repeat and zero reports, a 256-entry payout, bit 255 and
the boundary between inline and fragmented events. A 100-entry batch and a
21-way split, merge and redemption exercise large receipts. A discarded simulation
discovers box references. Each committed group has explicit resources and
pays for its own quota and inner calls. Test fee headroom is deliberate and
unsuitable for estimating payment requirements.

With the pinned Solidity inputs, [the comparison](fixtures/compare.go)
executes 106 calls from these groups in a fresh go-ethereum ledger. They
cover all 18 public ConditionalTokens methods and the collateral interactions.
All 106 statuses, including 18 rejections, matched. The comparison also checks
return values and the ordered fields of all 83 ConditionalTokens events. It
combines indexed and non-indexed fields, maps the three AVM app IDs to the
same numeric EVM addresses, joins the chunks of the 256-outcome report, and
reassembles large events before comparing every field. It uses
[local token and receiver peers](fixtures/Peers.sol). It does not
compare collateral logs, internal call traces or revert payloads.

## Results

Costs are the largest observed opcode units per signed group in the recorded
replay, including failures and budget purchases. The 80 extra checks are
counted separately.

| Method | Success | Expected rejection | Peak units |
|---|---:|---:|---:|
| prepareCondition | 33 | 0 | 136 |
| balanceOf | 3 | 1 | 83 |
| getCollectionId | 48 | 84 | 29,954 |
| getConditionId | 97 | 0 | 101 |
| getOutcomeSlotCount | 66 | 0 | 68 |
| getPositionId | 97 | 0 | 86 |
| isApprovedForAll | 6 | 0 | 72 |
| payoutDenominator | 66 | 0 | 62 |
| payoutNumerators | 0 | 66 | 75 |
| **Probes only** | **383** | **151** | **29,954** |

Each successful probe must return the exact ARC-4 encoding of the EVM value,
including all 256 bits. The replay checks every rejection against the failing
TealGo source operation. Of the 84 collection failures, 72 had an invalid parent
and 12 failed the EC addition input range check. One balance query used a zero
owner. All 66 numerator probes requested index 2 on absent or two-slot conditions.
The EVM returned empty revert data for these. The port checks the index explicitly.

The extra checks read both zero numerators of every prepared condition, exercise
the 256-slot limit, duplicate preparation, out-of-range counts and indices,
short arguments, incorrect box access, insufficient fee credit, a zero parent
and inverse points. A two-call group confirms that a later failure rolls back
a successful preparation. As a sensitivity check, temporarily changing the
index test from `<` to `<=` caused probe 201 (zero-based) to approve incorrectly.
The replay rejected that build.

## Translation

- Keep Solidity addresses as `byte[20]`, `bytes32` as `byte[32]` and counts,
  indices and position IDs as `uint256`. Method selectors and the
  `ConditionPreparation` event use the generated ARC-4 and ARC-28 signatures.
  The replay compares the four decoded EVM event fields in order. The event
  contains the Keccak-256 hash of the packed oracle, question and 32-byte count.
- For a signed wallet, use the low 20 bytes of Keccak-256 of the native
  sender key. The low uint64 address range is reserved for apps and zero.
  App calls use the authenticated caller ID when the sender is its escrow.
  A wallet cannot select an arbitrary EVM sender. Historical oracle bytes
  supplied to preparation stay unchanged and need a corresponding signing
  identity to resolve. Choose the mapped identity when creating new markets.
- The condition ID names a box. Before settlement it holds only an eight-byte
  big-endian length. Reporting checks the oracle, length and checked sum,
  then appends the 32-byte denominator and one 32-byte word per numerator.
  An individual ABI array holds up to 127 words. Use `reportPayoutChunks`
  with three consecutive arrays for up to 256, in one atomic application call.
- Large events can exceed the 1,024-byte log budget of a single application
  call. For instance, a resolution with 29 or more numerators cannot fit.
  The parent emits `EventFragments(uint16)` in place of each such event.
  Concatenate that many logs in order from its direct
  [fragment writers](events/part.go), skipping budget calls and
  other apps. Each writer is created and deleted in one inner call. The
  result is the complete ARC-28 record, including the selector. See
  `joinedEvents` in the [signed test](tests/full_test.go.txt).
  Read immutable payout words from box offset 40 or via the getter.
- Balance keys are `B || owner || id`, approvals `A || owner || operator`.
  Unset mappings read as zero. Collateral uses a zero-padded token app ID,
  ARC-4 `transferFrom` and `transfer` with native addresses and a checked
  boolean result. Fund box minimum balances before use. The storage and
  address mappings require a new deployment.
- For a recipient encoded as a padded app ID of 256 or more, include the
  ID in the available app references even when it has no deployed code.
  The contract checks existence with `AppParam` and calls the ARC-4
  receiver hook only for a deployed app. The hook must return the ERC-1155
  magic bytes. IDs 1–255 cannot designate accessible apps on this AVM.
  Sending to an unused or reserved ID can strand the balance because no
  current signer represents it. AVM also prohibits re-entry into an active
  app. A separate AVM test checks that withholding the app reference fails.
- A `balanceOfBatch` result fits at most 31 words in a single ARC-4 log.
  The unchanged method rejects oversized returns atomically. For a larger
  snapshot, split both input arrays at the same offsets, put consecutive
  calls in one group and concatenate the decoded arrays in order. The
  [signed test](tests/full_test.go.txt) checks 31 plus one with distinct
  balances in one group. Box references, argument sizes, group size and
  pooled budgets also bound the number of entries.
- Collection IDs use the Gnosis consecutive-coordinate search, modular square
  root with `bmodexp`, parent validation, BN254 G1 addition and compression.
  Each attempt buys budget as needed until a point is found or AVM resources
  run out. AVM 13 lacks `bmodexp`.
- `getCollectionId` is an ordinary method because `EnsureBudget` issues inner
  application calls paid by group fee credit. The replay supplied 50,000
  microAlgos for these calls, 1,000 for other methods and 2,000,000 to fund
  each test application. Successful collection probes used at most 34 inner
  calls. Longer searches can require more credit. No simulation budget override,
  free resources or external accounts were used.

## Reproduce

Build the pinned node as in [Run the tests](../../README.md#run-the-tests). From the
repository root, with the same private scratch directory and node checkout, run

```sh
mkdir -p "$TMPDIR/src/puya-sol-HEAD"
curl -fsSL https://codeload.github.com/algorandfoundation/puya-sol/tar.gz/8285292d4197c786ec7d5c4c5635bb8f69b29cbc |
  tar -xz --strip-components=1 -C "$TMPDIR/src/puya-sol-HEAD"
sol="$TMPDIR/src/puya-sol-HEAD"
./LGPL-3.0/conditional-tokens/run.sh "$vm" "$sol"
curl -fsSL 'https://binaries.soliditylang.org/linux-amd64/solc-linux-amd64-v0.5.10+commit.5a6ea5b1' -o "$TMPDIR/solc05"
chmod 700 "$TMPDIR/solc05"
./LGPL-3.0/conditional-tokens/full.sh "$vm" "$sol" "$TMPDIR/solc05"
```

The trading runner checks the source and solc hashes before compilation.
Running it with only `"$vm"` executes the AVM checks alone.

The [historical runner](run.sh) verifies the [input hashes](inputs.sha256),
builds the port, checks assembler output and source maps, then signs synthetic
groups for the pinned go-algorand simulator. Each successful group commits
before the next one. A failed group must leave the ledger unchanged. The two
runs use fresh ledgers and local signers for the creator and second sender.
The historical preparation calls use the oracle argument, independently of the sender.

1. `TestConditionalReplay` follows `calls.json` in order, then its final-state
   probe list. It compares with `evm_results.json`. In the upstream resolver
   `"C"` is the creator and numeric `0` is the registered sender. Numeric
   `10000` maps to a 20-byte content address beginning in `cd` with the index
   in its last four bytes. String `"10000"` from folded event arguments maps
   to zero. Preserving that distinction matters for both hashes and reverts.
2. `TestConditionalHistory` decodes the original `case.json` calldata and
   checks order by transaction hash, sender, method selector, arguments and
   historical status. It verifies the logs and stored lengths using independent
   Go Keccak calculations. The frozen EVM probe values belong to the first
   ledger only.

These comparisons use the [puya-sol case](https://github.com/algorandfoundation/puya-sol/tree/8285292d4197c786ec7d5c4c5635bb8f69b29cbc/tests/chainwide-historical-diff/cases/cd_pm_ctf)
for Polygon `0x4d97dcd97ec945f40cf65f87097ace5ea0476045`. The reference
is the saved EVM output. The runner does not execute upstream scripts or
compare against a newly built Solidity AVM binary. The original source reports
Solidity 0.5.10. The prepared source updates pragmas and inheritance, adds
unchecked blocks and selects ABI coder v1. The port follows the original.

| AVM 14 artifact | Bytes | SHA-256 |
|---|---:|---|
| Approval | 4,302 | `e3a72ee90461512e380b8ad7e725440af641b4f4c51b2690af6812c376ae80af` |
| Clear | 4 | `8a133c004200bc9230b774659556549dd9cc3be4fcc2772ef1f91300719e43a1` |

## Source and terms

The three translated declarations in the flattened source match
[Gnosis Conditional Tokens v1.0.3](https://github.com/gnosis/conditional-tokens-contracts/tree/eeefca66eb46c800a9aaab88db2064a99026fde5/contracts)
after normalizing line endings and the final newline. The port carries
[Gnosis's LGPL 3.0 text](LICENSE) and the [incorporated GPL 3.0](LICENSE.GPL).

## Terms

The original is [ConditionalTokens](https://github.com/gnosis/conditional-tokens-contracts/tree/eeefca66eb46c800a9aaab88db2064a99026fde5) of Gnosis at `eeefca66eb46c800a9aaab88db2064a99026fde5`. Its `package.json` says `LGPL-3.0`. No file says that later versions count too, so the files here have the identifier `LGPL-3.0-only`. The texts of the [LGPL](LICENSE) and of the [GPL](LICENSE.GPL) that it builds on are those of the original. The names of the authors are in each source.

The TealGo contributors wrote the tests, scripts and test contracts without the notice of an original. They are under the MIT License.

## Programs

| Contract | Options of the build | Program for AVM 14 |
|---|---|---|
| [ConditionalTokens](conditional.go) | none | `e3a72ee90461512e380b8ad7e725440af641b4f4c51b2690af6812c376ae80af` |
| [Fragment writer](events/part.go) | none | `09d92d0d478c12bf3a56ebb0dcd800990c615126cebef74da8be9cfdcbea1cfb` |

The digests are the SHA-256 of the approval programs, or of the program that signs. `./check.sh programs` builds the sources and compares them.
