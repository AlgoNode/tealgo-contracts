# Akita

Contracts of the Akita protocol: the account with its factory and plugins, the DAO, and those for posts, subscriptions, sales and raffles. These are translations to TealGo, checked against the original programs.

| | |
|---|---|
| Original | [akita-protocol/akita-sc](https://github.com/akita-protocol/akita-sc), `projects/akita-sc/smart_contracts`. Each source names its file and revision |
| Authors | Copyright © 2025, Akita |
| License | `LicenseRef-Akita-BSL` |

The [Akita Business Source License](LICENSE) is a text of its own, not the Business Source License 1.1. It allows production use, except for a commercial service for subscriptions or recurring payments that competes with theirs. It asks for a copyright notice, the license and the notice that there is no warranty with every copy. On 2029-01-01 it changes to the GPL 2.0 or later. **The code comes without any warranty.**

## Programs

The digests are the SHA-256 of the approval programs. Those of the ports are for AVM 14.

| Contract | Options of the build | Program of the port | Program of the original |
|---|---|---|---|
| [AbstractedAccount 1](account/account1.go) | `-D REVISION=1` | `86e9cf26080e722eb86f7ceca936274bd3a27318c9fc621291cb929f957eb762` | `b90c118f4833de1c119f0009fe4d416a1938e6fc0ccecbf98a40d9d7cc505217` |
| [AbstractedAccount 2](account/account2.go) | `-D REVISION=2` | `2aec893b86e4d1b84f3d8300044e197720c891fdeb3119a5dfc78d9a8cb12421` | `f59520de0e4596224012fd202429308051c1ec57c2a3d7c009f8acfe81bba834` |
| [AbstractedAccountFactory 1](account/accountfactory1.go) | `-D REVISION=1` | `04e2241d58a2eae1823ce955195245b24ef842724bf07ea2d3e387a238e72ae6` | `18bff0620ca6f78fbc277ef87093800031b2cb115d9a9817b16e24a95ae60ace` |
| [AbstractedAccountFactory 2](account/accountfactory2.go) | `-D REVISION=2` | `1ebdef50ef006e9f7acc3f4bdb0787ba3211841e4e80bc6ee77eea508e426d29` | `f01f9bc7bc7fe7b80521336d220c617db664e4cb47e2adeea8dae3673e180d00` |
| [AkitaDAO 1](account/akitadao1.go) | `-D REVISION=1` | `ddd199d378c91913badb4c53da71f5b53578531f95a66b1f07cedf7d48eba057` | `e373e9afe868ecfcdd047722c7da6e7b0bd39b9c7e5ba59434dd81ff1a65cf21` |
| [AkitaDAO 2](account/akitadao2.go) | `-D REVISION=2` | `ea77eb3a94227080ab07321c0ee470a8964ed1ecd09f5f2004c6be3c2d546742` | `a4a455c7f57d6834b0b9383063bd32999d4305c6064e9a16a74fb3485408c63b` |
| [AkitaDAOProposalValidator 1](account/validator.go) | `-D REVISION=1` | `71026dfd72146cf41f3f469b39ea44872e8b6d869f5d0c090e0fbafaa07d4fb5` | `f22766563b9e8bc4a9cc1462a32afe7f73f7891deac3dae2f53baa6cfdd540c9` |
| [AkitaDAOProposalValidator 2](account/validator.go) | `-D REVISION=2` | `3c4dec119e1c3dfc6dbb48e50caef667e66701ba472e497b032ba6d5346a828e` | `aa41f1b74d7d6444bf9a1fc7cb7afcf470f8cd03a57406f24ad9ae9049b2242e` |
| [EscrowFactory 1](account/escrowfactory.go) | `-D REVISION=1` | `1c3282423498426af6a7efaaed3ec24f75d3a9c57b18af43d3651d8b70e94d2a` | `64fe677cc01c11e981f1ae017d4145e8ed3a553eabe4394dd8f5c61fc188b24a` |
| [EscrowFactory 2](account/escrowfactory.go) | `-D REVISION=2` | `861ad9bc28abff8fff3a3aad6c0ede7f3a6a874eab1984d0ee65ece13b82059e` | `17e08cb99341b19ce37a1c6422521bbf0c5c5db9c1609011bc5cdbb08feb0554` |
| [RevenueManagerPlugin 1](account/revenuemanager1.go) | `-D REVISION=1` | `560017b9c79603b30f639be5f296195aa8c8b4e57ba058354224d6ceade3925e` | `d9f9aee50d8e09acfc69f31628b4dc0f3f1f1fea560b185e73b1673bec8d9b6e` |
| [RevenueManagerPlugin 2](account/revenuemanager2.go) | `-D REVISION=2` | `dda793c43421ef76589d09329f6a4a7a2576d7343b3024bbad7a5e9c4428fc5d` | `64d7fe6b3bc3c20e3885bd78e06dfd58314ee9e4e614c2dc260d39f7a4aa1229` |
| [AkitaSocialPlugin 1](account/socialplugin1.go) | none | `e6217ac2ae9b9d4670a7426a139f7b047a56a5f2dd9e474f80f3e245703fc9b2` | `a58d15d2b3c01f32b0be3a79ffc1e4748693550e645cef517f67a5e0c66dbea3` |
| [AkitaSocialPlugin 2](account/socialplugin2.go) | none | `8ed16d881a834ac5b89e7d52427cfc99e224633ce2b62bb3111555d29322c5f1` | `b9c7e0d91178d80b26df0aff01e8f3017a438052273ec9aef01116c130053e75` |
| [SubscriptionsPlugin](account/subscriptionsplugin.go) | none | `b92079d9f217e2d018c88410fe7cde3c93647980f69dea39786b2f1611903d6d` | `bb0dc73fcced35b4eca5cc236c305bdeb54e2e194c5b64813e4b8f4d137daa3f` |
| [UpdateAkitaDAOPlugin 1](account/updatedao1.go) | `-D REVISION=1` | `0564425b921169c33f9747dcb2d91326836d1772d8e480d32a67573d193cfe9b` | `29c751142004a5b97ee0bb845e447c29da4f2138742a66a072701c1b4315cf0a` |
| [UpdateAkitaDAOPlugin 2](account/updatedao1.go) | `-D REVISION=2` | `f6e50e3475ab07fe1b2c27cbc7615044eecdd507d26fb3d22e97e3d1709cfd3e` | `f918006516d59913dbb81cce4e37beb6b1de600d24d1aeb4587f682cabacec48` |
| [UpdateAkitaDAOPlugin 3](account/updatedao3.go) | `-D REVISION=3` | `aa862bb4714a1f5ad867753c087f1c0455dbc36c3ef6aecf89e80d926b923b8b` | `37c05049bba8ae0610e371e6c187b9a8921c0b3157bf76f41664b17f9085ff67` |
| [UpdateAkitaDAOPlugin 4](account/updatedao4.go) | `-D REVISION=4` | `80f06b0bd61f17a7b73b405e88447efd41c8193d0ae372016741437cabca6364` | `0d77cfce4dd988bccebc2fb701dce4fa0adc68e7be9c4d4141676913948188ed` |
| [AkitaSocialModeration](moderation.go) | none | `6d3b3c928e8cf51c3d6b8172745fdc3a418b8d6e3ab56acd38e779a8f9d6bd7a` | `d8436a0d4db30a530f757fbe53d14671fc0e33faf2a3d36489b9a7f61fd07cd0` |
| [AkitaSocialGraph](graph.go) | none | `1cc0b629cac403b162282666ac757d99963d186f805d058732272c56a0ee124a` | `5c9919b47a8627101e1ccae7bee2dbbbae07326739622b62b082813436293cfe` |
| [AkitaSocialImpact](impact.go) | none | `5a8e2f559df6ba9a57548cdf7855956ef592d8a8472440fea48569ff2cdb734e` | `bd0defa3e25bdb08e01a20baef5ada78be980f0e0a026f8c1fff633064e1d1f7` |
| [Marketplace](marketplace.go) | none | `5246fb0587a1e445375b58193503eb2c1ba0593cecac3167ae3499533af4f05b` | `cf0ffd9ecf86829454c8a7cb097ffac3bdebfd093ec85b295613e287af8444a6` |
| [RaffleFactory](raffle.go) | none | `58c7c6df2ebcf2813335ec5db2b81766271e0aab6c317592cde2094935284416` | `14c4f2ab18d37113cbd1707b9b3fb7542a4c02db9bc33b6acf53a649a4a6cfde` |
| [Subscriptions 1](subscriptions1.go) | `-D RELEASE=1` | `5802daa29977799634f3932e917215901306217f58e50a8ed022cf6c6f63e355` | `2e21c55d5e81745c367b5f350cbc90d760520f64c8d160612780f04cfc5de3e9` |
| [Subscriptions 2](subscriptions2.go) | `-D RELEASE=2` | `7a083159b7b5c908f6e2c1b7d7800e825d14c5e9d89b07fd2ac98253c21d4fb9` | `3977c46393e86ec27ec7fea97cd96b77557034302507ed320e12c42d6f8d7bd4` |
| [AkitaSocial 1](social1.go) | `-D RELEASE=1` | `1c0a5a4c70ea222b5f14f48e6bff2ed8931c711ea1c8be794957e0b7eab52bee` | `f856de04c19345e8e7668fe45f40fdfadf1861f6dbfd04418abdfcc932cdb006` |
| [AkitaSocial 2](social2.go) | `-D RELEASE=2` | `281dd42a8031ab141089a6ea058b1aa21ddd8e884897cfd95c5f43578e1a97b6` | `77c643ca5845dc6b058861e42ff19878408fc6b31f8e3b9772d1c1dbb713856f` |

A number in a name is that of the release.

## What was compared

Each test group ran twice on the ledger of go-algorand, once with the original program and once with the port. Both must have the same outcome, state, boxes, logs, inner transactions and fees, and fail at the same check.

| Contract | Compared | Limits |
|---|---|---|
| AbstractedAccount 1 | 25,656 groups | The plugins, the DAO and the escrows are test programs; not run without the optimizer, where the program has more than 8,192 bytes |
| AbstractedAccount 2 | 25,640 groups | The plugins, the DAO and the escrows are test programs; not run without the optimizer, where the program has more than 8,192 bytes |
| AbstractedAccountFactory 1 | 3,157 groups | The DAO, the wallets and the other contracts are test programs, except in one scenario; settings of a wallet that are stored as a number are not tested |
| AbstractedAccountFactory 2 | 4,212 groups | The DAO, the wallets and the other contracts are test programs, except in one scenario; settings of a wallet that are stored as a number are not tested |
| AkitaDAO 1 | 52,001 groups | The wallet, the validator, the staking contract and the plugins are test programs; not compared without the optimizer, where the test cannot name the box behind 135 failures |
| AkitaDAO 2 | 47,536 groups | The wallet, the validator, the staking contract and the plugins are test programs; not run without the optimizer, where the program has more than 8,192 bytes |
| AkitaDAOProposalValidator 1 | 10,739 groups | The wallet that it asks is a test program |
| AkitaDAOProposalValidator 2 | 11,073 groups | The wallet that it asks is a test program |
| EscrowFactory 1 | 1,101 groups | The applications that call it are test programs |
| EscrowFactory 2 | 1,106 groups | The applications that call it are test programs |
| RevenueManagerPlugin 1 | 11,090 groups | The wallets, the DAO and the rewards are test programs; an account of a wallet that is stored as a number is not tested |
| RevenueManagerPlugin 2 | 11,744 groups | The wallets, the DAO and the rewards are test programs; an account of a wallet that is stored as a number is not tested |
| AkitaSocialPlugin 1 | 11,791 groups | The wallet, the DAO and the social contracts are test programs; the groups have calls to spare, and the highest cost is 956 above the original |
| AkitaSocialPlugin 2 | 11,908 groups | The wallet, the DAO and the social contracts are test programs; the groups have calls to spare, and the highest cost is 956 above the original |
| SubscriptionsPlugin | 15,206 groups | The wallet, the DAO and the subscription contract are test programs; the groups have calls to spare, and the highest cost is 358 above the original |
| UpdateAkitaDAOPlugin 1 | 3,527 groups | The DAO, the wallet and the updated contracts are test programs |
| UpdateAkitaDAOPlugin 2 | 3,555 groups | The DAO, the wallet and the updated contracts are test programs |
| UpdateAkitaDAOPlugin 3 | 3,759 groups | The DAO, the wallet and the updated contracts are test programs |
| UpdateAkitaDAOPlugin 4 | 3,779 groups | The DAO, the wallet and the updated contracts are test programs |
| AkitaSocialModeration | 2,619 groups | The DAO and the social contract are test programs; stored values of the wrong kind not tested |
| AkitaSocialGraph | 4,238 groups | The DAO, the social contracts, the gate and the wallet are test programs; stored values of the wrong kind not tested; the number of budget calls can differ |
| AkitaSocialImpact | 8,863 groups | The DAO, the staking, subscription and social contracts, the registry and the names are test programs; ERR:INFD cannot happen and is left out; stored values of the wrong kind not tested; the number of budget calls can differ |
| Marketplace | 5,838 groups | The listings, the DAO, its wallet, the gate and the other companions are test programs; stored values of the wrong kind not tested; the number of budget calls can differ |
| RaffleFactory | 3,905 groups | The DAO, its wallet and the other companions are test programs, the raffles run the deployed program; stored values of the wrong kind not tested; the number of budget calls can differ |
| Subscriptions 1 | 16,343 groups | The DAO, its wallet, the gate, the registry and the other companions are test programs; stored values of the wrong kind not tested; the number of budget calls can differ |
| Subscriptions 2 | 16,748 groups | The DAO, its wallet, the gate, the registry and the other companions are test programs; stored values of the wrong kind not tested; the number of budget calls can differ |
| AkitaSocial 1 | 28,397 groups | The DAO, its wallet, the graph, impact and moderation contracts and the other companions are test programs; stored values of the wrong kind not tested; the number of budget calls can differ |
| AkitaSocial 2 | 29,170 groups | The DAO, its wallet, the graph, impact and moderation contracts and the other companions are test programs; stored values of the wrong kind not tested; the number of budget calls can differ |

Low scratch slots can hold other values at the end of a call. Only another application call of the same group could read them. 271 broken copies of the ports in the scripts beside this file must fail the comparison. The tables of failures ([account/pilots.csv](account/pilots.csv), [pilots-social.csv](pilots-social.csv)) name each operation of the original that can fail, with the test that reaches it or the reason why none can.

```sh
tests/run.sh <go-algorand> <originals> <new directory> Akita-BSL/akita
```

[README.md](../../README.md#run-the-tests) says what this needs.

## Our part

The translations are under the terms above, as is every file here that names the original. The TealGo contributors wrote the tests, scripts and tables. Those without the notice of an original are under the MIT License.
