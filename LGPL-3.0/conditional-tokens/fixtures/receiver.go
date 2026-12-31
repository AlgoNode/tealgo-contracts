// SPDX-License-Identifier: MIT

//tealgo:app
package receiver

//tealgo:bare create NoOp
func Install() {}

//tealgo:method
func OnERC1155Received(operator, from [20]byte, id, amount uint256, data bytes) [4]byte {
	Assert(app.CallerID != 0 && operator[:] != from[:] && id > 0 && amount == 1)
	if data == "yes" {
		return Decode[[4]byte](FromHex("f23a6e61"))
	}
	return [4]byte{}
}

//tealgo:method
func OnERC1155BatchReceived(operator, from [20]byte, ids, amounts []uint256, data bytes) [4]byte {
	Assert(app.CallerID != 0 && operator[:] != from[:] && len(ids) == 2 && len(amounts) == 2 && ids[0] != ids[1] && amounts[0] == 1 && amounts[1] == 2)
	if data == "yes" {
		return Decode[[4]byte](FromHex("bc197c81"))
	}
	return [4]byte{}
}

//tealgo:clear
func Clear() bool { return true }
