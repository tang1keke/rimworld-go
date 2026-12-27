module rimworld-go/api

go 1.27

toolchain go1.27.5

require (
	github.com/fxamacker/cbor/v2 v2.10.0
	github.com/tetratelabs/wazero v1.12.0
	github.com/zeebo/xxh3 v1.1.0
	rimworld-go v0.0.0
	rimworld-go/pkg v0.0.0
)

require (
	github.com/klauspost/cpuid/v2 v2.2.10 // indirect
	github.com/x448/float16 v0.8.4 // indirect
	golang.org/x/sys v0.50.0 // indirect
)

replace (
	rimworld-go => ../..
	rimworld-go/pkg => ../pkg
)
