# shellcheck shell=bash disable=SC2034
# SPDX-License-Identifier: AGPL-3.0-only
# Derived from algorandfoundation/xgov-beta-sc, tags v1.0.0, v2.0.0, v3.0.0 and
# council-v1.1.2-mainnet. Copyright Algorand Foundation, the author that its
# pyproject.toml names. License: GNU Affero General Public License version 3
# (AGPL-3.0), see the file LICENSE. Changed on 2026-12-28: new list of broken copies.
#
# Part of run.sh: name, scenario that must fail, old and new text.
common() { # changes that fit two or three releases
  mutant deadline times 'global.LatestTimestamp-proposal.VoteOpenedAt <= VotingTime' 'global.LatestTimestamp-proposal.VoteOpenedAt < VotingTime'
  mutant rounding open 'more*(amount-least)/span' 'more/span*(amount-least)'
  mutant majority scrutiny 'proposal.Approvals > proposal.Rejections }' 'proposal.Approvals >= proposal.Rejections }'
  mutant totals votes 'TotalApprovals:  Narrow[uint32](proposal.Approvals)' 'TotalApprovals:  Narrow[uint32](proposal.Nulls)'
  mutant box votes $'\tunassign(who, votes)\n\tEmit' $'\tEmit'
}
port=v3
common
mutant boycott scrutiny 'proposal.Voted-boycotted >= least' 'proposal.Voted >= least'
mutant deposit open 'Group(payment).Amount == deposit' 'Group(payment).Amount >= deposit'
mutant spare life-0-funded 'proposal.Balance()-MinBalance(app.Address)' 'proposal.Balance()-100_000'
mutant absentee removal $'\t\tif !exists {\n\t\t\treturn proposal.UnknownVoter\n\t\t}\n\t\tunassign(' $'\t\tif !exists {\n\t\t\tcontinue\n\t\t}\n\t\tunassign('
mutant twice life-0-funded $'\tSend(to, Locked)\n\tLocked = 0' $'\tSend(to, Locked)'
mutant append metadata 'BoxReplace(metadata, size, part)' 'BoxReplace(metadata, 0, part)'
mutant group groups 'sameMethod(i)' 'sameMethod(i - 1)'
mutant order senders-2 $'\tproposal.ByDaemon()\n\tAssert(proposal.Status == proposal.Submitted, proposal.ErrStatus)\n\tproposal.OnlyThisMethod()\n\tfor at := 0; at < len(voters); at += 40' $'\tAssert(proposal.Status == proposal.Submitted, proposal.ErrStatus)\n\tproposal.ByDaemon()\n\tproposal.OnlyThisMethod()\n\tfor at := 0; at < len(voters); at += 40'
port=v2
common
mutant limit votes 'if yes+no > votes' 'if yes+no >= votes'
mutant flag metadata 'later.Upload(part, txn.ApplicationArgs[2] != "\x00")' 'later.Upload(part, later.Flag(2))'
mutant committee create $'\tif proposal.Committee == "" {\n\t\treturn noCommittee\n\t}\n' ''
mutant anyone senders-2 'Assert(proposal.Finalized == 0, proposal.ErrStatus)' ''
mutant rejected removal ' && now != proposal.Rejected {' ' {'
mutant left removal 'Assert(Assigned == 0, "voters are left")' ''
port=v1
mutant again votes $'\tif GetBit(box, 64) == 1 {\n\t\treturn votedBefore\n\t}\n' ''
mutant mark votes 'Itob(votes)+"\x80"' 'Itob(votes)+"\x01"'
mutant category open 'large uint64 = 33' 'large uint64 = 30'
mutant setting settings-8 $'\tif !exists {\n\t\treturn noSetting\n\t}\n\tif !running {' $'\tAssert(exists, proposal.ErrSetting)\n\tif !running {'
mutant members create $'\t\treturn noMembers' $'\t\treturn noVotes'
mutant weighted terms 'total >= leastVotes' 'total > leastVotes'
mutant share terms 'share * proposal.MemberVotes / proposal.Whole' 'share / proposal.Whole * proposal.MemberVotes'
mutant refund life-0-funded $'\tproposal.Status = proposal.Funded\n\tproposal.Release(AsAddress(proposal.Proposer))' $'\tproposal.Status = proposal.Funded'
mutant stamp life-0-funded $'\tproposal.SubmittedAt = global.LatestTimestamp\n' ''
mutant length metadata 'BoxResize(metadata, size+added)' 'BoxResize(metadata, size+len(part))'
mutant padding forms-14 'func count() uint64 { return ExtractUint16(txn.ApplicationArgs[1], 0) }' 'func count() uint64 { return (len(txn.ApplicationArgs[1]) - 2) / 32 }'
mutant over removal 'case proposal.Funded, proposal.Blocked, proposal.Rejected:' 'case proposal.Blocked, proposal.Rejected:'
port=council
mutant half majority-4 'members/2 + 1' '(members + 1) / 2'
mutant side majority-3 '.Review(against >= majority)' '.Review(against > majority)'
mutant larger majority-3 'max(votes+1-against, against)' 'max(votes-against, against)'
mutant again collected $'\t\tAssert(other[:32] != mine[:32], "voted before")\n' ''
mutant raw life 'AddressBytes(txn.Sender) + txn.ApplicationArgs[2]' 'AddressBytes(txn.Sender) + SetBit("\x00", 0, GetBit(txn.ApplicationArgs[2], 0))'
mutant kept life $'.Review(against >= majority)\n\t\t_ = BoxDelete(name)' $'.Review(against >= majority)'
mutant ask stored-3 $'\t\tRegistry{ApplicationID: registry, Fee: 0}.Is_proposal(id)\n' ''
mutant clerk senders-1 $'\tby("committee_manager")\n\t_, exists := BoxLen(name)\n\tAssert(!exists' $'\tby("xgov_manager")\n\t_, exists := BoxLen(name)\n\tAssert(!exists'
mutant left life $'\tmembers--\n' ''
mutant status stored-3 'CellUint(status) == approved' 'CellUint(status) >= approved'
mutant free create 'Assert(id != 0, "no Registry")' ''
