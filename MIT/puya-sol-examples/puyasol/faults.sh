# SPDX-License-Identifier: MIT
# Quotes puya-sol, Copyright (C) 2026 Algorand Foundation.
# License: MIT, see LICENSE.
#
# Broken copies of the examples. run.sh sources this file after the comparison.
# Each copy has one change and must compile. The comparison with the program of
# puya-sol must then report a difference on both versions. The first copy has no
# change and must pass.
faults=()
fault() { # contract, exact old text, new text
  local text changed name
  text=$(<"MIT/puya-sol-examples/$1.go")
  changed=${text/"$2"/"$3"}
  name=$(printf '%02d.%s' "${#faults[@]}" "$1")
  [[ "$changed" != "$text" || "${#faults[@]}" == 0 ]] || { echo "fault $name changes nothing: $2" >&2; exit 1; }
  # A module of its own, with the packages that the contracts import.
  mkdir -p "$out/faults/$name/MIT/puya-sol-examples"
  cp go.mod "$out/faults/$name/"
  cp -r MIT/puya-sol-examples/nonpayable "$out/faults/$name/MIT/puya-sol-examples/"
  printf '%s\n' "$changed" >"$out/faults/$name/MIT/puya-sol-examples/$1.go"
  faults+=("$name")
}
unpaid() { # contract, head of a method that no longer looks for a payment
  fault "$1" "$2 {"$'\n\tnonpayable.Check()' "$2 {"
}
shared() { # exact old text, new text in the shared package, with tally
  fault tally '//tealgo:clear' '// The shared package differs.'$'\n\n//tealgo:clear'
  local file="$out/faults/${faults[-1]}/contracts/MIT/puya-sol-examples/nonpayable/nonpayable.go" text
  text=$(<"$file")
  [[ "$text" == *"$1"* ]] || { echo "fault ${faults[-1]} changes nothing: $1" >&2; exit 1; }
  printf '%s\n' "${text/"$1"/"$2"}" >"$file"
}
sum='current() + amount'
guard='Assert(txn.Sender == app.Creator, ErrCreator)'

fault counter none none
fault counter 'txn.Sender == app.Creator && ' ''
fault counter ' && !creator.Exists()' ''
fault counter 'creator = txn.Sender' 'creator = app.Address'
fault counter 'value = Encode(start)' 'value = Encode(uint256(0))'
fault counter 'return creator' 'return app.Address'
fault counter "$sum" 'amount'
fault counter "$sum" "$sum"$'\n\tAssert(amount != 0)'
fault counter 'value = Encode(next)' ''
fault counter 'Emit(Incremented{Caller: txn.Sender, Count: next})' ''
fault counter 'Caller: txn.Sender' 'Caller: app.Creator'
fault counter 'Count: next' 'Count: amount'
fault counter 'return next' 'return amount'
fault admin 'tx.Sender() == globals.CreatorAddress()' 'tx.Sender() != Zero() || globals.CreatorAddress() == Zero()'
fault admin '"not the creator"' '"not the owner"'
fault admin 'times++' 'times += 2'
fault admin 'return times' 'return times + 1'
fault issuer "$guard"$'\n\tAssert(coin' 'Assert(coin'
fault issuer 'Assert(coin == 0, "already created")' ''
fault issuer '1_000_000' '1_000_001'
fault issuer '6, "Example"' '7, "Example"'
fault issuer '"Example"' '"example"'
fault issuer '"EXM"' '"EXN"'
fault issuer 'coin = id' 'coin = id + 1'
fault issuer "$guard"$'\n\tasa' 'asa'
fault issuer 'to, amount)' 'txn.Sender, amount)'
fault issuer 'to, amount)' 'to, amount/2)'
fault bitmath 'bits.BitLength(x) - 1' 'bits.BitLength(x)'
fault bitmath $'Assert(x != 0)\n\treturn Narrow[uint256](bits.BitLength(x) - 1)' $'if x == 0 {\n\t\treturn 0\n\t}\n\treturn Narrow[uint256](bits.BitLength(x) - 1)'
fault bitmath 'bits.BitLength(low) - 1' 'bits.BitLength(low|x) - 1'
fault staged 'scratch.Store(slot, value)' 'scratch.Store(12, value)'
fault staged 'scratch.Load(stageCall, slot)' 'scratch.Load(0, slot)'
fault staged 'scratch.Load(stageCall, slot)' 'scratch.Load(stageCall, 12)'
fault wire 'A: a' 'A: 7'
fault wire 'B: b' 'B: txn.Sender'
fault tally "$sum" 'amount'
fault tally 'sum = Encode(next)' ''
fault tally 'return next' 'return amount'
fault tally 'return current()' 'return 0'
fault lowfee '1_000' '1_001'
fault lowfee '<=' '<'
# The compiler asks for these three decisions, so the copies declare them.
head=$'\nfunc Approve(argument bytes) bool {\n\tpreimage := Decode[bytes](argument)'
fault hashlock "allow=fee$head"$'\n\tlsig.NoClose()' "allow=fee,close$head"
fault hashlock "allow=fee$head"$'\n\tlsig.NoClose()\n\tlsig.NoRekey()' "allow=fee,rekey$head"$'\n\tlsig.NoClose()'
fault hashlock 'Decode[bytes](argument)' 'Extract(argument, 2, 11)'
fault hashlock 'Hash(sha256, preimage) == digest' 'len(preimage) != 0'
fault callone 'txn.ApplicationID == called && ' ''
fault callone 'txn.OnCompletion == tx.ActionNoOp' 'txn.OnCompletion != tx.ActionClearState'
head=$'\nfunc Approve() bool {'
fault callone "sign appl$head"$'\n\tlsig.NoRekey()' "sign appl allow=rekey$head"
fault callone '2_000' '2_001'
fault callone ' && txn.LastValid <= lastRound' ''
unpaid counter 'func Count() uint256'
unpaid counter 'func Owner() address'
unpaid counter 'func Increment(amount uint256) uint256'
unpaid admin 'func Calls() uint64'
unpaid admin 'func AdminOnly()'
unpaid issuer 'func AssetID() uint64'
unpaid issuer 'func Create() uint64'
unpaid issuer 'func Send(to address, amount uint64)'
unpaid bitmath 'func Msb(x uint256) uint256'
unpaid bitmath 'func Lsb(x uint256) uint256'
unpaid staged 'func Stage(value uint64)'
unpaid staged 'func Read(stageCall uint64) uint64'
fault wire 'nonpayable.Check()' $'if a != 1 {\n\t\tnonpayable.Check()\n\t}'
unpaid tally 'func Total() uint256'
unpaid tally 'func Add(amount uint256) uint256'
shared 'i != 0 && ' ''
shared ' && Group(i-1).Receiver == app.Address' ''
shared 'Amount == 0' 'Amount <= 1'
shared 'Group(i-1).Amount' 'Group(0).Amount'

try() { # name of a copy
  local contract=${1#*.} v log dir
  for v in 13 14; do
    dir="$out/faults/$1/$v" log="$out/faults/$1.$v"
    if ! build "$out/faults/$1/MIT/puya-sol-examples" "$dir" "$v" "$contract" >"$log" 2>&1; then
      echo "fault $1 does not compile: $(head -n 1 "$log")"
      return
    fi
    if GOAVM_ROOT="$out/faults/$1" check "$dir" "$v" "^TestPuyaSol\$/^$contract\$" >"$log" && [[ "$1" == 00.* ]]; then continue; fi
    # A crash or a refused build does not count.
    if ! grep -aq "DIFFERS $contract, " "$log" || grep -aq 'panic:' "$log"; then
      echo "fault $1 was not caught on AVM $v"
      return
    fi
  done
  if [[ "$1" == 00.* ]]; then echo "--- SAME: $1"; else echo "--- CAUGHT: $1: $(grep -aoE 'DIFFERS .*' "$log" | head -n 1 | cut -c1-120)"; fi
}
export -f try
printf '%s\n' "${faults[@]}" | xargs -P "${PUYASOL_JOBS:-2}" -I{} bash -c 'try "$1"' _ {} | tee "$out/verdicts"
grep -q '^--- SAME: 00' "$out/verdicts" || { echo 'the unchanged copy differs' >&2; exit 1; }
caught=$(grep -c '^--- CAUGHT' "$out/verdicts" || true)
echo "$caught of $((${#faults[@]} - 1)) broken copies caught on AVM 13 and on AVM 14"
[[ "$caught" == $((${#faults[@]} - 1)) ]]
