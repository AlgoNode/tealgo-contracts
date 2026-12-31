// SPDX-License-Identifier: GPL-3.0-or-later
// Derived from Uniswap V2 by Uniswap.
// License: GPL-3.0, see LICENSE.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// tests/chainwide-historical-diff/protocols/uniswap-v2/src-port/
// UniswapV2Factory/contracts/{UniswapV2Pair.sol,UniswapV2ERC20.sol,libraries}.
// Translated to ARC-4, AVM applications and ledger time.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

//tealgo:app global=5,7 extra=1
package pair

import "github.com/AlgoNode/tealgo-contracts/GPL-3.0/uniswap-v2/erc20"

type Factory interface{ FeeTo() address }
type Token interface {
	BalanceOf(address) uint256
	Transfer(address, uint256) bool
}
type Callee interface {
	UniswapV2Call(address, uint256, uint256, bytes)
}

type Mint struct {
	Sender  address
	Amount0 uint256
	Amount1 uint256
}
type Burn struct {
	Sender  address
	Amount0 uint256
	Amount1 uint256
	To      address
}
type Sync struct {
	Reserve0 uint128
	Reserve1 uint128
}
type Swap struct {
	Sender     address
	Amount0In  uint256
	Amount1In  uint256
	Amount0Out uint256
	Amount1Out uint256
	To         address
}

var ErrSignature = errors.New("INVALID_SIGNATURE")

func uint(n biguint) uint256 { return Narrow[uint256](n) }

// Solidity unchecked uint256 arithmetic wraps both nonces and prices.
func wrapped(n biguint) bytes { wide := ZeroBytes(32) + Magnitude(n); return wide[len(wide)-32:] }

func word(n biguint) bytes        { return Encode(uint(n)) }
func mul(a, b biguint) biguint    { return Big(uint(a * b)) }
func stored(k bytes) biguint      { return BigBytes(GGetOr[bytes](k, "")) }
func t0() uint64                  { return GGetOr[uint64]("a", 0) }
func t1() uint64                  { return GGetOr[uint64]("b", 0) }
func accountOf(id uint64) address { return AsAddress(Hash(sha512_256, "appID"+Itob(id))) }

//tealgo:create
func Create() {
	GPut("f", app.CallerID)
	domain := Hash(keccak256, "EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)")
	GPut("d", Hash(keccak256, domain+Hash(keccak256, "Uniswap V2")+Hash(keccak256, "1")+global.GenesisHash+ZeroBytes(24)+Itob(app.ID)))
}

//tealgo:clear
func Clear() bool { return true }

//tealgo:method
func Initialize(a, b uint64) {
	// A wallet and every other outer caller have CallerAppID zero. Check the
	// actual creator on every call, including a factory reinitialization.
	Assert(txn.Sender == app.Creator && app.CallerID == GMust[uint64]("f"), "FORBIDDEN")
	GPut("a", a)
	GPut("b", b)
}

//tealgo:readonly
func Name() string { return AsString("Uniswap V2") }

//tealgo:readonly
func Symbol() string { return AsString("UNI-V2") }

//tealgo:readonly
func Decimals() uint8 { return 18 }

//tealgo:readonly
func TotalSupply() uint256 { return uint(erc20.Supply()) }

//tealgo:readonly
func BalanceOf(owner address) uint256 { return uint(erc20.Balance(owner)) }

//tealgo:readonly
func Allowance(owner, spender address) uint256 { return uint(erc20.Allowance(owner, spender)) }

//tealgo:method
func Approve(spender address, value uint256) bool {
	erc20.Approve(txn.Sender, spender, value)
	return true
}

//tealgo:method
func Transfer(to address, value uint256) bool { return erc20.Move(txn.Sender, to, value) }

//tealgo:method
func TransferFrom(from, to address, value uint256) bool { return erc20.Spend(from, to, value) }

//tealgo:method call NoOp name=DOMAIN_SEPARATOR readonly
func DOMAIN_SEPARATOR() [32]byte { return Decode[[32]byte](GMust[bytes]("d")) }

func permitType() bytes {
	return Hash(keccak256, "Permit(address owner,address spender,uint256 value,uint256 nonce,uint256 deadline)")
}

//tealgo:method call NoOp name=PERMIT_TYPEHASH readonly
func PERMIT_TYPEHASH() [32]byte { return Decode[[32]byte](permitType()) }

//tealgo:readonly
func Nonces(owner address) uint256 { return uint(erc20.Number("n" + AddressBytes(owner))) }

//tealgo:method
func Permit(owner, spender address, value, deadline uint256, v uint8, r, s [32]byte) {
	authorize(owner, spender, value, deadline, v, r, s, false)
}

//tealgo:method
func PermitNative(owner, spender address, value, deadline uint256, r, s [32]byte) {
	authorize(owner, spender, value, deadline, 0, r, s, true)
}

func authorize(owner, spender address, value, deadline uint256, v uint8, r, s [32]byte, native bool) {
	Assert(Big(deadline) >= Big(global.LatestTimestamp), "EXPIRED")
	key := "n" + AddressBytes(owner)
	nonce := erc20.Number(key)
	payload := Hash(keccak256, permitType()+AddressBytes(owner)+AddressBytes(spender)+Encode(value)+word(nonce)+Encode(deadline))
	digest := Hash(keccak256, "\x19\x01"+GMust[bytes]("d")+payload)
	Assert(owner != Zero(), ErrSignature)
	if native {
		// Keep the Ethereum account namespace exclusively on the ecrecover route.
		Assert(AddressBytes(owner)[:12] != ZeroBytes(12), ErrSignature)
		Assert(VerifyEd25519Bare("TealGoPermit"+digest, r[:]+s[:], AddressBytes(owner)), ErrSignature)
	} else {
		rec := uint64(v)
		Assert(rec == 27 || rec == 28, ErrSignature)
		x, y := RecoverECDSA(Secp256k1, digest, rec-27, r[:], s[:])
		Assert(ZeroBytes(12)+Hash(keccak256, x+y)[12:] == AddressBytes(owner), ErrSignature)
	}
	BoxPut(key, wrapped(nonce+Big(1)))
	erc20.Approve(owner, spender, value)
}

//tealgo:method call NoOp name=MINIMUM_LIQUIDITY readonly
func MINIMUM_LIQUIDITY() uint256 { return Narrow[uint256](1000) }

//tealgo:method call NoOp name=factory readonly
func DoFactory() uint64 { return GMust[uint64]("f") }

// The creator account is the factory identity for both deployment paths.
// The application ID above is zero for a direct wallet deployment.
//
//tealgo:readonly
func FactoryAddress() address { return app.Creator }

//tealgo:readonly
func Token0() uint64 { return t0() }

//tealgo:readonly
func Token1() uint64 { return t1() }

//tealgo:readonly
func GetReserves() (uint128, uint128, uint32) {
	return Narrow[uint128](stored("x")), Narrow[uint128](stored("y")), Narrow[uint32](GGetOr[uint64]("t", 0))
}

//tealgo:readonly
func Price0CumulativeLast() uint256 { return uint(stored("p")) }

//tealgo:readonly
func Price1CumulativeLast() uint256 { return uint(stored("q")) }

//tealgo:method call NoOp name=kLast readonly
func KLast() uint256 { return uint(stored("k")) }

func lock() (biguint, biguint) {
	Assert(GGetOr[uint64]("lock", 0) == 0, "LOCKED")
	GPut("lock", 1)
	return stored("x"), stored("y")
}
func unlock() { GPut("lock", 0) }
func balance(id uint64) biguint {
	return Big(Token{ApplicationID: id, Fee: 0}.BalanceOf(app.Address))
}
func balances() (biguint, biguint) { return balance(t0()), balance(t1()) }

func accumulate(k bytes, n, d biguint, elapsed uint64) {
	price := n * BigBytes("\x01"+ZeroBytes(14)) / d
	GPut(k, wrapped(stored(k)+price*Big(elapsed)))
}

func update(x, y, a, b biguint) {
	Assert(BitLen(Magnitude(x)) <= 112 && BitLen(Magnitude(y)) <= 112, "OVERFLOW")
	stamp := global.LatestTimestamp & 0xffffffff
	elapsed := SubWrap(stamp, GGetOr[uint64]("t", 0)) & 0xffffffff
	if elapsed != 0 && a != Big(0) && b != Big(0) {
		accumulate("p", b, a, elapsed)
		accumulate("q", a, b, elapsed)
	}
	GPut("x", word(x))
	GPut("y", word(y))
	GPut("t", stamp)
	Emit(Sync{Reserve0: Narrow[uint128](x), Reserve1: Narrow[uint128](y)})
}

func mintFee(a, b biguint) bool {
	// A directly deploying wallet has no feeTo() contract to call.
	id := GMust[uint64]("f")
	Assert(id != 0, "missing feeTo")
	to := Factory{ApplicationID: id, Fee: 0}.FeeTo()
	k := stored("k")
	if to != Zero() {
		if k != Big(0) {
			root := BigSqrt(a * b)
			last := BigSqrt(k)
			if root > last {
				fee := mul(erc20.Supply(), root-last) / (root*Big(5) + last)
				if fee != Big(0) {
					erc20.Mint(to, fee)
				}
			}
		}
		return true
	}
	if k != Big(0) {
		GPut("k", word(Big(0)))
	}
	return false
}

//tealgo:method call NoOp name=mint
func DoMint(to address) uint256 {
	a, b := lock()
	x, y := balances()
	dx, dy := x-a, y-b
	fee := mintFee(a, b)
	supply := erc20.Supply()
	var n biguint
	if supply == Big(0) {
		n = BigSqrt(mul(dx, dy)) - Big(1000)
		erc20.Mint(Zero(), Big(1000))
	} else {
		n = min(mul(dx, supply)/a, mul(dy, supply)/b)
	}
	Assert(n > Big(0), "INSUFFICIENT_LIQUIDITY_MINTED")
	erc20.Mint(to, n)
	update(x, y, a, b)
	if fee {
		GPut("k", word(x*y))
	}
	Emit(Mint{Sender: txn.Sender, Amount0: uint(dx), Amount1: uint(dy)})
	unlock()
	return uint(n)
}

//tealgo:method call NoOp name=burn
func DoBurn(to address) (uint256, uint256) {
	a, b := lock()
	x, y := balances()
	n := erc20.Balance(app.Address)
	fee := mintFee(a, b)
	supply := erc20.Supply()
	dx, dy := mul(n, x)/supply, mul(n, y)/supply
	Assert(dx > Big(0) && dy > Big(0), "INSUFFICIENT_LIQUIDITY_BURNED")
	erc20.Burn(app.Address, n)
	erc20.Send(t0(), to, dx)
	erc20.Send(t1(), to, dy)
	x, y = balances()
	update(x, y, a, b)
	if fee {
		GPut("k", word(x*y))
	}
	Emit(Burn{Sender: txn.Sender, Amount0: uint(dx), Amount1: uint(dy), To: to})
	unlock()
	return uint(dx), uint(dy)
}

func excess(x, y biguint) biguint {
	if x > y {
		return x - y
	}
	return Big(0)
}

func adjusted(x, incoming biguint) biguint { return mul(x, Big(1000)) - mul(incoming, Big(3)) }

// Resolve the recipient by its authenticated app address. The caller lists
// the callee in ForeignApps and passes unmodified data through the pair.
func calleeID(to address) uint64 {
	for i := range 16 {
		if i >= txn.NumApplications {
			break
		}
		id := txn.Applications[i+1]
		if accountOf(id) == to {
			return id
		}
	}
	Reject()
}

//tealgo:method call NoOp name=swap
func DoSwap(amount0Out, amount1Out uint256, to address, data bytes) {
	a, b := lock()
	u, v := Big(amount0Out), Big(amount1Out)
	Assert(u > Big(0) || v > Big(0), "INSUFFICIENT_OUTPUT_AMOUNT")
	Assert(u < a && v < b, "INSUFFICIENT_LIQUIDITY")
	Assert(to != accountOf(t0()) && to != accountOf(t1()), "INVALID_TO")
	if u > Big(0) {
		erc20.Send(t0(), to, u)
	}
	if v > Big(0) {
		erc20.Send(t1(), to, v)
	}
	if len(data) > 0 {
		id := calleeID(to)
		Callee{ApplicationID: id, Fee: 0}.UniswapV2Call(txn.Sender, amount0Out, amount1Out, data)
	}
	x, y := balances()
	i, j := excess(x, a-u), excess(y, b-v)
	Assert(i > Big(0) || j > Big(0), "INSUFFICIENT_INPUT_AMOUNT")
	Assert(mul(adjusted(x, i), adjusted(y, j)) >= a*b*Big(1000000), "K")
	update(x, y, a, b)
	Emit(Swap{Sender: txn.Sender, Amount0In: uint(i), Amount1In: uint(j), Amount0Out: amount0Out, Amount1Out: amount1Out, To: to})
	unlock()
}

//tealgo:method
func Skim(to address) {
	a, b := lock()
	erc20.Send(t0(), to, balance(t0())-a)
	erc20.Send(t1(), to, balance(t1())-b)
	unlock()
}

//tealgo:method call NoOp name=sync
func DoSync() {
	a, b := lock()
	x, y := balances()
	update(x, y, a, b)
	unlock()
}
