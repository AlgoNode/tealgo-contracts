// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../../../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/arc58/plugins/revenue-manager/contract.algo.ts,
// utils/base-contracts/base.ts and utils/functions.ts,
// github.com/akita-protocol/akita-sc at
// e3d62ae942f15ee9446154f20007688966767ddc (REVISION=1) and
// a3de927c4df612a94b9e46af3a3f645398b3f87d (REVISION=2).
// Changed on 2026-12-27: rewritten in TealGo.

// Package revenue is the RevenueManagerPlugin. It splits what arrives in an
// escrow of a wallet among receivers. A disbursement has three steps, and each
// of the last two can take several calls: start, allocate every asset, and
// remove the marks of the allocated assets. The second revision accepts wallets
// of the Akita factory only, keeps a list of the assets of an escrow, and can
// take over an escrow from an older manager.
//
//tealgo:package
package revenue

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/arg"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/common"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/dao"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/inner"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/wallet"
import "tealgo/ledger"

var version = Global[bytes]("version")

// Akita is the application of the DAO.
var Akita = Global[uint64]("akita_dao")

// The boxes. All but the marks have the wallet and the name of the escrow in
// their names.
const (
	escrows bytes = "e" // the escrow, see below
	splits  bytes = "s" // its receivers
	refs    bytes = "r" // or the application and key that have them
	managed bytes = "m" // an asset of the escrow
	marks   bytes = "a" // an asset that is allocated in this disbursement
)

// Escrow is what the first box has. The source may opt the escrow in to assets.
type Escrow struct {
	Source       address
	Allocatable  bool
	OptinAllowed bool
	Optins       uint64
	Phase        uint8
	Counter      uint64 // of assets that are allocated, or not cleaned up
	Last         uint64 // start of the day of the last disbursement
	Created      uint64
}

// The places in its 66 bytes. The programs read and write single fields.
const (
	allocatable  = 256 // a bit
	optinAllowed = 257 // a bit
	optins       = 33
	phase        = 41
	counter      = 42
	last         = 50
	created      = 58
	escrowSize   = 66
)

// The phases.
const (
	idle         bytes = "\x00"
	allocation   bytes = "\x14"
	finalization bytes = "\x1e"
)

// The ways to split.
const (
	flat       = 10
	percentage = 20
	remainder  = 30
)

// Percentages have three decimals.
const divisor = 100_000

const maxName = 43
const maxSplits = 10

var (
	badWallet      = errors.Logged("IWAL", "not a smart wallet")
	noEscrow       = errors.Logged("NESC", "no such escrow")
	longName       = errors.Logged("ENLG", "name is too long")
	forbidden      = errors.Logged("FORB", "not allowed")
	noAssets       = errors.Logged("ALEM", "no assets")
	badPayment     = errors.Logged("IPAY", "wrong payment")
	notManaged     = errors.Logged("NRES", "escrow is not managed")
	isManaged      = errors.Logged("ERES", "escrow is managed already")
	noOptIns       = errors.Logged("NESO", "escrow takes no assets")
	notIdle        = errors.Logged("ENID", "escrow is not idle")
	badAsset       = errors.Logged("IAST", "wrong asset")
	registered     = errors.Logged("AARG", "asset is registered already")
	notRegistered  = errors.Logged("ANRG", "asset is not registered")
	joined         = errors.Logged("AOPT", "asset is joined already")
	notControlled  = errors.Logged("CAME", "not the account of the escrow")
	notAllocatable = errors.Logged("ENAL", "nothing to allocate")
	notReady       = errors.Logged("ENRD", "too early")
	notAllocating  = errors.Logged("ENAP", "escrow is not allocating")
	notFinalizing  = errors.Logged("ENFP", "escrow is not finalizing")
	tooManyAssets  = errors.Logged("TMAS", "too many assets")
	allocated      = errors.Logged("AALA", "asset is allocated already")
	notAllocated   = errors.Logged("ANAL", "asset is not allocated")
	overAllocation = errors.Logged("OVAL", "more than there is")
	badMigration   = errors.Logged("IMMD", "wrong times")
	badCount       = errors.Logged("MACM", "wrong number of assets")
	noReceiver     = errors.Logged("RNES", "no such receiver")
	noSplits       = errors.Logged("SPEM", "no splits")
	manySplits     = errors.Logged("SPGT", "too many splits")
	splitsOrRef    = errors.Logged("SPOR", "splits or a reference")
	badRef         = errors.Logged("ISRF", "wrong reference")
	noRef          = errors.Logged("NSRF", "no such reference")
	badType        = errors.Logged("ISPT", "wrong kind of split")
	noValue        = errors.Logged("SPVR", "split without a value")
	notLast        = errors.Logged("RMLT", "the remainder is not last")
	notZero        = errors.Logged("RMVZ", "the remainder has a value")
	over100        = errors.Logged("PCGT", "more than 100 percent")
	nothingLeft    = errors.Logged("PCRM", "nothing left for the remainder")
	noRemainder    = errors.Logged("FPRM", "no remainder")
	under100       = errors.Logged("SPTR", "less than 100 percent")
	notDAO         = errors.Logged("NDAO", "not the DAO")
)

func Create(text bytes, akita uint64) {
	version = text
	Akita = akita
}

func UpdateAkitaDAO(id uint64) {
	Assert(txn.Sender == dao.Home(dao.Wallet(Akita)), notDAO)
	Akita = id
}

// keyOf names an escrow, as a (uint64,string) of the wallet and its name.
func keyOf(id uint64, name bytes) bytes { return Itob(id) + "\x00\x0a" + arg.Counted(name) }

// managedBox names an asset of an escrow, as a (uint64,string,uint64).
func managedBox(id uint64, name bytes, coin uint64) bytes {
	return managed + Itob(id) + "\x00\x12" + Itob(coin) + arg.Counted(name)
}

// number is the uint64 of a box at a place.
func number(box bytes, at uint64) uint64 { return ExtractUint64(common.Read(box), at) }

// checkWallet wants a wallet of the factory of this DAO.
func checkWallet(id uint64) {
	if common.Revision == 1 {
		return
	}
	factory := dao.Listed(Akita, dao.Apps, 11)
	own, known := OtherGlobalRaw(id, "akita_dao")
	maker, made := OtherGlobalRaw(id, "factory_app")
	Assert(known && CellUint(own) == Akita && made && CellUint(maker) == factory && creator(id) == dao.Home(factory), badWallet)
}

func creator(id uint64) address {
	who, found := AppParam(id, AppCreator)
	Assert(found, "application exists")
	return who
}

func checkName(name bytes) {
	Assert(name != "", noEscrow)
	if common.Revision == 2 {
		Assert(len(name) <= maxName, longName)
	}
}

// current is the name of the escrow that the wallet has lent.
func current(id uint64) bytes {
	plugin, _ := OtherGlobalRaw(id, "current_plugin") // (uint64,address,string)
	raw := CellBytes(plugin)
	return raw[ExtractUint16(raw, 40):][2:]
}

func stored(id uint64, key bytes) address {
	who, _ := OtherGlobalRaw(id, key)
	return AsAddress(CellBytes(who))
}

// borrowed is the account that the wallet lends now. It has to be rekeyed to
// this application if it is controlled.
func borrowed(id uint64, controlled bool) bytes {
	who, known := OtherGlobalRaw(id, wallet.Spending)
	if controlled {
		Assert(known, forbidden)
		checkControl(AsAddress(CellBytes(who)))
	}
	return CellBytes(who)
}

// checkControl wants an account that is rekeyed to this application.
func checkControl(who address) {
	auth, funded := AccountParam(who, AcctAuthAddr)
	Assert(funded, "account exists")
	Assert(auth == app.Address, forbidden)
}

// lookup asks a wallet for the account of an escrow, or the zero address.
func lookup(id uint64, name bytes) address {
	result := inner.Ask(id, Selector("arc58_getEscrows(string[])(uint64,address,bool)[]"), inner.One(name))
	Assert(ExtractUint16(result, 0)*41+2 == len(result), "length of the result")
	return AsAddress(result[10:42])
}

func named(id uint64, name bytes) address {
	who := lookup(id, name)
	Assert(who != Zero(), noEscrow)
	return who
}

// namedApp asks a wallet of the first revision, which knows an escrow by its
// application.
func namedApp(id uint64, name bytes) bytes {
	result := inner.Ask(id, Selector("arc58_getEscrows(string[])(uint64,bool)[]"), inner.One(name))
	Assert(ExtractUint16(result, 0)*9+2 == len(result), "length of the result")
	return result
}

// lent checks that the wallet has lent this escrow. It returns the name and the
// account of the escrow, and what stands for it in the names of the marks: its
// account, or its application in the first revision.
func lent(id uint64, controlled bool) (bytes, address, bytes) {
	checkWallet(id)
	name := current(id)
	checkName(name)
	if common.Revision == 1 {
		escrow := ExtractUint64(namedApp(id, name), 2)
		Assert(escrow != 0, "escrow exists")
		who := borrowed(id, controlled)
		Assert(AddressBytes(dao.Home(escrow)) == who, notControlled)
		return name, AsAddress(who), Itob(escrow)
	}
	home := named(id, name)
	who := borrowed(id, true)
	Assert(who == AddressBytes(home), notControlled)
	return name, AsAddress(who), AddressBytes(home)
}

// Splits is a list of ((uint64,string),uint8,uint64), the receivers with a
// wallet and the name of an escrow, the way and the value.
func Splits(i uint64) bytes {
	raw := txn.ApplicationArgs[i]
	all := raw[2:]
	count := ExtractUint16(raw, 0)
	next := count * 2
	for n := range count {
		Assert(ExtractUint16(all, n*2) == next, "place of a split")
		one := all[next:]
		Assert(ExtractUint16(one, 0) == 11, "place of the receiver")
		Assert(ExtractUint16(one, 19) == 10, "place of the name")
		next += 23 + ExtractUint16(one, 21)
	}
	Assert(next == len(all), "length of the splits")
	return raw
}

// Ref is a (uint64,byte[]), an application and the key of its splits.
func Ref(i uint64) bytes {
	raw := txn.ApplicationArgs[i]
	Assert(ExtractUint16(raw, 8) == 10, "place of the key")
	Assert(ExtractUint16(raw, 10)+12 == len(raw), "count of the key")
	return raw
}

// Info is an escrow as an argument.
func Info(i uint64) bytes {
	raw := txn.ApplicationArgs[i]
	Assert(len(raw) == escrowSize, "length of an escrow")
	return raw
}

// split is one of the splits.
func split(list bytes, i uint64) bytes {
	all := list[2:]
	end := len(all)
	if i+1 < ExtractUint16(list, 0) {
		end = ExtractUint16(all, i*2+2)
	}
	return all[ExtractUint16(all, i*2):end]
}

// receiver is the (uint64,string) of a split.
func receiver(one bytes) bytes { return one[ExtractUint16(one, 0):] }

// receiverName is the name in a receiver, with its count.
func receiverName(to bytes) bytes { return to[ExtractUint16(to, 8):] }

// checkReceiver wants a wallet, and the escrow if there is a name.
func checkReceiver(to bytes) {
	id := ExtractUint64(to, 0)
	checkWallet(id)
	name := receiverName(to)[2:]
	if name != "" {
		Assert(lookup(id, name) != Zero(), noReceiver)
	}
}

// receiverAccount is where a split goes: an escrow, or the account that the
// wallet controls.
func receiverAccount(to bytes) address {
	id := ExtractUint64(to, 0)
	checkWallet(id)
	name := receiverName(to)[2:]
	if name == "" {
		return stored(id, "controlled_address")
	}
	who := lookup(id, name)
	Assert(who != Zero(), noReceiver)
	return who
}

// referenced reads the splits that another application stores.
func referenced(ref bytes) bytes {
	id, key := ExtractUint64(ref, 0), ref[ExtractUint16(ref, 8):][2:]
	if common.Revision == 2 {
		Assert(id != 0 && len(key) > 0, badRef)
	}
	list, there := OtherGlobalRaw(id, key)
	Assert(there, noRef)
	return CellBytes(list)
}

// checkSplits wants splits that use up everything.
func checkSplits(list bytes) {
	count := ExtractUint16(list, 0)
	Assert(count > 0, noSplits)
	Assert(count <= maxSplits, manySplits)
}

func checkEach(list bytes) {
	total, hasRemainder, hasFlat := 0, false, false
	count := ExtractUint16(list, 0)
	for i := range count {
		one := split(list, i)
		kind, value := uint64(one[2]), ExtractUint64(one, 3)
		if common.Revision == 2 {
			Assert(kind == percentage || kind == flat || kind == remainder, badType)
			checkReceiver(receiver(one))
		}
		Assert(value > 0 || kind == remainder, noValue)
		switch kind {
		case percentage:
			total += value
		case flat:
			hasFlat = true
		case remainder:
			Assert(i == count-1, notLast)
			if common.Revision == 2 {
				Assert(value == 0, notZero)
			}
			hasRemainder = true
		}
	}
	Assert(total <= divisor, over100)
	Assert(total != divisor || !hasRemainder, nothingLeft)
	if common.Revision == 1 {
		Assert(!hasFlat || hasRemainder || total == 0 || total == divisor, noRemainder)
		Assert(hasRemainder || total == divisor || total == 0 && hasFlat, under100)
	} else {
		Assert(!hasFlat || hasRemainder, noRemainder)
		Assert(hasRemainder || total == divisor, under100)
	}
}

// OptIn opts the escrow in to assets, for its source or an application that
// the source has created.
func OptIn(id uint64, back bool, assets bytes, payment uint64) {
	checkWallet(id)
	name := current(id)
	checkName(name)
	raw := borrowed(id, common.Revision == 2)
	count := ExtractUint16(assets, 0)
	if common.Revision == 2 {
		Assert(count > 0, noAssets)
	}
	Assert(AddressBytes(Group(payment).Receiver) == raw, badPayment)
	who := AsAddress(raw)
	Assert(Group(payment).Amount >= global.AssetOptInMinBalance*count, badPayment)
	box := escrows + keyOf(id, name)
	Assert(common.Exists(box), notManaged)
	escrow := common.Read(box)
	source := AsAddress(escrow[:32])
	index, _ := OtherGlobalRaw(id, "rekey_index")
	initiator := Group(CellUint(index)).Sender
	child := app.CallerID != 0 && creator(app.CallerID) == source
	Assert(child || source == initiator, forbidden)
	Assert(GetBit(escrow, optinAllowed) != 0, noOptIns)
	if common.Revision == 2 {
		Assert(escrow[phase:phase+1] == idle, notIdle)
	}
	for i := range count {
		coin := ExtractUint64(assets, 2+i*8)
		mark := managedBox(id, name, coin)
		if common.Revision == 2 {
			Assert(coin != 0, badAsset)
			Assert(!common.Exists(mark), registered)
		}
		_, there := Holding(who, coin, AssetBalance)
		Assert(!there, joined)
		itxn.Submit(itxn.AssetTransfer{
			RekeyTo:  wallet.Back(back && i == count-1, id),
			Asset:    coin,
			Amount:   0,
			Receiver: who,
			Sender:   who,
			Fee:      0,
		})
		if common.Revision == 2 {
			_ = BoxCreate(mark, 0)
		}
	}
	BoxReplace(box, optins, Itob(number(box, optins)+count))
}

// register checks what every new escrow needs and returns its key.
func register(id uint64, name bytes) bytes {
	checkWallet(id)
	_ = borrowed(id, true)
	if common.Revision == 2 {
		checkName(name)
	}
	return keyOf(id, name)
}

func checkNew(key bytes) { Assert(!common.Exists(escrows+key), isManaged) }

// fresh is an escrow that has never been disbursed.
func fresh(source address, allocates bool, optIns bool) bytes {
	return Encode(Escrow{Source: source, Allocatable: allocates, OptinAllowed: optIns, Created: global.LatestTimestamp})
}

func NewReceiveEscrow(id uint64, back bool, name bytes, source address, allocates bool, optIns bool, list bytes) {
	key := register(id, name)
	if common.Revision == 2 {
		_ = named(id, name)
		checkNew(key)
	}
	checkSplits(list)
	made := fresh(source, allocates, optIns)
	if common.Revision == 1 {
		BoxPut(escrows+key, made)
	}
	checkEach(list)
	if common.Revision == 2 {
		BoxPut(escrows+key, made)
	}
	common.Replace(splits+key, list)
	wallet.HandBack(back, id)
}

// NewReceiveEscrowWithRef leaves the splits to another application, so they can
// change later. The first revision does not look at them here.
func NewReceiveEscrowWithRef(id uint64, back bool, name bytes, source address, allocates bool, optIns bool, ref bytes) {
	key := register(id, name)
	if common.Revision == 2 {
		_ = named(id, name)
		checkNew(key)
		list := referenced(ref)
		checkSplits(list)
		checkEach(list)
	}
	BoxPut(escrows+key, fresh(source, allocates, optIns))
	common.Replace(refs+key, ref)
	wallet.HandBack(back, id)
}

// MigrateReceiveEscrow takes over an idle escrow with its history. It has
// either splits or a reference to them.
func MigrateReceiveEscrow(id uint64, back bool, name bytes, escrow bytes, assets bytes, list bytes, ref bytes, useRef bool) {
	key := register(id, name)
	checkNew(key)
	home := named(id, name)
	now := global.LatestTimestamp
	made := ExtractUint64(escrow, created)
	count := ExtractUint16(assets, 0)
	Assert(escrow[phase:phase+1] == idle && ExtractUint64(escrow, counter) == 0, notIdle)
	Assert(made > 0 && made <= now && ExtractUint64(escrow, last) <= now, badMigration)
	Assert(ExtractUint64(escrow, optins) == count, badCount)
	if useRef {
		Assert(ExtractUint16(list, 0) == 0, splitsOrRef)
		found := referenced(ref)
		checkSplits(found)
		checkEach(found)
		common.Replace(refs+key, ref)
	} else {
		Assert(ExtractUint64(ref, 0) == 0 && len(ref) == 12, splitsOrRef)
		checkSplits(list)
		checkEach(list)
		common.Replace(splits+key, list)
	}
	for i := range count {
		coin := ExtractUint64(assets, 2+i*8)
		mark := managedBox(id, name, coin)
		Assert(coin != 0, badAsset)
		Assert(!common.Exists(mark), registered)
		_, there := Holding(home, coin, AssetBalance)
		Assert(there, badAsset)
		_ = BoxCreate(mark, 0)
	}
	BoxPut(escrows+key, escrow)
	wallet.HandBack(back, id)
}

// StartEscrowDisbursement begins a disbursement, once in every day that is
// counted from the creation of the escrow.
func StartEscrowDisbursement(id uint64, back bool) {
	name, _, _ := lent(id, true)
	box := escrows + keyOf(id, name)
	if common.Revision == 1 {
		Assert(common.Exists(box), noEscrow)
	} else {
		Assert(common.Exists(box), notManaged)
	}
	escrow := common.Read(box)
	Assert(escrow[phase:phase+1] == idle, notIdle)
	if common.Revision == 2 {
		Assert(ExtractUint64(escrow, counter) == 0, notIdle)
	}
	Assert(GetBit(escrow, allocatable) != 0, notAllocatable)
	now := global.LatestTimestamp
	window := now - (now-ExtractUint64(escrow, created))%ledger.Day
	Assert(window > ExtractUint64(escrow, last), notReady)
	BoxReplace(box, phase, allocation)
	BoxReplace(box, last, Itob(window))
	wallet.HandBack(back, id)
}

// ProcessEscrowAllocation pays out all of the escrow in these assets. Asset 0
// is Algo.
func ProcessEscrowAllocation(id uint64, back bool, ids bytes) {
	name, who, marker := lent(id, false)
	key := keyOf(id, name)
	box := escrows + key
	if common.Revision == 2 {
		Assert(common.Exists(box), notManaged)
	}
	escrow := common.Read(box)
	Assert(escrow[phase:phase+1] == allocation, notAllocating)
	count := ExtractUint16(ids, 0)
	done := 0
	total := ExtractUint64(escrow, optins) + 1
	if common.Revision == 2 {
		done = ExtractUint64(escrow, counter) + count
		Assert(count > 0, noAssets)
		Assert(done <= total, tooManyAssets)
	}
	list := ""
	if common.Exists(splits + key) {
		list = common.Read(splits + key)
	} else {
		Assert(common.Exists(refs+key), splitsOrRef)
		list = referenced(common.Read(refs + key))
	}
	checkSplits(list)
	checkEach(list)
	for i := range count {
		coin := ExtractUint64(ids, 2+i*8)
		mark := marks + marker + Itob(coin)
		Assert(!common.Exists(mark), allocated)
		if common.Revision == 2 && coin != 0 {
			Assert(common.Exists(managedBox(id, name, coin)), notRegistered)
		}
		allocate(who, coin, list)
		_ = BoxCreate(mark, 0)
	}
	if common.Revision == 1 {
		done = number(box, counter) + count
	}
	BoxReplace(box, counter, Itob(number(box, counter)+count))
	if done == total {
		BoxReplace(box, phase, finalization)
	}
	wallet.HandBack(back, id)
}

func available(who address, coin uint64) uint64 {
	if coin == 0 {
		least, funded := AccountParam(who, AcctMinBalance)
		Assert(funded, "account exists")
		return Balance(who) - least
	}
	balance, there := Holding(who, coin, AssetBalance)
	Assert(there, badAsset)
	return balance
}

// allocate splits the balance in one asset. In the second revision the last
// percentage gets what rounding has left, and nobody gets an empty payment.
func allocate(who address, coin uint64, list bytes) {
	balance := available(who, coin)
	left := balance
	count := ExtractUint16(list, 0)
	for i := range count {
		one := split(list, i)
		kind, value := uint64(one[2]), ExtractUint64(one, 3)
		to := receiver(one)
		home := Zero()
		if common.Revision == 1 {
			home = firstAccount(to)
			follow(coin, to, home)
		}
		amount := 0
		switch kind {
		case flat:
			amount = value
		case percentage:
			if common.Revision == 2 && i == count-1 {
				amount = left
			} else {
				Assert(value <= divisor, "percentage")
				amount = MulDiv(balance, value, divisor)
			}
		case remainder:
			amount = left
		}
		Assert(amount <= left, overAllocation)
		left -= amount
		if common.Revision == 2 {
			if amount == 0 {
				continue
			}
			home = receiverAccount(to)
			follow(coin, to, home)
		}
		if coin == 0 {
			itxn.Submit(itxn.Payment{Amount: amount, Receiver: home, Sender: who, Fee: 0})
		} else {
			itxn.Submit(itxn.AssetTransfer{Asset: coin, Amount: amount, Receiver: home, Sender: who, Fee: 0})
		}
	}
}

// firstAccount is receiverAccount of the first revision, which asks the wallet
// even if there is no name.
func firstAccount(to bytes) address {
	id, name := ExtractUint64(to, 0), receiverName(to)[2:]
	result := namedApp(id, name)
	if name == "" {
		return stored(id, "controlled_address")
	}
	return dao.Home(ExtractUint64(result, 2))
}

// follow opts a receiver in to an asset with the plugin for it. The wallet of
// the receiver lends it the account in the same group.
func follow(coin uint64, to bytes, home address) {
	if coin == 0 {
		return
	}
	if _, there := Holding(home, coin, AssetBalance); there {
		return
	}
	id := ExtractUint64(to, 0)
	plugin := dao.Listed(Akita, dao.Plugins, 0)
	// Anybody may call the plugin, with all its methods and no allowances.
	itxn.Submit(
		itxn.ApplicationCall{ApplicationID: id,
			ApplicationArgs: []bytes{Selector("arc58_rekeyToPlugin(uint64,uint64,string,uint64[],(uint64,uint64)[])void"),
				Itob(plugin), Itob(1), receiverName(to), "\x00\x00", "\x00\x00"}, Fee: 0},
		itxn.Payment{Amount: global.AssetOptInMinBalance, Receiver: stored(id, "controlled_address"), Fee: 0},
		itxn.ApplicationCall{ApplicationID: plugin,
			ApplicationArgs: []bytes{Selector("optIn(uint64,bool,uint64[],pay)void"), Itob(id), Encode(true), "\x00\x01" + Itob(coin)}, Fee: 0},
		itxn.ApplicationCall{ApplicationID: id, ApplicationArgs: []bytes{Selector("arc58_verifyAuthAddress()void")}, Fee: 0},
	)
}

// FinalizeEscrowDisbursement removes the marks of these assets. The escrow is
// idle again after the last one.
func FinalizeEscrowDisbursement(id uint64, back bool, ids bytes) {
	name, _, marker := lent(id, false)
	box := escrows + keyOf(id, name)
	if common.Revision == 2 {
		Assert(common.Exists(box), notManaged)
	}
	escrow := common.Read(box)
	open := ExtractUint64(escrow, counter)
	Assert(escrow[phase:phase+1] == finalization, notFinalizing)
	count := ExtractUint16(ids, 0)
	if common.Revision == 2 {
		Assert(count > 0, noAssets)
		Assert(count <= open, tooManyAssets)
	}
	for i := range count {
		mark := marks + marker + Extract(ids, 2+i*8, 8)
		Assert(common.Exists(mark), notAllocated)
		_ = BoxDelete(mark)
	}
	BoxReplace(box, counter, Itob(number(box, counter)-count))
	if open == count {
		BoxReplace(box, phase, idle)
	}
	wallet.HandBack(back, id)
}

// Common runs the methods of both revisions.
func Common(selector bytes) {
	switch selector {
	case Selector("optIn(uint64,bool,uint64[],pay)void"):
		OptIn(arg.Number(1), arg.Flag(2), arg.Numbers(3), arg.Payment(1))
	case Selector("newReceiveEscrow(uint64,bool,string,address,bool,bool,((uint64,string),uint8,uint64)[])void"):
		NewReceiveEscrow(arg.Number(1), arg.Flag(2), arg.Text(3), arg.Address(4), arg.Flag(5), arg.Flag(6), Splits(7))
	case Selector("newReceiveEscrowWithRef(uint64,bool,string,address,bool,bool,(uint64,byte[]))void"):
		NewReceiveEscrowWithRef(arg.Number(1), arg.Flag(2), arg.Text(3), arg.Address(4), arg.Flag(5), arg.Flag(6), Ref(7))
	case Selector("startEscrowDisbursement(uint64,bool)void"):
		StartEscrowDisbursement(arg.Number(1), arg.Flag(2))
	case Selector("processEscrowAllocation(uint64,bool,uint64[])void"):
		ProcessEscrowAllocation(arg.Number(1), arg.Flag(2), arg.Numbers(3))
	case Selector("finalizeEscrowDisbursement(uint64,bool,uint64[])void"):
		FinalizeEscrowDisbursement(arg.Number(1), arg.Flag(2), arg.Numbers(3))
	case Selector("updateAkitaDAO(uint64)void"):
		UpdateAkitaDAO(arg.Number(1))
	case Selector("opUp()void"):
	default:
		panic("unknown method")
	}
}
