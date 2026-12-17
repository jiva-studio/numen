module github.com/jiva-studio/numen/apps/desktop

go 1.26.12

require (
	connectrpc.com/connect v1.21.1
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/rjeczalik/notify v0.9.3 // indirect
	github.com/sabhiram/go-gitignore v0.0.0-20210923224102-525f6e181f06 // indirect
	github.com/wailsapp/wails/v3 v3.2.0-nightly.20261205
	gopkg.in/yaml.v3 v3.0.1 // indirect
	modernc.org/sqlite v1.63.0 // indirect
)

require (
	golang.org/x/crypto v0.59.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
)

require (
	cel.dev/cel-go v0.33.4 // indirect
	cel.dev/expr v0.25.1 // indirect
	github.com/antlr4-go/antlr/v4 v4.13.1 // indirect
	github.com/coder/websocket v1.8.14 // indirect
	github.com/danieljoos/wincred v1.2.3 // indirect
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/go-ole/go-ole v1.3.0 // indirect
	github.com/godbus/dbus/v5 v5.2.4 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/jiva-studio/numen/libs/shared/protocol v0.0.0
	github.com/jiva-studio/numen/libs/shared/rerank v0.0.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	go.yaml.in/yaml/v3 v3.0.4 // indirect
	golang.org/x/exp v0.0.0-20260410095643-746e56fc9e2f // indirect
	golang.org/x/sys v0.51.0
	golang.org/x/term v0.48.0 // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20240826202546-f6391c0de4c7 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20240826202546-f6391c0de4c7 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
)

replace github.com/jiva-studio/numen/libs/shared/protocol => ../../libs/shared/protocol

replace github.com/jiva-studio/numen/libs/shared/rerank => ../../libs/shared/rerank

require (
	github.com/jiva-studio/numen/libs/core/kernel v0.0.0
	github.com/jiva-studio/numen/libs/core/platform v0.0.0
	github.com/jiva-studio/numen/libs/plugin/catalog v0.0.0 // indirect
	github.com/jiva-studio/numen/libs/shared/atomicfile v0.0.0
	github.com/jiva-studio/numen/libs/shared/identity v0.0.0 // indirect
	github.com/jiva-studio/numen/libs/shared/netaddr v0.0.0 // indirect
	github.com/jiva-studio/numen/libs/shared/note v0.0.0
	github.com/jiva-studio/numen/libs/shared/pathscope v0.0.0 // indirect
	github.com/zalando/go-keyring v0.2.8 // indirect
)

require (
	github.com/go-pdf/fpdf v0.9.0 // indirect
	github.com/jiva-studio/numen/libs/shared/licensing v0.0.0 // indirect
	rsc.io/qr v0.2.0 // indirect
)

replace github.com/jiva-studio/numen/libs/plugin/catalog => ../../libs/plugin/catalog

replace github.com/jiva-studio/numen/libs/core/kernel => ../../libs/core/kernel

replace github.com/jiva-studio/numen/libs/core/platform => ../../libs/core/platform

replace github.com/jiva-studio/numen/libs/shared/note => ../../libs/shared/note

replace github.com/jiva-studio/numen/libs/shared/pathscope => ../../libs/shared/pathscope

replace github.com/jiva-studio/numen/libs/shared/atomicfile => ../../libs/shared/atomicfile

replace github.com/jiva-studio/numen/libs/shared/netaddr => ../../libs/shared/netaddr

replace github.com/jiva-studio/numen/libs/shared/identity => ../../libs/shared/identity

replace github.com/jiva-studio/numen/libs/shared/licensing => ../../libs/shared/licensing
