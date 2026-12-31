// SPDX-License-Identifier: MIT
pragma solidity ^0.8.20;

import {BitMath} from "./BitMath.sol";

contract BitMathCaller {
    function msb(uint256 x) external pure returns (uint256) {
        return BitMath.msb(x);
    }

    function lsb(uint256 x) external pure returns (uint256) {
        return BitMath.lsb(x);
    }
}
