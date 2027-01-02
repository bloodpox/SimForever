module github.com/bloodpox/simpoxx/engine

go 1.27.0

toolchain go1.27.3

require (
	github.com/wowsims/forever v0.0.0
	google.golang.org/protobuf v1.36.12
)

replace github.com/wowsims/forever => ../calculator
