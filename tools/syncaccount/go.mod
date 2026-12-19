module github.com/jiva-studio/numen/tools/syncaccount

go 1.26.12

require (
	connectrpc.com/connect v1.21.1
	github.com/jiva-studio/numen/libs/shared/accountprotocol v0.0.0
	github.com/jiva-studio/numen/libs/shared/identity v0.0.0
	github.com/jiva-studio/numen/libs/shared/netaddr v0.0.0 // indirect
)

require (
	golang.org/x/crypto v0.59.0 // indirect
	golang.org/x/net v0.63.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
)

replace github.com/jiva-studio/numen/libs/shared/identity => ../../libs/shared/identity

replace github.com/jiva-studio/numen/libs/shared/accountprotocol => ../../libs/shared/accountprotocol

replace github.com/jiva-studio/numen/libs/shared/netaddr => ../../libs/shared/netaddr
