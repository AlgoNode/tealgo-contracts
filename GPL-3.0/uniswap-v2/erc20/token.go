// SPDX-License-Identifier: GPL-3.0-or-later
// Derived from Uniswap V2 by Uniswap.
// License: GPL-3.0, see ../LICENSE.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// tests/chainwide-historical-diff/protocols/uniswap-v2/src-port/UniswapV2Factory/contracts/UniswapV2ERC20.sol.
// Shared LP and wrapped currency accounting for TealGo.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

//tealgo:package
package erc20

type Approval struct {
	Owner   address
	Spender address
	Value   uint256
}
type Transfer struct {
	From  address
	To    address
	Value uint256
}

func Uint(n biguint) uint256   { return Narrow[uint256](n) }
func Number(key bytes) biguint { b, _ := BoxGet(key); return BigBytes(b) }
func Supply() biguint          { return BigBytes(GGetOr[bytes]("s", "")) }

func Balance(owner address) biguint  { return Number("b" + AddressBytes(owner)) }
func debit(owner address, n biguint) { BoxPut("b"+AddressBytes(owner), Encode(Uint(Balance(owner)-n))) }
func credit(owner address, n biguint) {
	BoxPut("b"+AddressBytes(owner), Encode(Uint(Balance(owner)+n)))
}
func Mint(to address, n biguint) {
	GPut("s", Encode(Uint(Supply()+n)))
	credit(to, n)
	Emit(Transfer{From: Zero(), To: to, Value: Uint(n)})
}
func Burn(from address, n biguint) {
	debit(from, n)
	GPut("s", Encode(Uint(Supply()-n)))
	Emit(Transfer{From: from, To: Zero(), Value: Uint(n)})
}
func allowanceKey(owner, spender address) bytes { return AddressBytes(owner) + AddressBytes(spender) }
func Allowance(owner, spender address) biguint  { return Number(allowanceKey(owner, spender)) }
func Approve(owner, spender address, value uint256) {
	BoxPut(allowanceKey(owner, spender), Encode(value))
	Emit(Approval{Owner: owner, Spender: spender, Value: value})
}
func Move(from, to address, value uint256) bool {
	debit(from, Big(value))
	credit(to, Big(value))
	Emit(Transfer{From: from, To: to, Value: value})
	return true
}
func Spend(from, to address, value uint256) bool {
	if a := Allowance(from, txn.Sender); a != BigBytes(Max()) {
		BoxPut(allowanceKey(from, txn.Sender), Encode(Uint(a-Big(value))))
	}
	return Move(from, to, value)
}
func Max() bytes { return BytesNot(ZeroBytes(32)) }

// Other logs (for example a Transfer event) are not a return value.
// An explicit ARC-4 return must be the canonical encoding of true.
func succeeded(result bytes) bool {
	return len(result) < 4 || result[:4] != FromHex("151f7c75") || result == FromHex("151f7c7580")
}

func Send(id uint64, to address, n biguint) {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: id, ApplicationArgs: []bytes{Selector("transfer(address,uint256)bool"), AddressBytes(to), Encode(Uint(n))}, Fee: 0})
	Assert(InnerField(0, NumLogs) == 0 || succeeded(InnerField(0, LastLog)), "TRANSFER_FAILED")
}

func Pull(id uint64, from, to address, value uint256) {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: id, ApplicationArgs: []bytes{Selector("transferFrom(address,address,uint256)bool"), AddressBytes(from), AddressBytes(to), Encode(value)}, Fee: 0})
	Assert(InnerField(0, NumLogs) == 0 || succeeded(InnerField(0, LastLog)), "TRANSFER_FROM_FAILED")
}
