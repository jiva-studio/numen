module github.com/jiva-studio/numen/libs/core/kernel

go 1.26.12

require (
	cel.dev/cel-go v0.33.4
	connectrpc.com/connect v1.21.1
	github.com/ebitengine/purego v0.11.3
	github.com/go-pdf/fpdf v0.9.0
	github.com/jiva-studio/numen/libs/shared/licensing v0.0.0
	github.com/rjeczalik/notify v0.9.3
	github.com/sabhiram/go-gitignore v0.0.0-20210923224102-525f6e181f06
	golang.org/x/sync v0.25.0
	golang.org/x/text v0.44.0
	google.golang.org/genproto/googleapis/rpc v0.0.0-20240826202546-f6391c0de4c7
	google.golang.org/protobuf v1.36.12
	modernc.org/sqlite v1.63.0
	pgregory.net/rapid v1.3.0
	rsc.io/qr v0.2.0
)

require (
	cel.dev/expr v0.25.1 // indirect
	github.com/antlr4-go/antlr/v4 v4.13.1 // indirect
	go.yaml.in/yaml/v3 v3.0.4 // indirect
	golang.org/x/exp v0.0.0-20240823005443-9b4947da3948 // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20240826202546-f6391c0de4c7 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)

require (
	github.com/danieljoos/wincred v1.2.3 // indirect
	github.com/davecgh/go-spew v1.1.2-0.20180830191138-d8f796af33cc // indirect
	github.com/godbus/dbus/v5 v5.2.4
	github.com/kr/pretty v0.3.1 // indirect
	github.com/pmezard/go-difflib v1.0.1-0.20181226105442-5d4384ee4fb2 // indirect
	github.com/rogpeppe/go-internal v1.16.0 // indirect
	github.com/stretchr/testify v1.11.1 // indirect
	github.com/zalando/go-keyring v0.2.8
	golang.org/x/crypto v0.59.0
	gopkg.in/check.v1 v1.0.0-20201130134442-10cb98267c6c // indirect
)

require (
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/google/uuid v1.6.0
	github.com/jiva-studio/numen/libs/plugin/catalog v0.0.0
	github.com/jiva-studio/numen/libs/shared/atomicfile v0.0.0
	github.com/jiva-studio/numen/libs/shared/identity v0.0.0
	github.com/jiva-studio/numen/libs/shared/netaddr v0.0.0
	github.com/jiva-studio/numen/libs/shared/note v0.0.0
	github.com/jiva-studio/numen/libs/shared/pathscope v0.0.0
	github.com/jiva-studio/numen/libs/shared/protocol v0.0.0
	github.com/jiva-studio/numen/libs/shared/rerank v0.0.0
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	golang.org/x/sys v0.50.0
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
)

replace github.com/jiva-studio/numen/libs/shared/protocol => ../../shared/protocol

replace github.com/jiva-studio/numen/libs/shared/rerank => ../../shared/rerank

replace github.com/jiva-studio/numen/libs/shared/note => ../../shared/note

replace github.com/jiva-studio/numen/libs/shared/pathscope => ../../shared/pathscope

replace github.com/jiva-studio/numen/libs/plugin/catalog => ../../plugin/catalog

replace github.com/jiva-studio/numen/libs/shared/atomicfile => ../../../libs/shared/atomicfile

replace github.com/jiva-studio/numen/libs/shared/netaddr => ../../../libs/shared/netaddr

replace github.com/jiva-studio/numen/libs/shared/identity => ../../shared/identity

replace github.com/jiva-studio/numen/libs/shared/licensing => ../../shared/licensing
