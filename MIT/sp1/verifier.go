// SPDX-License-Identifier: MIT
// Derived from SP1Verifier by Succinct Labs and the Groth16 verifier by Remco Bloemen.
// License: MIT, see LICENSE.
// Source: github.com/succinctlabs/sp1-contracts at 2ac5ecbbe473421a963d67e55f182e9a36576f7c,
// contracts/src/v6.1.0/{SP1VerifierGroth16,Groth16Verifier}.sol as verified in
// github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// tests/chainwide-historical-diff/cases/zk_sp1_groth16_joint/deps/dep_b69f2584.
// Translated the SP1 and inherited Groth16 interfaces to native AVM operations, 2026-12-27 and 2026-12-28.

//tealgo:app extra=1
package verifier

import "tealgo/tx"

// Each coordinate is a 32-byte big-endian word. The verification key
// stores G2 coordinates in AVM order (real, imaginary).
const (
	scalarOrder   = FromHex("30644e72e131a029b85045b68181585d2833e84879b9709143e1f593f0000001")
	ALPHA_X       = FromHex("21c7d728a5fd961fc179ec5eab938f564deba5b271e1c90c2c29a79648418fc1")
	ALPHA_Y       = FromHex("2317bd9b644830ef5ffec1c2d46b5442aa8029d41eb58fb8fc939fb03365e00e")
	CONSTANT_X    = FromHex("2cd6bf7f164af0b6b0bbbe0fdcb06ee0c1ba07f8e6eb2f9f3943a90cb1d40290")
	CONSTANT_Y    = FromHex("0a76f7e6e8a78d71649eb7e3132018885e2f57ccca64394738e746c63c9fa83b")
	PUB_0_X       = FromHex("0f5460f3b7221705435e745da21e276536379c0113c13c4255e7ae101f1e90bf")
	PUB_0_Y       = FromHex("022b4d6c4b7dbdeed528d5abe6eddd6f2bd4ae4b9b0450dc18901fc727da799c")
	PUB_1_X       = FromHex("0b0ae6e491bc04c544da9e8cd4857d201b4cfa0222dbe96aac97f044fdf1c922")
	PUB_1_Y       = FromHex("123e064d2ffdb7f8094b727cde1c0beea6d4d551e5743a336804f8effb7f07ac")
	PUB_2_X       = FromHex("097c875a6ebd0999b06e7267ff3d8a6bf859bb9635abae07cb6b3534ba409a83")
	PUB_2_Y       = FromHex("2d84b73fb0f397e356b524f2d0e9ddc9d0f6ac75e566041147ee8554879183ec")
	PUB_3_X       = FromHex("1807204ddcd27506ba72e17b55227b0bf310136ecb40c74acd52f3ccfbcba9f7")
	PUB_3_Y       = FromHex("011078b5c7767fe73bb54241dcd143ee805ea4383d48d46bced129482c8c2021")
	PUB_4_X       = FromHex("008c7b7c98d78c07a2c4be5f6be7082ba41021611f9a2dfc016f8bbb37d36bee")
	PUB_4_Y       = FromHex("09ce6d246baeac24b5a404ca175c2cc4a974e217176fe2ec2a6c22eb60fd65c1")
	DELTA_NEG_X_0 = FromHex("1723616533dd6ae53502c9c506a81f23f543d68750b5133ebfbe1f4746b3b011")
	DELTA_NEG_X_1 = FromHex("11b7e9276171bb0efd647fc63e38bbfba3076f20daca8cd52bcc7284d9b1c6eb")
	DELTA_NEG_Y_0 = FromHex("2addf202c6b971af36fbafa29888d52e2d13e3e95ea7513d6436f0c1f256f53b")
	DELTA_NEG_Y_1 = FromHex("241dc9f1df2ecb0c7e6d9522e0d83fe29cb5f4af6571c91c49ea04640c049221")
	BETA_NEG_X_0  = FromHex("0d964538da2653f2e62499571e6c78afb8909d3ea8107f306bd6928253680a3a")
	BETA_NEG_X_1  = FromHex("1c3c9339849225980c7d3f824f80d19e2a9c2554b6ab2160fa9635528f693fc0")
	BETA_NEG_Y_0  = FromHex("09ec9e44c7989c61a534b716d1d6db028893c68a9934b17f3a50af2e56d1cc7d")
	BETA_NEG_Y_1  = FromHex("03d612368fddb0f3f83497dbc0ae760f98978cff3af02fdee725fb3562839ae9")
	GAMMA_NEG_X_0 = FromHex("1800deef121f1e76426a00665e5c4479674322d4f75edadd46debd5cd992f6ed")
	GAMMA_NEG_X_1 = FromHex("198e9393920d483a7260bfb731fb5d25f1aa493335a9e71297e485b7aef312c2")
	GAMMA_NEG_Y_0 = FromHex("1d9befcd05a5323e6da4d435f3b617cdb3af83285c2df711ef39c01571827f9d")
	GAMMA_NEG_Y_1 = FromHex("275dc4a288d1afb3cbb1ac09187524c7db36395df7be3b99e673b13a075a65ec")
	verifierHash  = FromHex("4388a21c687fdd5f218d7e3d13190cac4c5355818d3605fd5fb811df468ee696")
	vkRoot        = FromHex("002f850ee998974d6cc00e50cd0814b098c05bfade466d28573240d057f25352")
)

var ErrProof = errors.New("ProofInvalid")

//tealgo:bare create NoOp
func Create() {}

//tealgo:clear
func Clear() bool { return true }

//tealgo:method call NoOp name=VERIFIER_HASH readonly
func Identity() [32]byte { return Decode[[32]byte](verifierHash) }

//tealgo:method call NoOp name=VK_ROOT readonly
func Root() [32]byte { return Decode[[32]byte](vkRoot) }

//tealgo:method call NoOp name=VERSION readonly
func Version() string { return AsString("v6.1.0") }

//tealgo:readonly
func HashPublicValues(values bytes) [32]byte { return Decode[[32]byte](publicDigest(values)) }
func publicDigest(values bytes) bytes {
	digest := Hash(sha256, values)
	return BytesAnd(digest, "\x1f"+BytesNot(ZeroBytes(31)))
}

func groth16(proof, inputs bytes) {
	for i := range 5 {
		Assert(BigBytes(Extract(inputs, 32*i, 32)) < BigBytes(scalarOrder), "PublicInputNotInField")
	}
	EnsureBudget(27500, GroupCredit)
	points := PUB_0_X + PUB_0_Y + PUB_1_X + PUB_1_Y + PUB_2_X + PUB_2_Y + PUB_3_X + PUB_3_Y + PUB_4_X + PUB_4_Y
	linear := CurveAdd(BN254g1, CONSTANT_X+CONSTANT_Y, CurveMultiScalarMul(BN254g1, points, inputs))
	// Solidity encodes the two coordinates of B imaginary component first.
	b := proof[96:128] + proof[64:96] + proof[160:192] + proof[128:160]
	delta := DELTA_NEG_X_0 + DELTA_NEG_X_1 + DELTA_NEG_Y_0 + DELTA_NEG_Y_1
	beta := BETA_NEG_X_0 + BETA_NEG_X_1 + BETA_NEG_Y_0 + BETA_NEG_Y_1
	gamma := GAMMA_NEG_X_0 + GAMMA_NEG_X_1 + GAMMA_NEG_Y_0 + GAMMA_NEG_Y_1
	g1 := proof[:64] + proof[192:256] + ALPHA_X + ALPHA_Y + linear
	Assert(CurvePairingCheck(BN254g2, b+delta+beta+gamma, g1), ErrProof)
}

//tealgo:method
func VerifyProof(key [32]byte, values, seal bytes) {
	Assert(len(seal) >= 4, "short selector")
	Assert(seal[:4] == verifierHash[:4], "WrongVerifierSelector")
	Assert(len(seal) >= 356, "truncated proof")
	Assert(seal[4:36] == ZeroBytes(32), "InvalidExitCode")
	Assert(seal[36:68] == vkRoot, "InvalidVkRoot")
	// AVM forbids re-entry. Run the exact same pure proof overload in a
	// create-and-delete call, copying our immutable programs from the ledger.
	approval, ok := AppParam(app.ID, AppApprovalProgram)
	clearProgram, exists := AppParam(app.ID, AppClearStateProgram)
	Assert(ok && exists)
	itxn.Submit(itxn.ApplicationCall{OnCompletion: tx.ActionDeleteApplication, ExtraProgramPages: 1,
		ApprovalProgramPages: []bytes{approval[:2048], approval[2048:]}, ClearStateProgram: clearProgram,
		ApplicationArgs: []bytes{Selector("verifyRaw(uint256[8],uint256[5])void"), seal[100:356], key[:] + publicDigest(values) + seal[4:100]}, Fee: 0})
}

// VerifyRaw is the fixed-array VerifyProof overload. TealGo requires a
// distinct wire name even when two methods have different selectors.
//
//tealgo:method call NoOp
//tealgo:method create DeleteApplication
func VerifyRaw(proof [8]uint256, inputs [5]uint256) {
	groth16(Encode(proof), Encode(inputs))
}

// BN254 base field and Groth16 proof compression constants.
const (
	P                 = FromHex("30644e72e131a029b85045b68181585d97816a916871ca8d3c208c16d87cfd47")
	FRACTION_1_2_FP   = FromHex("183227397098d014dc2822db40c0ac2ecbc0b548b438e5469e10460b6c3e7ea4")
	FRACTION_27_82_FP = FromHex("2b149d40ceb8aaae81be18991be06ac3b5b4c5e559dbefa33267e6dc24a138e5")
	FRACTION_3_82_FP  = FromHex("2fcd3ac2a640a154eb23960892a85a68f031ca0c8344b23a577dcf1052b9e775")
	EXP_INVERSE_FP    = FromHex("30644e72e131a029b85045b68181585d97816a916871ca8d3c208c16d87cfd45")
	EXP_SQRT_FP       = FromHex("0c19139cb84c680a6e14116da060561765e05aa45a1c72a34f082305b61f3f52")
)

func neg(a biguint) biguint {
	return (BigBytes(P) - a) % BigBytes(P)
}

func mul(a, b biguint) biguint {
	return a * b % BigBytes(P)
}

func cube(a biguint) biguint { return mul(mul(a, a), a) }

func power(a biguint, exponent bytes) biguint {
	// bmodexp with a 254-bit exponent costs about 3,000 units on AVM 14.
	EnsureBudget(4400, GroupCredit)
	return BigBytes(ModExp(Magnitude(a), exponent, P))
}

func sqrtFp(a biguint) biguint {
	x := power(a, EXP_SQRT_FP)
	Assert(mul(x, x) == a, ErrProof)
	return x
}

func inverse(a biguint) biguint {
	x := power(a, EXP_INVERSE_FP)
	Assert(mul(x, a) == Big(1), ErrProof)
	return x
}

func g1Y(x biguint) biguint {
	Assert(x < BigBytes(P), ErrProof)
	return sqrtFp((cube(x) + Big(3)) % BigBytes(P))
}

func compressG1(x, y biguint) biguint {
	if x == Big(0) && y == Big(0) {
		return Big(0)
	}
	Assert(y < BigBytes(P), ErrProof)
	positive := g1Y(x)
	if y == positive {
		return x * Big(2)
	}
	Assert(y == neg(positive), ErrProof)
	return x*Big(2) + Big(1)
}

func decompressG1(c biguint) bytes {
	if c == Big(0) {
		return ZeroBytes(64)
	}
	x := c / Big(2)
	y := g1Y(x)
	if c%Big(2) == Big(1) {
		y = neg(y)
	}
	return word(x) + word(y)
}

// Squared y of a point on the twist, in real, imaginary order.
func g2Square(x0, x1 biguint) (biguint, biguint) {
	// If A is infinity, this is the first nontrivial point and the
	// initial 700 units must also cover the work before the first power.
	EnsureBudget(1100, GroupCredit)
	p := BigBytes(P)
	Assert(x0 < p && x1 < p, ErrProof)
	n3ab := mul(mul(x0, x1), p-Big(3))
	a0 := (BigBytes(FRACTION_27_82_FP) + cube(x0) + mul(n3ab, x1)) % p
	a1 := neg((BigBytes(FRACTION_3_82_FP) + cube(x1) + mul(n3ab, x0)) % p)
	return a0, a1
}

func normRoot(a0, a1 biguint) biguint {
	return sqrtFp((mul(a0, a0) + mul(a1, a1)) % BigBytes(P))
}

// Reuse the norm root computed for the hint when compressing.
func sqrtFp2(a0, a1, d biguint, hint bool) (biguint, biguint) {
	if hint {
		d = neg(d)
	}
	x0 := sqrtFp(mul(a0+d, BigBytes(FRACTION_1_2_FP)))
	x1 := mul(a1, inverse(mul(x0, Big(2))))
	Assert(a0 == (mul(x0, x0)+neg(mul(x1, x1)))%BigBytes(P) && a1 == mul(Big(2), mul(x0, x1)), ErrProof)
	return x0, x1
}

// x1 is unchanged. The two low bits of packed x0 store hint and sign.
func compressG2(x0, x1, y0, y1 biguint) biguint {
	if x0 == Big(0) && x1 == Big(0) && y0 == Big(0) && y1 == Big(0) {
		return Big(0)
	}
	Assert(y0 < BigBytes(P) && y1 < BigBytes(P), ErrProof)
	a0, a1 := g2Square(x0, x1)
	d := normRoot(a0, a1)
	test := mul(a0+d, BigBytes(FRACTION_1_2_FP))
	trial := power(test, EXP_SQRT_FP)
	hint := mul(trial, trial) != test
	p0, p1 := sqrtFp2(a0, a1, d, hint)
	c := x0 * Big(4)
	if hint {
		c += Big(2)
	}
	if y0 == p0 && y1 == p1 {
		return c
	}
	Assert(y0 == neg(p0) && y1 == neg(p1), ErrProof)
	return c + Big(1)
}

func decompressG2(c0, x1 biguint) bytes {
	if c0 == Big(0) && x1 == Big(0) {
		return ZeroBytes(128)
	}
	x0 := c0 / Big(4)
	a0, a1 := g2Square(x0, x1)
	y0, y1 := sqrtFp2(a0, a1, normRoot(a0, a1), c0%Big(4) >= Big(2))
	if c0%Big(2) == Big(1) {
		y0 = neg(y0)
		y1 = neg(y1)
	}
	return word(x1) + word(x0) + word(y1) + word(y0)
}

func word(n biguint) bytes                    { return Encode(Narrow[uint256](n)) }
func coord(input bytes, index uint64) biguint { return BigBytes(Extract(input, index*32, 32)) }

//tealgo:method
func CompressProof(proof [8]uint256) [4]uint256 {
	p := Encode(proof)
	a := compressG1(coord(p, 0), coord(p, 1))
	b := compressG2(coord(p, 3), coord(p, 2), coord(p, 5), coord(p, 4))
	c := compressG1(coord(p, 6), coord(p, 7))
	return Decode[[4]uint256](word(a) + p[64:96] + word(b) + word(c))
}

//tealgo:method
func VerifyCompressedProof(compressed [4]uint256, inputs [5]uint256) {
	p := Encode(compressed)
	a := decompressG1(coord(p, 0))
	b := decompressG2(coord(p, 2), coord(p, 1))
	c := decompressG1(coord(p, 3))
	groth16(a+b+c, Encode(inputs))
}
