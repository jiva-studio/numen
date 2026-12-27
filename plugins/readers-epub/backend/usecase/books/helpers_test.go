package books

import (
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

func openVault(files host.FileReader) func(domain.VaultID) host.FileReader {
	return func(domain.VaultID) host.FileReader { return files }
}

func codeOf(err error) Kind {
	if failure, ok := errors.AsType[*Error](err); ok {
		return failure.Kind
	}
	return 0
}
