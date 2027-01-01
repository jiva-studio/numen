module github.com/jiva-studio/numen/libs/plugin/sdk-go/host

go 1.26.12

require (
	connectrpc.com/connect v1.21.1
	github.com/jiva-studio/numen/libs/plugin/sdk-go v0.0.0
	github.com/jiva-studio/numen/libs/shared/atomicfile v0.0.0 // indirect
	github.com/jiva-studio/numen/libs/shared/netaddr v0.0.0
	github.com/jiva-studio/numen/libs/shared/note v0.0.0
	github.com/jiva-studio/numen/libs/shared/pathscope v0.0.0 // indirect
	github.com/jiva-studio/numen/libs/shared/protocol v0.0.0
)

require (
	github.com/google/jsonschema-go v0.4.3 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)

replace (
	github.com/jiva-studio/numen/libs/plugin/sdk-go => ../
	github.com/jiva-studio/numen/libs/shared/identity => ../../../shared/identity
	github.com/jiva-studio/numen/libs/shared/note => ../../../shared/note
	github.com/jiva-studio/numen/libs/shared/pathscope => ../../../shared/pathscope
	github.com/jiva-studio/numen/libs/shared/protocol => ../../../shared/protocol
	github.com/jiva-studio/numen/libs/shared/rerank => ../../../shared/rerank
)

replace github.com/jiva-studio/numen/libs/shared/atomicfile => ../../../../libs/shared/atomicfile
replace github.com/jiva-studio/numen/libs/shared/netaddr => ../../../../libs/shared/netaddr
