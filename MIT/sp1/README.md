# SP1 Groth16 v6.1.0 on TealGo

[Consumer](consumer.go) · [Gateway](gateway.go) · [Verifier](verifier.go) · [Solidity reference](reference/main.go) · [Signed ledger test](tests/ledger_test.go.txt)

**All 28 submissions matched.** The 25 successful calls each executed
three inner verification calls plus 38 budget calls. All three rejections
rolled back both consumer writes. The consumer is synthetic. The 24
original inputs come from successful Ethereum calls to the SP1 gateway.

| Submission, zero-based | Calls | Solidity and TealGo outcome | Last app reached | Peak AVM units |
|---|---:|---|---|---:|
| 0–23, historical proofs | 24 | Accepted | Verifier copy | 28,313 |
| 24, change first public byte | 1 | ProofInvalid | Verifier copy | 28,292 |
| 25, selector ffffffff | 1 | RouteNotFound | Gateway | 209 |
| 26, remove last proof byte | 1 | ABI decoding rejected the short seal | Verifier | 327 |
| 27, retry original proof | 1 | Accepted | Verifier copy | 28,313 |

The [campaign](https://github.com/algorandfoundation/puya-sol/blob/8285292d4197c786ec7d5c4c5635bb8f69b29cbc/tests/chainwide-historical-diff/sp1_three_contracts.py)
selects all 24 `verifyProof(bytes32,bytes,bytes)` calls in
`cases/zk_sp1_groth16_joint/case.json`, in file order. The other eight
transactions in that file are administrative history. The campaign
registers only the v6.1.0 verifier, wraps the proofs in ProofApplication
and derives the last four submissions from the final historical input.
The program key is
`002c10fb355fe689756abf0e417546cf7232bec459b27012bcbd5d2284671d2a`.
The verifier selector is `4388a21c`.

## Read-only calls

The gateway accepts exactly one ARC-4 return log from `VERIFIER_HASH` and
no direct logs from `verifyProof`. Paired tests, which are not in this
repository, check rejection of an event on either path. A separate observer increments
a counter without logging. The EVM rejects that write through the gateway.
The AVM cannot enforce a static call on arbitrary code. It permits the write.
Registration therefore requires trust in the verifier and its update policy.

## Inherited methods

The v6.1.0 verifier exposes the complete Groth16 interface. TealGo
requires distinct wire names, so the fixed-array overload of
`verifyProof(uint256[8],uint256[5])` is published as `verifyRaw`. The
SP1 entry retains the name `verifyProof`. The consumer exposes its
`gateway` and `programVKey` getters alongside `submitProof`, `state` and
`routeStatus`.

The [additional campaign](inherited.sha256) compares **102 direct calls**
against the same solc/geth verifier. Each of the 24 historical proofs is
verified raw, compressed and verified in compressed form. The ledger
checks each 128-byte compressed return against Solidity. The remaining
30 calls cover infinity in individual points and all three together,
invalid coordinates, sign and hint changes, field limits in all five
input positions and a changed public input. The AVM computes the roots
and inverses with `bmodexp`. It validates both components of the twist
point before pairing.

| Direct call | Accepted | Rejected | Peak units on success | Test fee, microAlgos |
|---|---:|---:|---:|---:|
| `verifyRaw` | 24 | 9 | 27,932 | 41,000 |
| `compressProof` | 28 | 3 | 20,758 | 32,000 |
| `verifyCompressedProof` | 24 | 14 | 45,560 | 66,000 |

## Reproduce

Prepare a private `TMPDIR` and the pinned go-algorand tree with libsodium
as in [Run the tests](../../README.md#run-the-tests). From the repository root, use
Go 1.27, Bash, jq, xxd and the Linux amd64 Solidity compiler.

```sh
mkdir -p "$TMPDIR/src/puya-sol-HEAD"
curl -fsSL https://codeload.github.com/algorandfoundation/puya-sol/tar.gz/8285292d4197c786ec7d5c4c5635bb8f69b29cbc |
  tar -xz --strip-components=1 -C "$TMPDIR/src/puya-sol-HEAD"
curl -fsSL 'https://binaries.soliditylang.org/linux-amd64/solc-linux-amd64-v0.8.20+commit.a1b79de6' -o "$TMPDIR/solc20"
chmod +x "$TMPDIR/solc20"
./MIT/sp1/run.sh "$vm" "$TMPDIR/src/puya-sol-HEAD" "$TMPDIR/solc20"
```

[run.sh](run.sh) checks [input hashes](inputs.sha256), builds the three
Solidity programs from source and checks [creation bytecode and observation
hashes](reference.sha256) and the [direct-call digest](inherited.sha256).
It runs independent local geth and signed AVM
ledgers. Only the fixture inputs and constructor parameters enter the
TealGo apps. The comparison reads reference observations in the test
process. No upstream scripts, fallback stubs or prerecorded proof decisions
execute. Temporary build and replay files are removed on exit.

## Sources and mapping

- The [verified source trees](https://github.com/algorandfoundation/puya-sol/tree/8285292d4197c786ec7d5c4c5635bb8f69b29cbc/tests/chainwide-historical-diff/cases/zk_sp1_groth16_joint)
  identify gateway `0x397a5f7f3dbd538f23de225b51f532c34448da9b` and verifier
  `0xb69f2584cbcff99a58c4e7002e8b89af54a6f4e2` in `deps/dep_b69f2584`.
  Each primary source matches its prepared copy byte for byte. Against
  [Succinct v6.1.0](https://github.com/succinctlabs/sp1-contracts/tree/2ac5ecbbe473421a963d67e55f182e9a36576f7c/contracts/src)
  the only source difference in these SP1 files is the Groth16 template's
  pragma, relaxed from `0.8.20` to `^0.8.20`. Ownable and Context match
  [OpenZeppelin dbb6104](https://github.com/OpenZeppelin/openzeppelin-contracts/tree/dbb6104ce834628e473d2173bbc9d47f81a9eec3).
- [compile.sh](compile.sh) uses solc 0.8.20 standard JSON with the verified
  remappings, optimizer off, default Shanghai target. The consumer uses
  `fixtures/ProofApplication.sol` as `Main.sol`. The reference executes
  on go-ethereum v1.17.10 with the campaign creator address
  `0x19e7e376e7c213b7e7e7e46cc70a5dd086daff2a` and deployment nonces
  0, 1 and 3. The native operator is synthetic genesis account 0.
- The gateway asks the verifier for its full 32-byte hash during registration.
  It keys the route box by the first four bytes. Its nine-byte value is
  the native uint64 app ID and ARC-4 frozen flag. The test checks the
  registered EVM address before mapping it to the native ID for route
  events, getter results and the box. The consumer calls the gateway on
  every submission and route query.

| Role | Local EVM deployment | AVM ID in this run | Global uint / byte slots | Approval + clear bytes |
|---|---|---:|---:|---:|
| Verifier | `0xae519fc2ba8e6ffe6473195c092bf1bae986ff90` | 1001 | 0 / 0 | 2,655 + 4 |
| Gateway | `0x73b647cba2fe75ba05b8e12ef8f8d6327d6367bf` | 1003 | 0 / 1 | 663 + 4 |
| Consumer | `0x08425d9df219f93d5763c3e85204cb5b4ce33aaa` | 1007 | 1 / 3 | 442 + 4 |

The ledger reads IDs from deployment results. The verifier uses two
pages. The other apps use one page each. Every app receives 1,000,000
synthetic microAlgos and uses no local state. The test uses AVM 14
under ConsensusFuture at go-algorand
`ea4fb39a870de590de6a06064944d6fdb0a04f05`.

## Proof checks and rollback

The consumer increments a uint256 counter and writes the SHA-256 digest
before calling the gateway. The test checks both writes in the execution
trace and queries the committed state and route after each submission.
Successful calls return the full digest. The verifier masks the digest to
253 bits for the public inputs. It checks the selector, exit code, recursion
key root and scalar bounds. It combines the five public inputs with the
verification key using BN254 multiscalar multiplication and addition, swaps
the two component words of each G2 coordinate from Ethereum to AVM order,
then checks four pairings. A [separate test](reference/main_test.go)
compares the six field and compression constants and every verification
key coordinate to Solidity. This includes the point multiplied by the
zero exit code.

The EVM trace checks the gateway and verifier calls and the verifier's
self-call. The AVM prohibits re-entry. The verifier reads its own
approval and clear programs from the ledger and creates a temporary
application with the same bytecode. Its `DeleteApplication` entry runs
`verifyRaw` with the eight proof words and five public inputs. The signed
trace checks the program identity and arguments, the caller and the
deletion. The temporary ID differs from the original ID. The pure proof
calculation reads no application identity or storage.

Solidity reverts carry the expected custom error or empty ABI rejection.
The harness checks the corresponding AVM assertion, or the native pairing
opcode's invalid-point failure for malformed uncompressed coordinates.
The two platforms have different error encodings.

A successful submission pays **42,000 microAlgos** on the outer call.
It names two foreign apps and one gateway box. Three inner calls and 38
temporary budget calls use pooled fees. The verifier's
`EnsureBudget(27500, GroupCredit)` creates and deletes the budget apps
on the signed ledger. The test checks their transaction types and verifies
that none remain. It uses standard ledger fee, resource and budget checks.

Three additional submissions cover invalid exit code, wrong recursion
root and the frozen route. They are excluded from the 28. Other controls
cover duplicate registration, ownership changes and their events, a missing
route and a second freeze, direct verifier guards, a missing route box
and a fee one microAlgo short.

This fixture targets Groth16 v6.1.0. Other releases and PLONK use separate
verifiers. The original source files declare MIT. The [MIT text](LICENSE) and
[OpenZeppelin license](LICENSE.OZ) accompany the translations.

## Terms

The originals are [sp1-contracts](https://github.com/succinctlabs/sp1-contracts/tree/2ac5ecbbe473421a963d67e55f182e9a36576f7c) of Succinct Labs at `2ac5ecbbe473421a963d67e55f182e9a36576f7c`, with the Groth16 verifier of Remco Bloemen, Ownable of [OpenZeppelin](LICENSE.OZ) and a test contract of the Algorand Foundation. All are under the [MIT License](LICENSE).

The TealGo contributors wrote the tests, scripts and test contracts without the notice of an original. They are under the MIT License.

## Programs

| Contract | Options of the build | Program for AVM 14 |
|---|---|---|
| [Verifier](verifier.go) | none | `9859ec5b81bb223a7367797b8ce42551146939fbac04c824cdfa1892fa806737` |
| [Gateway](gateway.go) | none | `88fd3fe2c6e36db4a5ef0990b23342f2ecb47b63015170858ca034c1ac576d71` |
| [Consumer](consumer.go) | none | `578d50222a805cac28f7a4f07407d0b35ebdd8c2620ca23f3e6f1741546dd8a4` |

The digests are the SHA-256 of the approval programs, or of the program that signs. `./check.sh programs` builds the sources and compares them.
