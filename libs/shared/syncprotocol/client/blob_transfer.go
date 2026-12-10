package client

import (
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec // Content-MD5 is the integrity header the Object Lock bucket requires, not a security hash.
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
)

const maxErrorBodySize = 64 << 10

// StorageError is an answer of the blob storage outside 2xx: its HTTP status and, when the body is an S3 error
// document, its Code and Message.
type StorageError struct {
	Operation string
	Status    int
	Code      string
	Message   string
}

func (e StorageError) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("%s: the storage answered %d", e.Operation, e.Status)
	}
	return fmt.Sprintf("%s: the storage answered %d %s: %s", e.Operation, e.Status, e.Code, e.Message)
}

// PutBlob uploads the body to a presigned URL with one PUT. It sends no bearer and no protocol version: the
// URL carries the permission. An answer outside 2xx is a StorageError.
func PutBlob(ctx context.Context, httpClient *http.Client, url string, body []byte) (err error) {
	request, err := newUploadRequest(ctx, url, body)
	if err != nil {
		return fmt.Errorf("prepare the upload of a blob: %w", err)
	}
	response, err := withoutRedirects(httpClient).Do(request)
	if err != nil {
		return fmt.Errorf("upload a blob: %w", redactURL(err))
	}
	defer closeBody(response, &err)
	return checkTransferStatus("upload a blob", response)
}

// GetBlob downloads the body from a presigned URL with one GET, with no bearer and no protocol version. It
// refuses a body larger than syncprotocol.MaxBlobSize.
func GetBlob(ctx context.Context, httpClient *http.Client, url string) (blob []byte, err error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("prepare the download of a blob: %w", err)
	}
	response, err := withoutRedirects(httpClient).Do(request)
	if err != nil {
		return nil, fmt.Errorf("download a blob: %w", redactURL(err))
	}
	defer closeBody(response, &err)
	if err := checkTransferStatus("download a blob", response); err != nil {
		return nil, err
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, syncprotocol.MaxBlobSize+1))
	if err != nil {
		return nil, fmt.Errorf("download a blob: %w", redactURL(err))
	}
	if len(body) > syncprotocol.MaxBlobSize {
		return nil, fmt.Errorf("download a blob: the body is larger than %d bytes", syncprotocol.MaxBlobSize)
	}
	return body, nil
}

func checkTransferStatus(operation string, response *http.Response) error {
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return describeTransferError(operation, response)
	}
	return nil
}

func describeTransferError(operation string, response *http.Response) StorageError {
	failure := StorageError{Operation: operation, Status: response.StatusCode, Code: "", Message: ""}
	if response.Body == nil {
		return failure
	}
	var document struct {
		Code    string `xml:"Code"`
		Message string `xml:"Message"`
	}
	if xml.NewDecoder(io.LimitReader(response.Body, maxErrorBodySize)).Decode(&document) == nil {
		failure.Code, failure.Message = document.Code, document.Message
	}
	return failure
}

func closeBody(response *http.Response, err *error) {
	if closeErr := response.Body.Close(); closeErr != nil {
		*err = errors.Join(*err, closeErr)
	}
}

// PutPart uploads one part of a multipart upload to a presigned URL with one PUT. It sends no bearer and no
// protocol version. An answer outside 2xx is a StorageError.
func PutPart(ctx context.Context, httpClient *http.Client, url string, body []byte) (err error) {
	request, err := newUploadRequest(ctx, url, body)
	if err != nil {
		return fmt.Errorf("prepare the upload of a part: %w", err)
	}
	response, err := withoutRedirects(httpClient).Do(request)
	if err != nil {
		return fmt.Errorf("upload a part: %w", redactURL(err))
	}
	defer closeBody(response, &err)
	return checkTransferStatus("upload a part", response)
}

// GetBlobPart downloads the size bytes of a blob from the byte from with one presigned GET, with no bearer and no
// protocol version. It accepts 206 with exactly size bytes, and refuses a size above syncprotocol.MaxBlobSize.
func GetBlobPart(ctx context.Context, httpClient *http.Client, url string, from, size int64) (part []byte, err error) {
	if from < 0 || size <= 0 || size > syncprotocol.MaxBlobSize {
		return nil, fmt.Errorf("download a part: %d bytes from %d is not a part of a blob", size, from)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("prepare the download of a part: %w", err)
	}
	request.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", from, from+size-1))
	response, err := withoutRedirects(httpClient).Do(request)
	if err != nil {
		return nil, fmt.Errorf("download a part: %w", redactURL(err))
	}
	defer closeBody(response, &err)
	if response.StatusCode != http.StatusPartialContent {
		return nil, describeTransferError("download a part", response)
	}
	part, err = io.ReadAll(io.LimitReader(response.Body, size+1))
	if err != nil {
		return nil, fmt.Errorf("download a part: %w", redactURL(err))
	}
	if int64(len(part)) != size {
		return nil, fmt.Errorf("download a part: the storage sent %d bytes of %d: %w", len(part), size, io.ErrUnexpectedEOF)
	}
	return part, nil
}

// GetBlobRange starts a presigned GET at the byte from and returns the streamed body; the caller closes it. It
// accepts 206, or 200 when from is 0.
func GetBlobRange(ctx context.Context, httpClient *http.Client, url string, from int64) (io.ReadCloser, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("prepare the download of a range: %w", err)
	}
	request.Header.Set("Range", fmt.Sprintf("bytes=%d-", from))
	response, err := withoutRedirects(httpClient).Do(request)
	if err != nil {
		return nil, fmt.Errorf("download a range: %w", redactURL(err))
	}
	return takeRangeBody(response, from)
}

func takeRangeBody(response *http.Response, from int64) (io.ReadCloser, error) {
	if response.StatusCode == http.StatusPartialContent || (response.StatusCode == http.StatusOK && from == 0) {
		return response.Body, nil
	}
	storageError := describeTransferError("download a range", response)
	if closeErr := response.Body.Close(); closeErr != nil {
		return nil, fmt.Errorf("%w: %w", storageError, closeErr)
	}
	return nil, storageError
}

func newUploadRequest(ctx context.Context, url string, body []byte) (*http.Request, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	// A bucket with Object Lock refuses a write without Content-MD5.
	sum := md5.Sum(body) //nolint:gosec // Content-MD5 is the integrity header the Object Lock bucket requires, not a security hash.
	request.Header.Set("Content-MD5", base64.StdEncoding.EncodeToString(sum[:]))
	return request, nil
}
