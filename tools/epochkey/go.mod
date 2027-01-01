module github.com/jiva-studio/numen/tools/epochkey

go 1.26.12

require github.com/jiva-studio/numen/libs/shared/syncprotocol v0.0.0

require (
	connectrpc.com/connect v1.21.1 // indirect
	github.com/jiva-studio/numen/libs/shared/accountprotocol v0.0.0 // indirect
	github.com/jiva-studio/numen/libs/shared/netaddr v0.0.0 // indirect
	golang.org/x/net v0.63.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
)

replace github.com/jiva-studio/numen/libs/shared/syncprotocol => ../../libs/shared/syncprotocol

replace github.com/jiva-studio/numen/libs/shared/accountprotocol => ../../libs/shared/accountprotocol

replace github.com/jiva-studio/numen/libs/shared/netaddr => ../../libs/shared/netaddr
