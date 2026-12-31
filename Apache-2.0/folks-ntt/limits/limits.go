// SPDX-License-Identifier: MIT
// Derived from the smart contract library of Folks Finance, Copyright (c) 2025
// Folks Finance Private Foundation.
// License: MIT, see the file ../LICENSE.library.
// Source: folks_contracts/library/RateLimiter.py, interfaces/IRateLimiter.py
// and BytesUtils.py, github.com/Folks-Finance/algorand-smart-contract-library
// at 3a82609cde9c93b85b48b72f5d31937f1c295012.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

//tealgo:package
package limits

import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/folks-ntt/folks"

var (
	errBucket   = errors.New("Unknown bucket")
	errExisting = errors.New("Bucket already exists")
	errCapacity = errors.New("Insufficient capacity to consume")
)

// A bucket fills with Limit in Duration seconds and is never fuller than
// Limit. Without a duration it has no limit.
type bucket struct {
	Limit    uint256
	Current  uint256
	Duration uint64
	Updated  uint64
}

var buckets = BoxMap[[32]byte, bucket]("rate_limit_buckets_")

type BucketAdded struct {
	Bucket   [32]byte
	Limit    uint256
	Duration uint64
}

type BucketRateLimitUpdated struct {
	Bucket [32]byte
	Limit  uint256
}

type BucketRateDurationUpdated struct {
	Bucket   [32]byte
	Duration uint64
}

type BucketConsumed struct {
	Bucket [32]byte
	Amount uint256
}

type BucketFilled struct {
	Bucket    [32]byte
	Requested uint256
	Actual    uint256
}

func bucketOf(id [32]byte) bucket {
	b, ok := buckets[id]
	Assert(ok, errBucket)
	return b
}

// AddUnlimited makes a bucket without a limit.
func AddUnlimited(id [32]byte) {
	Assert(!buckets.Exists(id), errExisting)
	buckets[id] = bucket{Updated: global.LatestTimestamp}
	Emit(BucketAdded{Bucket: id})
}

// refill brings a bucket up to the time of the block.
func refill(id [32]byte) bucket {
	b := bucketOf(id)
	if b.Duration != 0 {
		now := global.LatestTimestamp
		full := Big(b.Current) + Big(b.Limit)*Big(now-b.Updated)/Big(b.Duration)
		if full > Big(b.Limit) {
			b.Current = b.Limit
		} else {
			b.Current = Narrow[uint256](full)
		}
		b.Updated = now
		buckets.Part(id).Current = b.Current
		buckets.Part(id).Updated = now
	}
	return b
}

func Capacity(id [32]byte) uint256 { return refill(id).Current }

func HasCapacity(id [32]byte, amount uint256) bool {
	b := refill(id)
	return b.Duration == 0 || amount <= b.Current
}

func Duration(id [32]byte) uint64 { return bucketOf(id).Duration }

// SetLimit moves what the bucket holds by the same amount as its limit.
func SetLimit(id [32]byte, limit uint256) {
	b := refill(id)
	current := Big(b.Current)
	if limit < b.Limit {
		less := Big(b.Limit) - Big(limit)
		if current > less {
			current -= less
		} else {
			current = Big(0)
		}
	} else {
		current = Big(limit) - Big(b.Limit) + current
	}
	buckets.Part(id).Current = Narrow[uint256](current)
	buckets.Part(id).Limit = limit
	Emit(BucketRateLimitUpdated{Bucket: id, Limit: limit})
}

// SetDuration fills a bucket that had no limit before.
func SetDuration(id [32]byte, duration uint64) {
	b := refill(id)
	if duration != 0 && b.Duration == 0 {
		buckets.Part(id).Current = b.Limit
		buckets.Part(id).Updated = global.LatestTimestamp
	}
	buckets.Part(id).Duration = duration
	Emit(BucketRateDurationUpdated{Bucket: id, Duration: duration})
}

func Consume(id [32]byte, amount uint256) {
	b := refill(id)
	if b.Duration != 0 {
		Assert(amount <= b.Current, errCapacity)
		buckets.Part(id).Current = Narrow[uint256](Big(b.Current) - Big(amount))
	}
	Emit(BucketConsumed{Bucket: id, Amount: amount})
}

// Fill puts back what fits.
func Fill(id [32]byte, amount uint256) {
	b := refill(id)
	fits := Big(0)
	if b.Duration != 0 {
		fits = min(Big(amount), Big(b.Limit)-Big(b.Current))
		buckets.Part(id).Current = Narrow[uint256](Big(b.Current) + fits)
	}
	Emit(BucketFilled{Bucket: id, Requested: amount, Actual: Narrow[uint256](fits)})
}

// LimitCall runs a method of the limits, or returns false if it is none of them.
func LimitCall() bool {
	switch txn.ApplicationArgs[0] {
	case Selector("get_current_capacity(byte[32])uint256"):
		folks.Return(Encode(Capacity(folks.Word(1))))
	case Selector("has_capacity(byte[32],uint256)bool"):
		id := folks.Word(1)
		folks.Return(Encode(HasCapacity(id, Decode[uint256](folks.Wide(2, 32)))))
	case Selector("get_rate_limit(byte[32])uint256"):
		folks.Return(Encode(bucketOf(folks.Word(1)).Limit))
	case Selector("get_rate_duration(byte[32])uint64"):
		folks.Return(Itob(Duration(folks.Word(1))))
	default:
		return false
	}
	return true
}
