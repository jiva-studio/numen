module github.com/jiva-studio/numen/libs/shared/syncprotocol

go 1.26.12

require (
	connectrpc.com/connect v1.21.1
	github.com/jiva-studio/numen/libs/shared/accountprotocol v0.0.0
	github.com/jiva-studio/numen/libs/shared/netaddr v0.0.0
	github.com/klauspost/compress v1.20.5
	golang.org/x/crypto v0.59.0
	google.golang.org/protobuf v1.36.12
)

require (
	golang.org/x/net v0.63.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
)

tool (
	connectrpc.com/connect/cmd/protoc-gen-connect-go
	google.golang.org/protobuf/cmd/protoc-gen-go
)

replace github.com/jiva-studio/numen/libs/shared/netaddr => ../netaddr

replace github.com/jiva-studio/numen/libs/shared/accountprotocol => ../accountprotocol
