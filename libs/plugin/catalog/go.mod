module github.com/jiva-studio/numen/libs/plugin/catalog

go 1.26.12

require (
	cel.dev/cel-go v0.32.0
	github.com/jiva-studio/numen/libs/shared/atomicfile v0.0.0
	github.com/jiva-studio/numen/libs/shared/note v0.0.0
	github.com/jiva-studio/numen/libs/shared/pathscope v0.0.0
	github.com/jiva-studio/numen/libs/shared/protocol v0.0.0
	google.golang.org/protobuf v1.36.12
)

require (
	cel.dev/expr v0.25.1 // indirect
	github.com/antlr4-go/antlr/v4 v4.13.1 // indirect
	go.yaml.in/yaml/v3 v3.0.4 // indirect
	golang.org/x/exp v0.0.0-20240823005443-9b4947da3948 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.43.0 // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20240826202546-f6391c0de4c7 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20240826202546-f6391c0de4c7 // indirect
)

replace (
	github.com/jiva-studio/numen/libs/shared/note => ../../shared/note
	github.com/jiva-studio/numen/libs/shared/pathscope => ../../shared/pathscope
	github.com/jiva-studio/numen/libs/shared/protocol => ../../shared/protocol
)

replace github.com/jiva-studio/numen/libs/shared/atomicfile => ../../../libs/shared/atomicfile
