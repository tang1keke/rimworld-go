module rimworld-go/pkg

go 1.27

toolchain go1.27.5

require (
	github.com/fxamacker/cbor/v2 v2.10.0
	rimworld-go v0.0.0
)

require github.com/x448/float16 v0.8.4 // indirect

replace rimworld-go => ../..
