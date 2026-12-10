module github.com/jiva-studio/numen/libs/shared/identity

go 1.26.12

require (
	github.com/jiva-studio/numen/libs/shared/netaddr v0.0.0
	golang.org/x/crypto v0.59.0
	pgregory.net/rapid v1.3.0
)

require golang.org/x/sys v0.50.0 // indirect

replace github.com/jiva-studio/numen/libs/shared/netaddr => ../netaddr
