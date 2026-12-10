module github.com/jiva-studio/numen/libs/shared/note

go 1.26.12

require (
	github.com/jiva-studio/numen/libs/shared/pathscope v0.0.0
	golang.org/x/text v0.43.0
	gopkg.in/yaml.v3 v3.0.1
	pgregory.net/rapid v1.3.0
)

replace github.com/jiva-studio/numen/libs/shared/pathscope => ../pathscope
