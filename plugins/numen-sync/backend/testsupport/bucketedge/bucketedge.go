// Package bucketedge holds the S3 answers and checks of the stand-in bucket of the sync tests.
package bucketedge

import (
	"bytes"
	"crypto/md5" //nolint:gosec // Content-MD5 is the integrity header the Object Lock bucket requires, not a security hash.
	"encoding/base64"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// ReadUpload returns a copy of the upload that can be sent on, and its body.
func ReadUpload(r *http.Request) (*http.Request, []byte, error) {
	upload := r.Clone(r.Context())
	if r.Body == nil {
		upload.Body = http.NoBody
		return upload, nil, nil
	}
	body, err := io.ReadAll(r.Body)
	if closeErr := r.Body.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, nil, err
	}
	upload.Body = io.NopCloser(bytes.NewReader(body))
	upload.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
	return upload, body, nil
}

// HasContentMD5 reports whether the upload carries the Content-MD5 of its body.
func HasContentMD5(r *http.Request, body []byte) bool {
	sum := md5.Sum(body) //nolint:gosec // Content-MD5 is the integrity header the Object Lock bucket requires, not a security hash.
	return r.Header.Get("Content-MD5") == base64.StdEncoding.EncodeToString(sum[:])
}

// AnswerError returns an answer of the bucket with the status and an S3 error document.
func AnswerError(r *http.Request, status int) *http.Response {
	document := `<?xml version="1.0" encoding="UTF-8"?><Error><Code>` + strings.ReplaceAll(http.StatusText(status), " ", "") +
		`</Code><Message>the bucket of the test</Message></Error>`
	return &http.Response{
		Status: strconv.Itoa(status) + " " + http.StatusText(status), StatusCode: status, Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: http.Header{"Content-Type": {"application/xml"}}, Body: io.NopCloser(strings.NewReader(document)), Request: r,
		ContentLength: int64(len(document)),
	}
}
