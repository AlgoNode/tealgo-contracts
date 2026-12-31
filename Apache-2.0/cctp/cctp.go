// SPDX-License-Identifier: Apache-2.0
// Derived from Circle CCTP, Copyright (c) 2022, 2024 Circle Internet Financial Limited
// and Copyright 2024 Circle Internet Group, Inc. All rights reserved. See NOTICES.
// License: Apache-2.0, see LICENSE. Dependency terms in LICENSE.MIT,
// LICENSE.OZ and LICENSE.stub for the Algorand Foundation USDC stand-in.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// tests/chainwide-historical-diff/cases/cd_cctp_{transmitter,messenger,minter}/source.sol
// and cd_cctp_minter/deps/argdep_a0b86991/prepared.sol. V2 from github.com/circlefin/
// evm-cctp-contracts at 6e7513cdb2bee6bb0cddf331fe972600fc5017c9, src/v2.
// Translated both historical windows to one TealGo replay application, 2026-12-27 and 2026-12-28.

//tealgo:app extra=2
package cctp

// This is an isolated ledger adapter. Only the creator may supply historical
// caller identities, block heights, constructor inputs or USDC funding.
const usdc = FromHex("a0b86991c6218b36c1d19d4a2e9eb0ce3606eb48")

//tealgo:bare create NoOp
//tealgo:bare call NoOp
func Quota() {}

//tealgo:clear
func Clear() bool { return true }

func get(k bytes) bytes              { v, _ := BoxGet(k); return v }
func word(n biguint) bytes           { return Encode(Narrow[uint256](n)) }
func uintWord(n uint64) bytes        { return ZeroBytes(24) + Itob(n) }
func pad(a bytes) bytes              { return ZeroBytes(32-len(a)) + a }
func arg(d bytes, i uint64) bytes    { return Extract(d, i*32, 32) }
func addr(d bytes, i uint64) bytes   { return Extract(d, i*32+12, 20) }
func count(k bytes) uint64           { return ExtractUint64(get(k), 24) }
func version2() bool                 { return Btoi(get("V")) == 1 }
func event(emitter, sig, data bytes) { Log(Hash(keccak256, emitter+Hash(keccak256, sig)+data)) }
func blob(data bytes) bytes          { return uintWord(len(data)) + data + ZeroBytes((32-len(data)%32)%32) }

// The first four ABI words hold the wire version and the three home
// addresses. The remaining words are constructor and initializer roles.
func configure(domain uint64, d bytes) {
	Assert(len(get("V")) == 0 && domain <= 0xffffffff, "already configured")
	v := arg(d, 0)
	Assert(v == uintWord(0) || v == uintWord(1), "unknown version")
	BoxPut("V", v[28:])
	BoxPut("D", Itob(domain)[4:])
	t := addr(d, 1)
	m := addr(d, 2)
	b := addr(d, 3)
	BoxPut("T", t)
	BoxPut("M", m)
	BoxPut("I", b)
	BoxPut("o"+t, arg(d, 4))
	BoxPut("o"+m, arg(d, 5))
	BoxPut("o"+b, arg(d, 6))
	BoxPut("g", arg(d, 7))
	BoxPut("s"+addr(d, 8), uintWord(1))
	BoxPut("k", arg(d, 9))
	if version2() {
		BoxPut("p"+b, arg(d, 10))
		BoxPut("s"+addr(d, 11), uintWord(1))
		BoxPut("f", arg(d, 12))
		BoxPut("a"+t, arg(d, 13))
		BoxPut("r"+t, arg(d, 14))
		BoxPut("r"+m, arg(d, 15))
		BoxPut("d", arg(d, 16))
		BoxPut("h", uintWord(2))
		// Direct deployment runs Attestable(msg.sender) before initialize.
		BoxPut("s"+addr(d, 6), uintWord(1))
		BoxPut("c", uintWord(3))
		BoxPut("l", pad(b))
		BoxPut("m\x00\x00\x00\x01", pad(m))
		BoxPut("m\x00\x00\x00\x06", pad(m))
		BoxPut("N"+ZeroBytes(32), uintWord(1))
	} else {
		BoxPut("h", uintWord(1))
		BoxPut("c", uintWord(1))
		BoxPut("n", uintWord(0))
	}
}

func admin(who, target, sel, d bytes) {
	t := get("T")
	m := get("M")
	b := get("I")
	Assert(target == t || target == m || target == b, "unknown target")
	old := get("o" + target)
	if sel == FromHex("79ba5097") {
		Assert(get("p"+target) == pad(who), "only pending owner")
		BoxPut("o"+target, pad(who))
		BoxPut("p"+target, uintWord(0))
		event(target, "OwnershipTransferred(address,address)", old+pad(who))
		return
	}
	x := arg(d, 0)
	if target == t && (sel == FromHex("fae36879") || sel == FromHex("bbde5374")) {
		Assert(get("g") == pad(who), "only attester manager")
		if sel == FromHex("fae36879") {
			Assert(x != uintWord(0) && len(get("s"+x[12:])) == 0, "invalid attester")
			BoxPut("s"+x[12:], uintWord(1))
			BoxPut("c", uintWord(count("c")+1))
			event(t, "AttesterEnabled(address)", x)
		} else {
			Assert(x != uintWord(0) && x != get("h") && BigBytes(x) <= Big(count("c")), "invalid threshold")
			event(t, "SignatureThresholdUpdated(uint256,uint256)", get("h")+x)
			BoxPut("h", x)
		}
		return
	}
	if target == b && (sel == FromHex("7235ea0c") || sel == FromHex("2b2b90e1")) {
		Assert(get("k") == pad(who) && x == pad(usdc), "only token controller")
		if sel == FromHex("7235ea0c") {
			BoxPut("b", arg(d, 1))
			event(b, "SetBurnLimitPerMessage(address,uint256)", d)
		} else {
			key := "t" + d[60:96]
			Assert(len(get(key)) == 0 && arg(d, 2) != uintWord(0), "invalid pair")
			BoxPut(key, x)
			event(b, "TokenPairLinked(address,uint32,bytes32)", d)
		}
		return
	}
	Assert(old == pad(who), "only owner")
	if sel == FromHex("f2fde38b") {
		BoxPut("p"+target, x)
		event(target, "OwnershipTransferStarted(address,address)", old+x)
		return
	}
	if target == m && sel == FromHex("f79fd08e") {
		key := "m" + x[28:]
		remote := get(key)
		Assert(len(remote) == 32, "missing remote")
		Assert(BoxDelete(key), "delete remote")
		event(m, "RemoteTokenMessengerRemoved(uint32,bytes32)", x+remote)
		return
	}
	if target == m && sel == FromHex("da87e448") {
		key := "m" + x[28:]
		Assert(arg(d, 1) != uintWord(0) && len(get(key)) == 0, "invalid remote")
		BoxPut(key, arg(d, 1))
		event(m, "RemoteTokenMessengerAdded(uint32,bytes32)", d)
		return
	}
	Assert(x != uintWord(0), "zero role")
	if sel == FromHex("2ab60045") {
		BoxPut("r"+target, x)
		event(target, "RescuerChanged(address)", x)
		return
	}
	if target != m && sel == FromHex("554bab3c") {
		BoxPut("a"+target, x)
		event(target, "PauserChanged(address)", x)
		return
	}
	if target == t && sel == FromHex("de7769d4") {
		event(t, "AttesterManagerUpdated(address,address)", get("g")+x)
		BoxPut("g", x)
		return
	}
	if target == b && sel == FromHex("e102baab") {
		BoxPut("k", x)
		event(b, "SetTokenController(address)", x)
		return
	}
	if target == b && sel == FromHex("36a816da") {
		Assert(len(get("j")) == 0, "messenger set")
		BoxPut("j", x)
		event(b, "LocalTokenMessengerAdded(address)", x)
		return
	}
	if target == m && sel == FromHex("8197beb9") {
		Assert(len(get("l")) == 0, "minter set")
		BoxPut("l", x)
		event(m, "LocalMinterAdded(address)", x)
	} else {
		panic("unknown selector")
	}
}

// StubERC20. Its burn fallback leaves the minter's balance and supply
// unchanged. Funding and approvals run separately from historical roots.
func credit(to, n bytes) {
	BoxPut("B"+to, word(BigBytes(get("B"+to))+BigBytes(n)))
}
func issue(to, n bytes) {
	credit(to, n)
	BoxPut("S", word(BigBytes(get("S"))+BigBytes(n)))
	event(usdc, "Transfer(address,address,uint256)", uintWord(0)+pad(to)+n)
}
func minterMint(caller, source, token, to, n bytes) {
	Assert(get("j") == pad(caller), "Caller not local TokenMessenger")
	Assert(get("t"+source+token) == pad(usdc), "Mint token not supported")
	issue(to, n)
}
func burn(who, n bytes) {
	b := get("I")
	Assert(get("l") == pad(b) && get("j") == pad(get("M")), "invalid local route")
	Assert(BigBytes(n) <= BigBytes(get("b")), "burn limit")
	allowed := get("A" + who)
	if allowed != BytesNot(uintWord(0)) {
		BoxPut("A"+who, word(BigBytes(allowed)-BigBytes(n)))
	}
	BoxPut("B"+who, word(BigBytes(get("B"+who))-BigBytes(n)))
	credit(b, n)
	event(usdc, "Transfer(address,address,uint256)", pad(who)+pad(b)+n)
}

// Ethereum ABI byte strings and 65-byte r,s,v signatures. Recover the
// actual attesters over Keccak(message), enforcing low s and strict order.
func dynamic(d bytes, index uint64) bytes {
	at := ExtractUint64(d, index*32+24)
	return Extract(d, at+32, ExtractUint64(d, at+24))
}
func verify(msg, sigs bytes) {
	threshold := count("h")
	Assert(len(sigs) == 65*threshold, "Invalid attestation length")
	digest := Hash(keccak256, msg)
	prev := ZeroBytes(20)
	for i := range threshold {
		sig := Extract(sigs, i*65, 65)
		v := Btoi(sig[64:])
		Assert(v == 27 || v == 28, "bad recovery id")
		Assert(BigBytes(sig[32:64]) <= BigBytes(FromHex("7fffffffffffffffffffffffffffffff5d576e7357a4501ddfe92f46681b20a0")), "high s")
		x, y := RecoverECDSA(Secp256k1, digest, v-27, sig[:32], sig[32:64])
		signer := Hash(keccak256, x+y)[12:]
		Assert(BigBytes(signer) > BigBytes(prev), "Invalid signature order or dupe")
		Assert(get("s"+signer) == uintWord(1), "unknown attester")
		prev = signer
	}
}

func withdraw(source, sender, body bytes, height uint64) {
	m := get("M")
	Assert(get("m"+source) == sender && sender != uintWord(0), "Remote TokenMessenger unsupported")
	Assert(get("l") == pad(get("I")), "missing minter")
	Assert(body[:4] == get("V"), "Invalid message body version")
	token := body[4:36]
	to := body[48:68]
	amount := body[68:100]
	if version2() {
		Assert(len(body) >= 228 && body[36:48] == ZeroBytes(12), "invalid v2 burn")
		expires := BigBytes(body[196:228])
		Assert(expires == Big(0) || expires > Big(height), "expired")
		fee := body[164:196]
		Assert((fee == uintWord(0) || BigBytes(fee) < BigBytes(amount)) && BigBytes(fee) <= BigBytes(body[132:164]), "invalid fee")
		net := word(BigBytes(amount) - BigBytes(fee))
		minterMint(m, source, token, to, net)
		if fee != uintWord(0) {
			minterMint(m, source, token, get("f")[12:], fee)
		}
		event(m, "MintAndWithdraw(address,uint256,address,uint256)", pad(to)+pad(usdc)+net+fee)
	} else {
		Assert(len(body) == 132, "invalid v1 burn")
		minterMint(m, source, token, to, amount)
		event(m, "MintAndWithdraw(address,uint256,address)", pad(to)+pad(usdc)+amount)
	}
}
func receive(who, d bytes, height uint64) bytes {
	msg := dynamic(d, 0)
	verify(msg, dynamic(d, 1))
	Assert(msg[8:12] == get("D"), "Invalid destination domain")
	source := msg[4:8]
	header := 20
	nonce := pad(msg[12:20])
	key := Hash(keccak256, source+msg[12:20])
	if version2() {
		header = 44
		nonce = msg[12:44]
		key = nonce
	}
	caller := Extract(msg, header+64, 32)
	Assert(caller == uintWord(0) || caller == pad(who), "Invalid caller for message")
	Assert(msg[:4] == get("V"), "Invalid message version")
	Assert(len(get("N"+key)) == 0, "Nonce already used")
	BoxPut("N"+key, uintWord(1))
	sender := Extract(msg, header, 32)
	Assert(Extract(msg, header+32, 32) == pad(get("M")), "invalid recipient")
	if version2() {
		finality := msg[144:148]
		Assert(Btoi(finality) >= 500, "Unsupported finality threshold")
		withdraw(source, sender, msg[148:], height)
		event(get("T"), "MessageReceived(address,uint32,bytes32,bytes32,uint32,bytes)", pad(who)+nonce+pad(finality)+pad(source)+sender+uintWord(96)+blob(msg[148:]))
	} else {
		withdraw(source, sender, msg[116:], height)
		event(get("T"), "MessageReceived(address,uint32,uint64,bytes32,bytes)", pad(who)+nonce+pad(source)+sender+uintWord(96)+blob(msg[116:]))
	}
	return uintWord(1)
}

func sent(msg bytes) {
	event(get("T"), "MessageSent(bytes)", uintWord(32)+blob(msg))
}
func sendV2(sender, dest, recipient, caller, minimum, body bytes) {
	Assert(dest != get("D") && recipient != uintWord(0) && len(body) <= 8192, "invalid destination or body")
	sent(get("V") + get("D") + dest + uintWord(0) + pad(sender) + recipient + caller + minimum + ZeroBytes(4) + body)
}
func depositEvent(nonce, who, amount, to, dest, remote, caller bytes) {
	event(get("M"), "DepositForBurn(uint64,address,uint256,address,bytes32,uint32,bytes32,bytes32)", nonce+pad(usdc)+pad(who)+amount+to+pad(dest)+remote+caller)
}
func deposit(who, d bytes) bytes {
	amount := arg(d, 0)
	dest := d[60:64]
	to := arg(d, 2)
	Assert(amount != uintWord(0) && to != uintWord(0) && arg(d, 3) == pad(usdc), "invalid deposit")
	remote := get("m" + dest)
	Assert(len(remote) == 32, "No TokenMessenger for domain")
	burn(who, amount)
	m := get("M")
	body := get("V") + pad(usdc) + to + amount + pad(who)
	if version2() {
		caller := arg(d, 4)
		fee := arg(d, 5)
		minimum := arg(d, 6)
		Assert(BigBytes(fee) < BigBytes(amount), "Max fee must be less than amount")
		sendV2(m, dest, remote, caller, minimum[28:], body+fee+ZeroBytes(64))
		event(m, "DepositForBurn(address,uint256,address,bytes32,uint32,bytes32,bytes32,uint256,uint32,bytes)", pad(usdc)+pad(who)+minimum+amount+to+pad(dest)+remote+caller+fee+uintWord(224)+uintWord(0))
		return ""
	}
	nonce := get("n")
	BoxPut("n", uintWord(count("n")+1))
	sent(get("V") + get("D") + dest + nonce[24:] + pad(m) + remote + uintWord(0) + body)
	depositEvent(nonce, who, amount, to, dest, remote, uintWord(0))
	return nonce
}
func replaceDeposit(who, d bytes) {
	msg := dynamic(d, 0)
	Assert(len(msg) == 248 && msg[228:] == who, "Invalid sender for message")
	caller := arg(d, 2)
	to := arg(d, 3)
	Assert(to != uintWord(0) && msg[120:152] == pad(usdc), "invalid replacement")
	verify(msg, dynamic(d, 1))
	Assert(msg[32:52] == get("M") && msg[4:8] == get("D"), "invalid origin")
	sent(get("V") + msg[4:84] + caller + get("V") + msg[120:152] + to + msg[184:])
	depositEvent(pad(msg[12:20]), who, msg[184:216], to, msg[8:12], msg[52:84], caller)
}

//tealgo:method
func Replay(sender, target [20]byte, height uint64, data bytes) bytes {
	Assert(txn.Sender == app.Creator, "only replay operator")
	who := sender[:]
	home := target[:]
	if home == ZeroBytes(20) {
		configure(height, data)
		return ""
	}
	Assert(who != ZeroBytes(20) && len(get("V")) != 0, "invalid root")
	sel := data[:4]
	d := data[4:]
	if home == usdc {
		if sel == FromHex("40c10f19") {
			Assert(arg(d, 0) == pad(who), "invalid seed")
			issue(who, arg(d, 1))
		} else {
			Assert(sel == FromHex("095ea7b3") && arg(d, 0) == pad(get("M")), "invalid approval")
			BoxPut("A"+who, arg(d, 1))
			event(usdc, "Approval(address,address,uint256)", pad(who)+d)
		}
		return uintWord(1)
	}
	if home == get("T") && sel == FromHex("57ecfd28") {
		return receive(who, d, height)
	}
	if home == get("T") && version2() && sel == FromHex("14b157ab") {
		sendV2(who, d[28:32], arg(d, 1), arg(d, 2), d[124:128], dynamic(d, 4))
		return ""
	}
	if home == get("M") {
		if !version2() && sel == FromHex("29a78e33") {
			replaceDeposit(who, d)
			return ""
		}
		if (!version2() && sel == FromHex("6fd3504e")) || (version2() && sel == FromHex("8e0250ee")) {
			return deposit(who, d)
		}
	}
	if home == get("I") && sel == FromHex("d54de06f") {
		minterMint(who, d[28:32], arg(d, 1), addr(d, 2), arg(d, 3))
		return pad(usdc)
	}
	admin(who, home, sel, d)
	return ""
}
