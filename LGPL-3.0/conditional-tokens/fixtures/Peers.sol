// SPDX-License-Identifier: MIT

// Local test peers for the original ConditionalTokens contract.
pragma solidity 0.5.10;

contract Collateral {
    mapping(address => uint256) public balanceOf;
    mapping(address => mapping(address => uint256)) public allowance;

    constructor() public { balanceOf[msg.sender] = 1000; }

    function approve(address spender, uint256 n) external returns (bool) {
        allowance[msg.sender][spender] = n;
        return true;
    }

    function transferFrom(address from, address to, uint256 n) external returns (bool) {
        require(allowance[from][msg.sender] >= n && balanceOf[from] >= n);
        allowance[from][msg.sender] -= n;
        balanceOf[from] -= n;
        balanceOf[to] += n;
        return true;
    }

    function transfer(address to, uint256 n) external returns (bool) {
        require(balanceOf[msg.sender] >= n);
        balanceOf[msg.sender] -= n;
        balanceOf[to] += n;
        return true;
    }
}

contract Receiver {
    function onERC1155Received(address operator, address from, uint id, uint n, bytes calldata data) external pure returns (bytes4) {
        require(operator != from && id != 0 && n == 1);
        if (keccak256(data) == keccak256("yes")) return 0xf23a6e61;
        return 0;
    }

    function onERC1155BatchReceived(address operator, address from, uint[] calldata ids, uint[] calldata amounts, bytes calldata data) external pure returns (bytes4) {
        require(operator != from && ids.length == 2 && amounts.length == 2 && ids[0] != ids[1] && amounts[0] == 1 && amounts[1] == 2);
        if (keccak256(data) == keccak256("yes")) return 0xbc197c81;
        return 0;
    }
}
