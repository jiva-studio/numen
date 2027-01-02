module github.com/jiva-studio/numen/apps/mobile/notes

go 1.26.12

require (
	github.com/jiva-studio/numen/libs/core/kernel v0.0.0
	github.com/jiva-studio/numen/libs/shared/atomicfile v0.0.0 // indirect
	github.com/jiva-studio/numen/libs/shared/identity v0.0.0
	github.com/jiva-studio/numen/libs/shared/netaddr v0.0.0
	github.com/jiva-studio/numen/libs/shared/pathscope v0.0.0
	github.com/jiva-studio/numen/libs/shared/protocol v0.0.0
	github.com/jiva-studio/numen/libs/shared/rerank v0.0.0 // indirect
	golang.org/x/mobile v0.0.0-20260821190718-4776eadac327
)

require (
	cel.dev/cel-go v0.33.4 // indirect
	cel.dev/expr v0.25.1 // indirect
	github.com/antlr4-go/antlr/v4 v4.13.1 // indirect
	github.com/coder/websocket v1.8.14 // indirect
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/getcharzp/onnxruntime_purego v1.25.0 // indirect
	github.com/go-pdf/fpdf v0.9.0 // indirect
	github.com/gofrs/flock v0.13.0 // indirect
	github.com/gomlx/compute v0.1.6 // indirect
	github.com/gomlx/go-huggingface v0.4.3 // indirect
	github.com/google/jsonschema-go v0.4.3 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/hajimehoshi/go-mp3 v0.3.4 // indirect
	github.com/icza/bitio v1.1.0 // indirect
	github.com/jiva-studio/numen/libs/plugin/catalog v0.0.0 // indirect
	github.com/jiva-studio/numen/libs/plugin/sdk-go/host v0.0.0 // indirect
	github.com/jiva-studio/numen/libs/shared/licensing v0.0.0 // indirect
	github.com/jiva-studio/numen/libs/shared/note v0.0.0 // indirect
	github.com/jiva-studio/numen/libs/shared/onnx v0.0.0 // indirect
	github.com/jiva-studio/numen/libs/shared/syncprotocol v0.0.0 // indirect
	github.com/jiva-studio/numen/libs/shared/tokenizer v0.0.0 // indirect
	github.com/klauspost/compress v1.20.5 // indirect
	github.com/kr/text v0.2.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/mewkiz/flac v1.0.14 // indirect
	github.com/mewkiz/pkg v0.0.0-20250417130911-3f050ff8c56d // indirect
	github.com/mewpkg/term v0.0.0-20241026122259-37a80af23985 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/pkg/errors v0.9.1 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/rivo/uniseg v0.4.7 // indirect
	github.com/rjeczalik/notify v0.9.3 // indirect
	github.com/sabhiram/go-gitignore v0.0.0-20210923224102-525f6e181f06 // indirect
	github.com/tphakala/go-aac v0.7.2 // indirect
	github.com/tphakala/go-m4a v0.5.0 // indirect
	github.com/tphakala/simd v1.15.0 // indirect
	github.com/up-zero/gotool v0.0.0-20260105010850-4a05e8fadd54 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/crypto v0.59.0 // indirect
	golang.org/x/exp v0.0.0-20260410095643-746e56fc9e2f // indirect
	golang.org/x/mod v0.42.0 // indirect
	golang.org/x/net v0.63.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	golang.org/x/tools v0.52.0 // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20240826202546-f6391c0de4c7 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20240826202546-f6391c0de4c7 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.13.2 // indirect
	rsc.io/qr v0.2.0 // indirect
)

replace github.com/jiva-studio/numen/libs/core/kernel => ../../../libs/core/kernel

replace github.com/jiva-studio/numen/libs/shared/protocol => ../../../libs/shared/protocol

replace github.com/jiva-studio/numen/libs/shared/note => ../../../libs/shared/note

replace github.com/jiva-studio/numen/libs/shared/pathscope => ../../../libs/shared/pathscope

replace github.com/jiva-studio/numen/libs/plugin/catalog => ../../../libs/plugin/catalog

replace github.com/jiva-studio/numen/libs/shared/atomicfile => ../../../libs/shared/atomicfile

replace github.com/jiva-studio/numen/libs/shared/netaddr => ../../../libs/shared/netaddr

require (
	connectrpc.com/connect v1.21.1
	github.com/jiva-studio/numen/libs/plugin/sdk-go v0.0.0
	github.com/jiva-studio/numen/libs/shared/accountprotocol v0.0.0
	github.com/jiva-studio/numen/plugins/agents-chat-history v0.0.0
	github.com/jiva-studio/numen/plugins/agents-numen v0.0.0
	github.com/jiva-studio/numen/plugins/agents-tools-vault v0.0.0
	github.com/jiva-studio/numen/plugins/editor-tables v0.0.0
	github.com/jiva-studio/numen/plugins/editor-images v0.0.0
	github.com/jiva-studio/numen/plugins/editor-mermaid v0.0.0
	github.com/jiva-studio/numen/plugins/editor-math v0.0.0
	github.com/jiva-studio/numen/plugins/editor-callouts v0.0.0
	github.com/jiva-studio/numen/plugins/editor-embeds v0.0.0
	github.com/jiva-studio/numen/plugins/editor-web-embeds v0.0.0
	github.com/jiva-studio/numen/plugins/engines-embeddings v0.0.0
	github.com/jiva-studio/numen/plugins/engines-speech v0.0.0
	github.com/jiva-studio/numen/plugins/notes v0.0.0
	github.com/jiva-studio/numen/plugins/numen-account v0.0.0
	github.com/jiva-studio/numen/plugins/numen-compute v0.0.0
	github.com/jiva-studio/numen/plugins/numen-sync v0.0.0
	github.com/jiva-studio/numen/plugins/themes-presets v0.0.0
	github.com/jiva-studio/numen/plugins/tools-taxonomy v0.0.0
	github.com/jiva-studio/numen/plugins/views-plex-graph v0.0.0
	golang.org/x/sys v0.50.0
	google.golang.org/protobuf v1.36.12
	modernc.org/libc v1.83.2
	modernc.org/sqlite v1.63.0
)

replace github.com/jiva-studio/numen/libs/plugin/sdk-go => ../../../libs/plugin/sdk-go

replace github.com/jiva-studio/numen/libs/plugin/sdk-go/host => ../../../libs/plugin/sdk-go/host

replace github.com/jiva-studio/numen/plugins/agents-chat-history => ../../../plugins/agents-chat-history

replace github.com/jiva-studio/numen/plugins/agents-numen => ../../../plugins/agents-numen

replace github.com/jiva-studio/numen/plugins/agents-tools-vault => ../../../plugins/agents-tools-vault

replace github.com/jiva-studio/numen/plugins/editor-tables => ../../../plugins/editor-tables

replace github.com/jiva-studio/numen/plugins/editor-images => ../../../plugins/editor-images

replace github.com/jiva-studio/numen/plugins/editor-mermaid => ../../../plugins/editor-mermaid

replace github.com/jiva-studio/numen/plugins/editor-math => ../../../plugins/editor-math

replace github.com/jiva-studio/numen/plugins/editor-callouts => ../../../plugins/editor-callouts

replace github.com/jiva-studio/numen/plugins/editor-embeds => ../../../plugins/editor-embeds

replace github.com/jiva-studio/numen/plugins/editor-web-embeds => ../../../plugins/editor-web-embeds

replace github.com/jiva-studio/numen/plugins/notes => ../../../plugins/notes

replace github.com/jiva-studio/numen/plugins/numen-account => ../../../plugins/numen-account

replace github.com/jiva-studio/numen/plugins/numen-compute => ../../../plugins/numen-compute

replace github.com/jiva-studio/numen/plugins/engines-embeddings => ../../../plugins/engines-embeddings

replace github.com/jiva-studio/numen/plugins/engines-speech => ../../../plugins/engines-speech

replace github.com/jiva-studio/numen/libs/shared/onnx => ../../../libs/shared/onnx

replace github.com/jiva-studio/numen/libs/shared/tokenizer => ../../../libs/shared/tokenizer

replace github.com/jiva-studio/numen/plugins/numen-sync => ../../../plugins/numen-sync

replace github.com/jiva-studio/numen/plugins/views-plex-graph => ../../../plugins/views-plex-graph

replace github.com/jiva-studio/numen/libs/shared/identity => ../../../libs/shared/identity

replace github.com/jiva-studio/numen/libs/shared/rerank => ../../../libs/shared/rerank

replace github.com/jiva-studio/numen/libs/shared/licensing => ../../../libs/shared/licensing

replace github.com/jiva-studio/numen/libs/shared/accountprotocol => ../../../libs/shared/accountprotocol

replace github.com/jiva-studio/numen/libs/shared/syncprotocol => ../../../libs/shared/syncprotocol

replace github.com/jiva-studio/numen/plugins/tools-taxonomy => ../../../plugins/tools-taxonomy

replace github.com/jiva-studio/numen/plugins/themes-presets => ../../../plugins/themes-presets
