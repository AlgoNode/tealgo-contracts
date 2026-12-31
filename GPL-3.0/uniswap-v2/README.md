# Uniswap V2 on TealGo

[Factory](factory.go) · [Pair](pair.go) · [LP accounting](erc20/token.go) · [Router01](router01.go) · [Run the tests](run.sh)

The port deploys independent AVM 14 applications. Factory creates each Pair
with the embedded Pair program, initializes its sorted token IDs and records
the new application ID in its registry and enumeration. Router01 calls the
registry, tokens and pairs via inner transactions. Each application uses the
authenticated caller and the ledger clock. None of these applications accepts a replay
operator, historical timestamp or fabricated transfer as authorization.

| Contract | Public methods excluding creation | Approval bytes | Clear bytes |
|---|---:|---:|---:|
| Factory including the embedded child program | 8 | 3,665 | 4 |
| Pair including the LP token | 29 | 3,096 | 4 |
| Router01 | 21 | 3,653 | 4 |

An interface test, which is not in this repository, checks the ARC-4
signatures and the embedded child. Each application fits two program pages.
The figures use the default optimizer and exclude external token applications.

## Solidity behavior and explicit extensions

- **Deployment.** Like the [original Pair](https://github.com/Uniswap/v2-core/blob/6a9e7c97860676e0992f22a49665760444c1cdf5/contracts/UniswapV2Pair.sol#L61-L70),
  a Pair may be deployed by a wallet or an application. `factoryAddress()`
  returns the creator account in either case. The existing `factory()uint64`
  returns the factory application ID, zero for wallet deployment. Before
  initialization both token IDs are zero. Only the creator can initialize
  the Pair, including another call to replace the token IDs. Minting and
  burning require a factory that can answer `feeTo()`. A wallet cannot do so.
- **Permits.** The original `permit` and both `WithPermit` removal paths
  require secp256k1 and `v = 27` or `28`. The recovered address must equal
  the owner with 12 zero prefix bytes. For Ed25519 accounts, call
  `permitNative`, `removeLiquidityWithNativePermit` or
  `removeLiquidityETHWithNativePermit`. These extensions omit `v` and
  reject owners in the zero-padded Ethereum namespace. Pass the two halves
  of the signature over ASCII `TealGoPermit` followed by the permit digest
  as `r` and `s`. Both kinds of permits use the same nonce and allowance
  accounting. Callers that previously supplied `v = 0` must select the
  corresponding native method explicitly.

## AVM differences

- **Identity and calls.** Token, pair, factory and router IDs are `uint64`.
  Owners, spenders and recipients are Algorand addresses, including the
  application account for a contract. ERC-20 methods take `uint256` amounts.
  The transfer helpers call the bool-returning ARC-4 selector. They accept
  a successful call without an ARC-4 result, including one that logs an event.
  A result with the ARC-4 return prefix must encode true. A distinct selector
  ending in `void` would need an adapter. Router01 requires a typed true
  result when forwarding newly deposited wrapped currency.
- **Pool.** Each Pair implements LP allowances, minimum liquidity, transfers,
  mint, burn, swaps, skim, sync and the protocol fee switch. It locks around
  external calls, checks balances after payment and enforces the fee-adjusted
  invariant. Reserves have a 112-bit bound and use `uint128` on the wire.
  Timestamps wrap at 32 bits and UQ112x112 accumulators at 256 bits. The
  contracts emit ARC-28 events with native IDs and addresses.
- **Permit domain.** The domain uses the genesis hash as the chain ID and the
  zero-padded application ID as the verifying contract. Owner and spender
  each occupy a full 32-byte word in the signed data. A signature for an Ethereum
  mainnet pair cannot authorize this application.
- **Routing.** Both liquidity paths, both permit removals, six swap variants
  and all quote functions are public. The external `getAmountIn` reproduces
  Router01's call to the forward formula in the pinned source. Inverse routes
  use the library's round-up formula. Router01 applies Solidity's two-token
  minimum and iterates the supplied path. A single AVM return log fits up to
  31 amounts. The group resource and inner-call limits can
  reduce the executable path length.
- **Native currency.** ETH methods use microAlgos. Payable methods require
  an immediately preceding `pay` from the caller to the router, with no
  close or rekey. The [wrapped token](weth.go) mints on deposit,
  burns on withdrawal and returns the underlying payment. Router01 wraps
  only the amount used and refunds excess. An ordinary Algorand payment
  cannot invoke Solidity's `receive()` guard. Unsolicited payments to the
  router are possible and do not count as input to any later call.
- **Flash swaps.** For nonempty data the caller lists the recipient app in
  the pair transaction's foreign applications. Pair checks its derived
  address and calls `uniswapV2Call(address,uint256,uint256,byte[])void` with
  the unmodified payload. The [borrower](flash_receiver.go) checks
  the lender, initiator and payload before paying the pair. AVM application
  call depth and re-entry limits apply.
- **Funding.** Factory needs funding for app creation and its boxes. It pays
  200,000 microAlgos to seed each child account and its initial LP boxes.
  Creation is permissionless and can exhaust this subsidy. Additional LP,
  allowance and nonce boxes need funding. This is a translation and test
  suite, with no production funding or abuse-prevention policy.

## Signed tests

The [native lifecycle](tests/contracts_test.go.txt) uses two ALGO-backed
tokens. It tests direct deployment, creator-only reinitialization,
rejection of Ed25519 permits on all three original entry points,
authorization, fee-on liquidity, fee shutdown, LP allowance
consumption, signed permits and replay rejection, native payments, refunds,
withdrawals, exact-input and exact-output swaps, skim and sync. It also checks
a successful flash callback and rollback after underpayment. Separate mock
responses exercise missing, event-only, false and malformed token results.

### Historical regression

The figures below describe the frozen stand-in regression. Its inputs
and expected hashes remain available for reproducing the earlier results.

The [history test](tests/history_test.go.txt) sent **1,117 main calls
and six flash calls** to the same Factory, Pair and Router01 programs.
It checked the outcome and return values, decoded the complete ordered ARC-28
events and inspected touched globals and boxes. Each historical wallet has
a distinct synthetic signing key. Apps receive native IDs as they are created.
A disposable simulation discovers resources. The acceptance run signs a fresh
group with explicit references, paid fees and ten additional `feeTo` queries
for resource sharing and budget. It uses no simulation overrides. Padding and
fee allowances are deliberately generous and unsuitable for cost comparisons.

The [historical input adapter](reference/input.go) uses the upstream token
stand-ins, converts ETH methods to wrapped-token methods and replaces
successful historical permits with separate approvals. The AVM
[fixture token](history_token.go) matches the Solidity stand-in's
shortfall minting and relaxed allowances. It is unsafe for other use.
The full LP token still enforces allowances. Integrator payments become
preceding signed transfers. The flash borrower makes the actual repayment
through an inner transfer. The two clocks advance independently. Deadlines
retain their original slack, and the test checks the timestamp and both
cumulative prices against a separate integer model for each clock.

| Main fixture | Calls | Success | Revert | Successful calls committed | Events compared |
|---|---:|---:|---:|---:|---:|
| Factory | 47 | 47 | 0 | 45 | 9 |
| Pair including LP token | 606 | 565 | 41 | 523 | 516 |
| Router01 | 464 | 355 | 109 | 343 | 2,330 |
| **Total** | **1,117** | **967** | **150** | **911** | **2,855** |

The 56 remaining successes were evaluated on both sides and discarded. Those
roots failed historically or were inside a failed transaction frame. Replaying a
call in isolation with stand-ins can succeed in that situation. Its effects must
not reach the next call. The replay follows this rule even for read-only calls.
The 13 successful permit replacements added 13 setup approvals and 13 events
outside the table. The runner compared 4,666 storage values after committed
groups, including setup.

The pair inventory includes all 82 pairs through block 10,091,969. The final
root occurs at transaction position 34. Pair 82,
`0x7a0dc9150178816752c19c6c31b4254e752ac7e4`, was created at position 36
of that block. Both ledgers ended with **81 pairs**. No pair was preloaded.

Of 150 rejections, 125 matched the Solidity reason to the TealGo assertion
at the failed program counter. These include 12 expired deadlines, 49 output
slippage failures, 8 excessive inputs, 23 liquidity minimum failures and 9
invariant failures. Another 22 matched Solidity subtraction underflow to a
failed AVM byte subtraction. Two missing pairs and one empty call had no EVM
reason text. The tests check the corresponding source sites separately.

The flash fixture comprises liquidity provision, a router swap, sync, token0,
getReserves and a flash swap. The last four also matched the historical status
and return bytes in `fixture_flash/expect.json`. All six together matched
20 ordered events and 31 storage values on a fresh pair. Together with the
13 setup events, the main run checked 2,868 ordered events.

## Legacy regression

The older [single-application adapter](uniswap.go) and its
[tests](tests/ledger_test.go.txt) remain a separate regression. Only this
adapter allows a creator to supply a sender, timestamp, calldata and simulated
transfers. It cannot custody real tokens. Its sizes, fees and opcode counts
do not describe the three applications above. The runner labels it separately
and excludes it from metric export.

## Reproduce

Follow [Run the tests](../../README.md#run-the-tests) to prepare the private scratch
directory and build libsodium in the pinned node tree. With Go 1.27, jq, xxd
and the Linux amd64 Solidity compiler, run from the repository root

```sh
mkdir -p "$TMPDIR/src/puya-sol-HEAD"
curl -fsSL https://codeload.github.com/algorandfoundation/puya-sol/tar.gz/8285292d4197c786ec7d5c4c5635bb8f69b29cbc |
  tar -xz --strip-components=1 -C "$TMPDIR/src/puya-sol-HEAD"
curl -fsSL 'https://binaries.soliditylang.org/linux-amd64/solc-linux-amd64-v0.8.39+commit.ce47f2c8' -o "$TMPDIR/solc"
chmod +x "$TMPDIR/solc"
./GPL-3.0/uniswap-v2/run.sh "$vm" "$TMPDIR/src/puya-sol-HEAD" "$TMPDIR/solc"
```

The [runner](run.sh) verifies the compiler digest and [inputs](inputs.sha256)
from [puya-sol at 8285292](https://github.com/algorandfoundation/puya-sol/tree/8285292d4197c786ec7d5c4c5635bb8f69b29cbc/tests/chainwide-historical-diff).
The pinned PORT.json describes the Solidity 0.8 changes. solc targets Istanbul
with 999,999 optimizer runs for Uniswap and 200 for the stand-ins. The reference
runs these contracts in go-ethereum v1.17.10 and checks the [creation bytecode
and replay hashes](reference.sha256). It does not execute upstream scripts.
The comparison covers the rebuilt EVM reference and TealGo, with no puya-sol
AVM binary in either leg. The test deletes temporary records on exit.

## Terms

The translated Uniswap code retains the [GPL 3.0 text](LICENSE)
from [V2 core](https://github.com/Uniswap/v2-core/blob/6a9e7c97860676e0992f22a49665760444c1cdf5/LICENSE)
and [V2 periphery](https://github.com/Uniswap/v2-periphery/blob/ed24991304291297c3b4a52818d02f46a17aa9a2/LICENSE).
The stand-ins carry Algorand Foundation's [MIT terms](LICENSE.MIT).

The `package.json` of both says `GPL-3.0-or-later`, so later versions count too. `history_token.go` joins both terms, as its first line says. Authors: Uniswap for the exchange, the Algorand Foundation for the stand-ins.

The TealGo contributors wrote the tests, scripts and test contracts without the notice of an original. They are under the MIT License.

## Programs

| Contract | Options of the build | Program for AVM 14 |
|---|---|---|
| [Factory](factory.go) | none | `0fbcef5ebabd5283f0b8e09f3902ebb2399b9208d131209024954588950ba9ca` |
| [Pair](pair.go) | none | `941adb89f34579cd3cbb1d6207e5f15372f7d31827a6541a82aab72ac9026250` |
| [Router01](router01.go) | none | `2a5a201f5064015840239f5a308a9464f3db2a097247e8c5b0b323496813aadf` |
| [WETH](weth.go) | none | `32c8dd0ca9466e7680b6dc3812c97bd6a309c410fe336e89565a2c37df773bfe` |
| [Flash borrower for tests](flash_receiver.go) | none | `6f89f6ad3d4f2fd14ded59058d1fd8471c93cf2035857cef727014e42c5261f4` |
| [Fixture token](history_token.go) | none | `2e0414aed06f0bcef87f1265853c0ff2a8b0dadcf22532f2e71996c603fdee8b` |
| [Single-application adapter](uniswap.go) | none | `42c6f31d68dc283bd57af72d0171a69203dc102432f967c40eab16c464a29977` |

The digests are the SHA-256 of the approval programs, or of the program that signs. `./check.sh programs` builds the sources and compares them.
