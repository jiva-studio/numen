//go:build !numen_debug

package service

import "github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/engines"

func chooseOpener(normal engines.Opener) engines.Opener { return normal }
