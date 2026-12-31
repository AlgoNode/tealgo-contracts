//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"crypto/sha256"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"

	tx "github.com/algorand/go-algorand/data/transactions"
)

// The library that both NTT contracts contain: roles and delayed upgrades.
const (
	folksComplete = "complete_contract_upgrade()void"
	folksDelay    = "update_min_upgrade_delay(uint64,uint64)void"
	folksSchedule = "schedule_contract_upgrade(byte[32],uint64)void"
	folksCancel   = "cancel_contract_upgrade()void"
	folksUpgrader = "upgradable_admin_role()byte[16]"
	folksMost     = "max_for_min_upgrade_delay()uint64"
	folksActive   = "get_active_min_upgrade_delay()uint64"
	folksGrant    = "grant_role(byte[16],address)void"
	folksRevoke   = "revoke_role(byte[16],address)void"
	folksRenounce = "renounce_role(byte[16])void"
	folksAdmin    = "default_admin_role()byte[16]"
	folksHas      = "has_role(byte[16],address)bool"
	folksAdminOf  = "get_role_admin(byte[16])byte[16]"

	folksTwoWeeks = 14 * 24 * 3600
)

// Roles of the library. They are the first halves of keccak256 digests.
var (
	folksZeros   = make([]byte, 16)
	folksUpgrade = unhex("cf8cd327b8a2e8e0512a396dba9f007b")
)

func folksEvent(signature string, parts ...[]byte) []byte {
	return slices.Concat(unhex(method(signature)), slices.Concat(parts...))
}

// ready leaves the boxes of the first accounts in the snapshot.
func (x *folks) ready(delay uint64) {
	x.t.Helper()
	x.runAt(0, "create", x.first(delay))
	x.good(x.pay(folksCreator, 20_000_000))
	x.good(x.begin(folksCreator, folksBoss))
	x.watchRoles()
}

// folksRefs names the boxes that a call of the library can use.
func (x *folks) folksRefs(from int, args ...[]byte) []tx.BoxRef {
	who := x.addrs[from]
	refs := []tx.BoxRef{{Name: []byte(folksHolder(folksZeros, who))}, {Name: []byte(folksHolder(folksUpgrade, who))}}
	if len(args) > 0 && len(args[0]) == 16 {
		role := args[0]
		refs = append(refs, tx.BoxRef{Name: append([]byte("role_"), role...)}, tx.BoxRef{Name: []byte(folksHolder(role, who))})
		if len(args) > 1 && len(args[1]) == 32 {
			refs = append(refs, tx.BoxRef{Name: slices.Concat([]byte("address_roles_"), role, args[1])})
		}
	}
	return refs
}

// folksNext is a program without checks, and the digest that schedules it.
func folksNext(x *world, size int) (pair, []byte) {
	body := ""
	for size > 0 {
		n := min(size, 4000)
		body += "pushbytes " + tealBytes(make([]byte, n))[5:] + "\npop\n"
		size -= n
	}
	p := pair{teal(x.t, version, body+"int 1"), teal(x.t, version, "int 1")}
	all := []byte("approval")
	for i, code := range [][]byte{p.approval, p.clear} {
		if i == 1 {
			all = append(all, "clear"...)
		}
		for part := range slices.Chunk(code, 4096) {
			sum := sha256.Sum256(part)
			all = append(all, sum[:]...)
		}
	}
	sum := sha256.Sum256(all)
	return p, sum[:]
}

func (x *folks) completes(from int, p pair) tx.Transaction {
	a := x.call(from, folksComplete)
	a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = tx.UpdateApplicationOC, p.approval, p.clear
	return a
}

// upgraded checks what a completed upgrade leaves, and goes on with a new
// contract. The tested program cannot come back, because the AVM refuses a
// lower version, and the original has version 11.
func (x *folks) upgraded(number uint64, delay uint64) {
	x.t.Helper()
	state := x.state()
	if _, left := state["scheduled_contract_upgrade"]; left || state["version"].Uint != number || state["is_initialised"].Uint != 0 {
		x.t.Fatalf("%s: after the upgrade %v", x.arm, state)
	}
	x.earlier, x.id, x.boxes = append(x.earlier, x.id), 0, nil
	x.ready(delay)
}

// folksCalls has every method of the library in a form that passes for the boss.
func (x *folks) folksCalls(from int) []tx.Transaction {
	who := x.addrs[folksHelper][:]
	return []tx.Transaction{
		x.call(from, folksDelay, word(5), word(x.now()+folksTwoWeeks)), x.call(from, folksSchedule, make([]byte, 32), word(x.now()+folksTwoWeeks)),
		x.call(from, folksCancel), x.call(from, folksUpgrader), x.call(from, folksMost), x.call(from, folksActive),
		x.call(from, folksGrant, x.roles[len(x.roles)-1], who), x.call(from, folksHas, x.roles[len(x.roles)-1], who),
		x.call(from, folksAdminOf, x.roles[len(x.roles)-1]), x.call(from, folksRevoke, x.roles[len(x.roles)-1], who),
		x.call(from, folksRenounce, x.roles[len(x.roles)-1]), x.call(from, folksAdmin),
	}
}

func folksScenarios(run func(name string, body func(x *folks))) {
	yes := slices.Concat([]byte(ok4), []byte{0x80})
	no := slices.Concat([]byte(ok4), []byte{0})

	run("library-roles", func(x *folks) {
		x.ready(0)
		boss, helper := x.addrs[folksBoss][:], x.addrs[folksHelper][:]
		role := x.roles[len(x.roles)-1]
		x.says(x.good(x.call(folksStranger, folksHas, folksZeros, boss)), yes)
		x.says(x.good(x.call(folksStranger, folksHas, folksUpgrade, boss)), yes)
		x.says(x.good(x.call(folksStranger, folksHas, role, helper)), no)
		x.says(x.good(x.call(folksStranger, folksAdminOf, role)), slices.Concat([]byte(ok4), folksZeros))
		x.says(x.good(x.call(folksStranger, folksAdmin)), slices.Concat([]byte(ok4), folksZeros))
		x.says(x.good(x.call(folksStranger, folksUpgrader)), slices.Concat([]byte(ok4), folksUpgrade))
		x.bad(x.call(folksHelper, folksGrant, role, helper))
		x.says(x.good(x.call(folksBoss, folksGrant, role, helper)), folksEvent("RoleGranted(byte[16],address,address)", role, helper, boss))
		if got := x.box(folksHolder(role, x.addrs[folksHelper])); string(got) != "\x80" {
			x.t.Fatalf("%s: role box %x", x.arm, got)
		}
		x.says(x.good(x.call(folksBoss, folksGrant, role, helper)))
		x.says(x.good(x.call(folksStranger, folksHas, role, helper)), yes)
		x.bad(x.call(folksHelper, folksRevoke, role, helper))
		x.says(x.good(x.call(folksHelper, folksRenounce, role)), folksEvent("RoleRevoked(byte[16],address,address)", role, helper, helper))
		x.says(x.good(x.call(folksHelper, folksRenounce, role)))
		x.good(x.call(folksBoss, folksGrant, role, helper))
		x.says(x.good(x.call(folksBoss, folksRevoke, role, helper)), folksEvent("RoleRevoked(byte[16],address,address)", role, helper, boss))
		x.says(x.good(x.call(folksBoss, folksRevoke, role, helper)))
		// The admin of all roles leaves. Nobody can grant any more.
		x.good(x.call(folksBoss, folksGrant, folksZeros, helper))
		x.good(x.call(folksBoss, folksRenounce, folksZeros))
		x.bad(x.call(folksBoss, folksGrant, role, boss))
		x.good(x.call(folksHelper, folksGrant, role, boss))
		x.good(x.call(folksHelper, folksRevoke, folksZeros, helper))
		x.bad(x.call(folksHelper, folksGrant, role, helper))
	})

	run("library-upgrade", func(x *folks) {
		x.ready(100)
		next, digest := folksNext(x.world, 5)
		large, largeDigest := folksNext(x.world, 4500)
		says := func(want uint64) {
			x.t.Helper()
			x.says(x.good(x.call(folksStranger, folksActive)), slices.Concat([]byte(ok4), word(want)))
		}
		says(100)
		x.says(x.good(x.call(folksStranger, folksMost)), slices.Concat([]byte(ok4), word(folksTwoWeeks)))
		x.bad(x.call(folksBoss, folksCancel))
		x.bad(x.completes(folksBoss, next))
		x.bad(x.call(folksStranger, folksSchedule, digest, word(x.now()+100)))
		x.bad(x.call(folksBoss, folksSchedule, digest, word(x.now()+99)))
		x.bad(x.call(folksBoss, folksSchedule, digest, word(0)))
		// Shorter waiting times also have to wait.
		x.bad(x.call(folksBoss, folksDelay, word(folksTwoWeeks+1), word(x.now()+200)))
		x.bad(x.call(folksBoss, folksDelay, word(20), word(x.now()+99)))
		at := x.now() + 100
		x.says(x.good(x.call(folksBoss, folksDelay, word(20), word(at))), folksEvent("MinimumUpgradeDelayChange(uint64,uint64)", word(20), word(at)))
		says(100)
		at = x.now() + 130
		x.good(x.call(folksBoss, folksDelay, word(30), word(at))) // before the first change
		for range 3 {
			x.until(x.now() + 10)
			x.bad(x.call(folksBoss, folksSchedule, digest, word(x.now()+99)))
		}
		x.until(at - 1)
		x.bad(x.call(folksBoss, folksSchedule, digest, word(at-1+99)))
		x.until(at)
		says(30)
		x.bad(x.call(folksBoss, folksSchedule, digest, word(x.now()+29)))
		// Schedule, replace and cancel.
		at = x.now() + 30
		x.says(x.good(x.call(folksBoss, folksSchedule, digest, word(at))), folksEvent("UpgradeScheduled(byte[32],uint64)", digest, word(at)))
		x.good(x.call(folksBoss, folksSchedule, make([]byte, 32), word(at+60)))
		x.bad(x.call(folksStranger, folksCancel))
		now := x.now()
		x.says(x.good(x.call(folksBoss, folksCancel)), folksEvent("UpgradeCancelled(byte[32],uint64)", make([]byte, 32), word(now)))
		x.bad(x.call(folksBoss, folksCancel))
		at = x.now() + 60
		x.good(x.call(folksBoss, folksSchedule, digest, word(at)))
		x.bad(x.completes(folksBoss, next))
		x.until(at - 1)
		x.bad(x.completes(folksBoss, next))
		x.until(at)
		x.bad(x.completes(folksStranger, next))
		x.bad(x.completes(folksBoss, large))
		x.bad(x.completes(folksBoss, pair{next.approval, next.approval}))
		wrong := x.completes(folksBoss, next)
		wrong.OnCompletion, wrong.ApprovalProgram, wrong.ClearStateProgram = tx.NoOpOC, nil, nil
		x.bad(wrong)
		x.says(x.good(x.completes(folksBoss, next)), folksEvent("UpgradeCompleted(byte[32],uint64)", digest, word(2)))
		x.upgraded(2, 0)
		x.good(x.call(folksBoss, folksSchedule, largeDigest, word(x.now()+30)))
		x.jump(40)
		x.says(x.good(x.completes(folksBoss, large)), folksEvent("UpgradeCompleted(byte[32],uint64)", largeDigest, word(2)))
		x.upgraded(2, 0)

		// The second version has to be initialised, by the creator alone.
		x.seed(map[string]any{"is_initialised": uint64(0), "version": uint64(2), "min_upgrade_delay": words(100, 30, at)},
			map[string]string{folksHolder(folksUpgrade, x.addrs[folksBoss]): "\x80", folksHolder(folksZeros, x.addrs[folksBoss]): "\x80"})
		for _, a := range x.folksCalls(folksBoss) {
			x.step(a)
		}
		x.bad(x.completes(folksBoss, next))
		x.bad(x.begin(folksBoss, folksBoss))
		x.good(x.begin(folksCreator, folksHelper))
		x.bad(x.begin(folksCreator, folksHelper))
		// Both have the roles now. The third version comes from the first boss.
		x.good(x.call(folksHelper, folksSchedule, digest, word(x.now()+30)))
		x.jump(30)
		x.says(x.good(x.completes(folksBoss, next)), folksEvent("UpgradeCompleted(byte[32],uint64)", digest, word(3)))
	})

	// The digest and the pages of programs whose size is near a page.
	run("library-pages", func(x *folks) {
		x.ready(0)
		for _, size := range []int{0, 4080, 4086, 4087, 4088, 4089, 4090, 4100, 7000} {
			next, digest := folksNext(x.world, size)
			x.good(x.call(folksBoss, folksSchedule, digest, word(x.now())))
			x.good(x.completes(folksBoss, next))
			x.upgraded(2, 0)
		}
	})

	run("library-forms", func(x *folks) {
		x.ready(1)
		x.bad(x.app(folksBoss, ""))
		x.bad(x.app(folksBoss, "deadbeef"))
		x.bad(x.app(folksBoss, "deadbeef00"))
		create := x.first(5)
		x.good(x.call(folksBoss, folksSchedule, make([]byte, 32), word(x.now()+5)))
		for _, a := range x.folksCalls(folksBoss) {
			x.tries(create, a)
		}
		next, digest := folksNext(x.world, 5)
		x.good(x.call(folksBoss, folksSchedule, digest, word(x.now()+1)))
		x.jump(2)
		for _, from := range []int{folksCreator, folksHelper, folksStranger} {
			for _, a := range x.folksCalls(from) {
				x.step(a)
			}
			x.bad(x.completes(from, next))
		}
		x.tries(create, x.completes(folksBoss, next)) // with other arguments behind it passes
		x.upgraded(2, 0)
	})

	// Without references, and with a role box that no method can make.
	run("library-references", func(x *folks) {
		x.ready(0)
		next, digest := folksNext(x.world, 5)
		x.good(x.call(folksBoss, folksSchedule, digest, word(x.now())))
		for _, a := range append(x.folksCalls(folksBoss), x.completes(folksBoss, next)) {
			for i := range a.Boxes {
				b := a
				b.Boxes = slices.Clone(a.Boxes)
				b.Boxes[i].Name = []byte("other")
				if x.step(b) && b.OnCompletion != tx.NoOpOC {
					x.upgraded(2, 0)
					x.good(x.call(folksBoss, folksSchedule, digest, word(x.now())))
				}
			}
		}
	})

	// Boxes and values that only an earlier program could have written.
	run("library-stored", func(x *folks) {
		role := x.roles[len(x.roles)-1]
		x.seed(map[string]any{"is_initialised": uint64(1), "version": uint64(math.MaxUint64), "min_upgrade_delay": words(3, folksTwoWeeks, math.MaxUint64)},
			map[string]string{"role_" + string(role): string(folksUpgrade), folksHolder(folksUpgrade, x.addrs[folksHelper]): "\x80", folksHolder(folksZeros, x.addrs[folksBoss]): "\x80"})
		x.says(x.good(x.call(folksStranger, folksAdminOf, role)), slices.Concat([]byte(ok4), folksUpgrade))
		x.bad(x.call(folksBoss, folksGrant, role, x.addrs[folksBoss][:]))
		x.good(x.call(folksHelper, folksGrant, role, x.addrs[folksBoss][:]))
		x.bad(x.call(folksBoss, folksRevoke, role, x.addrs[folksBoss][:]))
		x.good(x.call(folksHelper, folksRevoke, role, x.addrs[folksBoss][:]))
		// The version cannot grow any more.
		next, digest := folksNext(x.world, 5)
		x.good(x.call(folksHelper, folksSchedule, digest, word(x.now()+3)))
		x.jump(3)
		x.bad(x.completes(folksHelper, next))
	})

	for seed := range uint64(3) {
		run(fmt.Sprint("library-random-", seed), func(x *folks) {
			x.ready(50)
			r := rand.New(rand.NewPCG(seed, 110))
			next, digest := folksNext(x.world, 5)
			near := func(n uint64) uint64 { return n - 1 + r.Uint64N(3) }
			for range 150 {
				from := r.IntN(folksStranger + 1)
				if r.IntN(3) > 0 {
					from = folksBoss
				}
				role, who := x.roles[r.IntN(len(x.roles))], x.addrs[r.IntN(folksStranger+1)][:]
				switch r.IntN(9) {
				case 0, 1:
					x.step(x.call(from, folksGrant, role, who))
				case 2:
					x.step(x.call(from, folksRevoke, role, who))
				case 3:
					if from != folksBoss {
						x.step(x.call(from, folksRenounce, role))
					}
				case 4:
					x.step(x.call(from, folksHas, role, who))
				case 5:
					x.step(x.call(from, folksDelay, word(r.Uint64N(120)), word(near(x.now()+r.Uint64N(120)))))
				case 6:
					x.step(x.call(from, folksSchedule, digest, word(near(x.now()+r.Uint64N(120)))))
				case 7:
					if x.jump(r.Uint64N(20)); r.IntN(4) == 0 {
						x.step(x.call(from, folksCancel))
					}
				case 8:
					if x.step(x.completes(from, next)) {
						x.upgraded(2, 50)
					}
				}
				x.step(x.call(folksStranger, folksActive))
			}
		})
	}
}
