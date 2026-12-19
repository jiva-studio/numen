module github.com/jiva-studio/numen/libs/shared/accountprotocol

go 1.26.12

require (
	connectrpc.com/connect v1.21.1
	github.com/jiva-studio/numen/libs/shared/netaddr v0.0.0
	golang.org/x/net v0.63.0
	google.golang.org/protobuf v1.36.12
)

tool (
	connectrpc.com/connect/cmd/protoc-gen-connect-go
	google.golang.org/protobuf/cmd/protoc-gen-go
)

replace github.com/jiva-studio/numen/libs/shared/netaddr => ../netaddr
