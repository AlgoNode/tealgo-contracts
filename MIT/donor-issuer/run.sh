# SPDX-License-Identifier: MIT
# Quotes DonorIssuer, Copyright (c) 2026 m-reynaldo35.
# License: MIT, see the file LICENSE.
#
# shellcheck shell=bash disable=SC2154
# Part of tests/run.sh: the builds of the port of DonorIssuer and broken copies of it.
build donor MIT/donor-issuer/issuer.go
older donor MIT/donor-issuer/issuer.go

port=MIT/donor-issuer/issuer test=TestM1DonorIssuer values=()
mutant mutant-donor-create 'txn.ApplicationID != 0' 'true'
mutant mutant-donor-more 'for n > 0 {' $'n++\n\t\tfor n > 0 {'
mutant mutant-donor-fee 'Fee: 0' 'Fee: itxn.DefaultFee()'
# The two differ only if the application itself has money.
settle
printf targets >"$out/build/mutant-donor-fee/scenario"
mutant mutant-donor-target 'ApplicationID: donor' 'ApplicationID: donor + n - n%2'
mutant mutant-donor-argument $'Btoi(txn.ApplicationArgs[0]), Btoi(txn.ApplicationArgs[1])' $'Btoi(txn.ApplicationArgs[0]), ExtractUint64(txn.ApplicationArgs[1], 0)'
mutant mutant-donor-action 'txn.ApplicationID != 0 {' $'txn.ApplicationID != 0 {\n\t\tAssert(txn.OnCompletion < 4)'
# Only the argument that is refused first differs.
mutant mutant-donor-order 'n, donor := Btoi(txn.ApplicationArgs[0]), Btoi(txn.ApplicationArgs[1])' 'donor, n := Btoi(txn.ApplicationArgs[1]), Btoi(txn.ApplicationArgs[0])'
