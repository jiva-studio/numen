package editor

import (
	"net/http"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/contenttype"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/csp"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
)

func setAssetHeaders(head http.Header, opened file.VaultFile) {
	head.Set("X-Content-Type-Options", "nosniff")
	if !opened.IsShownInline {
		head.Set("Content-Type", "application/octet-stream")
		head.Set("Content-Disposition", "attachment")
		return
	}
	head.Set("Content-Type", opened.MediaType)
	if contenttype.IsMarkup(domain.ContentType(opened.MediaType)) {
		head.Set("Content-Security-Policy", csp.GetPictureOnlyPolicy())
	}
}
