module rimworld-go/api

go 1.27

toolchain go1.27.5

require (
	rimworld-go v0.0.0
	rimworld-go/pkg v0.0.0
)

require (
	github.com/fxamacker/cbor/v2 v2.10.0 // indirect
	github.com/x448/float16 v0.8.4 // indirect
)

replace (
	rimworld-go => ../..
	rimworld-go/pkg => ../pkg
)
