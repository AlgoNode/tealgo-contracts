module github.com/AlgoNode/tealgo-contracts

go 1.27.0

tool github.com/AlgoNode/tealgo/cmd/tealgo

require github.com/AlgoNode/tealgo v0.9.0

require (
	filippo.io/edwards25519 v1.1.1 // indirect
	github.com/rogpeppe/go-internal v1.16.0 // indirect
	golang.org/x/mod v0.27.0 // indirect
)

// TealGo sources, and tests that are compiled inside of go-algorand.
ignore (
	./AGPL-3.0
	./Akita-BSL
	./Apache-2.0
	./BUSL-1.1
	./CC0-1.0
	./GPL-2.0-or-later
	./GPL-3.0
	./LGPL-3.0
	./MIT
	./tests
)
