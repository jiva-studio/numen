module github.com/jiva-studio/numen/libs/core/platform

go 1.26.12

require (
	github.com/jiva-studio/numen/libs/core/kernel v0.0.0
	github.com/jiva-studio/numen/libs/plugin/catalog v0.0.0
	github.com/jiva-studio/numen/libs/shared/identity v0.0.0
	github.com/jiva-studio/numen/libs/shared/pathscope v0.0.0
	github.com/zalando/go-keyring v0.2.8
)

replace github.com/jiva-studio/numen/libs/core/kernel => ../kernel

replace github.com/jiva-studio/numen/libs/plugin/catalog => ../../plugin/catalog

replace github.com/jiva-studio/numen/libs/shared/atomicfile => ../../shared/atomicfile

replace github.com/jiva-studio/numen/libs/shared/identity => ../../shared/identity

replace github.com/jiva-studio/numen/libs/shared/licensing => ../../shared/licensing

replace github.com/jiva-studio/numen/libs/shared/netaddr => ../../shared/netaddr

replace github.com/jiva-studio/numen/libs/shared/note => ../../shared/note

replace github.com/jiva-studio/numen/libs/shared/pathscope => ../../shared/pathscope

replace github.com/jiva-studio/numen/libs/shared/protocol => ../../shared/protocol

replace github.com/jiva-studio/numen/libs/shared/rerank => ../../shared/rerank
