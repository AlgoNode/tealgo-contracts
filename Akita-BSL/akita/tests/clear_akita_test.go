//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"testing"
)

func init() {
	clears["TestM1BiatecClear"] = append(clears["TestM1BiatecClear"], func(t *testing.T) {
		clearing(t, "akita-subscriptions2", pair{audit(t, subsDigests[2]), audit(t, socEmpty)}, 3, true)
		clearing(t, "akita-social1", pair{audit(t, postsDigests[1]), audit(t, socEmpty)}, 3, true)
		clearing(t, "akita-social2", pair{audit(t, postsDigests[2]), audit(t, socEmpty)}, 3, true)
		clearing(t, "akita-wallet-1", pair{audit(t, "b90c118f4833de1c119f0009fe4d416a1938e6fc0ccecbf98a40d9d7cc505217"), audit(t, akitaClear)}, 3, false)
		clearing(t, "akita-wallet-2", pair{audit(t, "f59520de0e4596224012fd202429308051c1ec57c2a3d7c009f8acfe81bba834"), audit(t, akitaClear)}, 3, false)
		clearing(t, "akita-dao-1", pair{audit(t, "e373e9afe868ecfcdd047722c7da6e7b0bd39b9c7e5ba59434dd81ff1a65cf21"), audit(t, akitaEmpty)}, 3, true)
		clearing(t, "akita-dao-2", pair{audit(t, "a4a455c7f57d6834b0b9383063bd32999d4305c6064e9a16a74fb3485408c63b"), audit(t, akitaEmpty)}, 3, true)
	})
	clears["TestM1Clear"] = append(clears["TestM1Clear"], func(t *testing.T) {
		fluxClear := audit(t, "ed90f0d2da1f1d1abd773c45230651a292a90edbc12a7bf859a493a12a640ce7")
		clearing(t, "akita-moderation", pair{audit(t, moderationDigest), fluxClear}, 0, false)
		for name, digest := range map[string]string{"akita-graph": graphDigest, "akita-impact": impactDigest, "akita-marketplace": marketDigest} {
			clearing(t, name, pair{audit(t, digest), audit(t, socEmpty)}, 1, true)
		}
		clearing(t, "akita-raffle", pair{audit(t, raffleDigest), audit(t, socEmpty)}, 3, true)
		clearing(t, "akita-subscriptions1", pair{audit(t, subsDigests[1]), audit(t, socEmpty)}, 3, true)
		clearing(t, "akita-update-1", pair{audit(t, "29c751142004a5b97ee0bb845e447c29da4f2138742a66a072701c1b4315cf0a"), audit(t, akitaClear)}, 3, false)
		clearing(t, "akita-update-2", pair{audit(t, "f918006516d59913dbb81cce4e37beb6b1de600d24d1aeb4587f682cabacec48"), audit(t, akitaClear)}, 3, false)
		clearing(t, "akita-update-3", pair{audit(t, "37c05049bba8ae0610e371e6c187b9a8921c0b3157bf76f41664b17f9085ff67"), audit(t, akitaClear)}, 3, false)
		clearing(t, "akita-update-4", pair{audit(t, "0d77cfce4dd988bccebc2fb701dce4fa0adc68e7be9c4d4141676913948188ed"), audit(t, akitaClear)}, 3, false)
		clearing(t, "akita-escrow-1", pair{audit(t, "64fe677cc01c11e981f1ae017d4145e8ed3a553eabe4394dd8f5c61fc188b24a"), audit(t, akitaClear)}, 3, false)
		clearing(t, "akita-escrow-2", pair{audit(t, "17e08cb99341b19ce37a1c6422521bbf0c5c5db9c1609011bc5cdbb08feb0554"), audit(t, akitaClear)}, 3, false)
		clearing(t, "akita-validator-1", pair{audit(t, "f22766563b9e8bc4a9cc1462a32afe7f73f7891deac3dae2f53baa6cfdd540c9"), audit(t, akitaClear)}, 3, false)
		clearing(t, "akita-validator-2", pair{audit(t, "aa41f1b74d7d6444bf9a1fc7cb7afcf470f8cd03a57406f24ad9ae9049b2242e"), audit(t, akitaClear)}, 3, false)
		clearing(t, "akita-factory-1", pair{audit(t, "18bff0620ca6f78fbc277ef87093800031b2cb115d9a9817b16e24a95ae60ace"), audit(t, akitaEmpty)}, 3, true)
		clearing(t, "akita-factory-2", pair{audit(t, "f01f9bc7bc7fe7b80521336d220c617db664e4cb47e2adeea8dae3673e180d00"), audit(t, akitaEmpty)}, 3, true)
		clearing(t, "akita-revenue-1", pair{audit(t, "d9f9aee50d8e09acfc69f31628b4dc0f3f1f1fea560b185e73b1673bec8d9b6e"), audit(t, akitaClear)}, 3, false)
		clearing(t, "akita-revenue-2", pair{audit(t, "64d7fe6b3bc3c20e3885bd78e06dfd58314ee9e4e614c2dc260d39f7a4aa1229"), audit(t, akitaClear)}, 3, false)
		clearing(t, "akita-subscriptions", pair{audit(t, "bb0dc73fcced35b4eca5cc236c305bdeb54e2e194c5b64813e4b8f4d137daa3f"), audit(t, akitaClear)}, 3, false)
		clearing(t, "akita-social-plugin-1", pair{audit(t, "a58d15d2b3c01f32b0be3a79ffc1e4748693550e645cef517f67a5e0c66dbea3"), audit(t, akitaClear)}, 3, false)
		clearing(t, "akita-social-plugin-2", pair{audit(t, "b9c7e0d91178d80b26df0aff01e8f3017a438052273ec9aef01116c130053e75"), audit(t, akitaClear)}, 3, false)
	})
}
