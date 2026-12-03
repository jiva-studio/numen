package provision

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
)

// ErrChecksum is a download whose bytes do not hold the checksum the requirement pins.
var ErrChecksum = errors.New("the download does not hold the pinned checksum")

const (
	tempPrefix       = ".tmp."
	progressInterval = 100 * time.Millisecond
)

// transfer is one file fetched from an address.
type transfer struct {
	client         *http.Client
	maxBytes       int64
	address        string
	dest           string
	sum            string
	backoff        backoff
	clock          machineport.Clock
	handleDigest   func(string)
	handleProgress func(count, total int64)
}

// newClient is the client a download uses; downloadTransport says how it reaches an address.
func newClient() *http.Client {
	return newClientWithProxy(http.ProxyFromEnvironment)
}

func newClientWithProxy(proxy func(*http.Request) (*url.URL, error)) *http.Client {
	return &http.Client{
		Transport: newTransport(proxy),
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if request.URL.Scheme != "https" {
				return fmt.Errorf("%s redirects to %s", via[len(via)-1].URL, request.URL)
			}
			if len(via) >= 10 {
				return fmt.Errorf("%s redirects ten times", via[0].URL)
			}
			return nil
		},
	}
}

func (t transfer) fetch(ctx context.Context) error {
	dir := filepath.Dir(t.dest)
	part, err := claimPartial(dir)
	if err != nil {
		return err
	}
	err = retry(ctx, t.backoff, isTransient, func() error { return t.append(ctx, part) })
	if err != nil {
		if errors.Is(err, ErrChecksum) || errors.Is(err, ErrTooLarge) {
			return errors.Join(err, os.Remove(part))
		}
		return err
	}
	return renameInFolder(ctx, part, t.dest)
}

func claimPartial(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var partial string
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), tempPrefix) {
			continue
		}
		if partial == "" {
			partial = filepath.Join(dir, entry.Name())
			continue
		}
		if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil {
			return "", err
		}
	}
	if partial != "" {
		return partial, nil
	}
	return filepath.Join(dir, tempPrefix+uuid.NewString()), nil
}

func (t transfer) append(ctx context.Context, part string) (err error) {
	hasher, offset, err := t.getPartialHash(part)
	if err != nil {
		return err
	}
	request, err := t.newRequest(ctx, offset)
	if err != nil {
		return err
	}
	answer, err := t.client.Do(request)
	if err != nil {
		return fmt.Errorf("fetching %s: %w", t.address, err)
	}
	defer closeAndJoin(&err, answer.Body)

	offset, isComplete, err := t.getStart(answer, hasher, offset)
	if err != nil || isComplete {
		return err
	}
	total := answer.ContentLength
	if total >= 0 {
		total += offset
	}
	body, err := t.limitBody(answer.Body, offset, total)
	if err != nil {
		return err
	}
	byteCount, err := t.store(part, body, hasher, offset, total)
	if err != nil {
		return fmt.Errorf("fetching %s: %w", t.address, err)
	}
	return t.finish(hasher, offset+byteCount)
}

func (t transfer) getPartialHash(part string) (hash.Hash, int64, error) {
	hasher := sha256.New()
	if t.sum == "" {
		// A URL without a pinned sum can serve different bytes between attempts.
		return hasher, 0, nil
	}
	offset, err := hashExisting(part, hasher)
	return hasher, offset, err
}

func (t transfer) newRequest(ctx context.Context, offset int64) (*http.Request, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, t.address, nil)
	if err != nil {
		return nil, err
	}
	if offset > 0 {
		request.Header.Set("Range", "bytes="+strconv.FormatInt(offset, 10)+"-")
	}
	return request, nil
}

func (t transfer) store(part string, body io.Reader, hasher hash.Hash, offset, total int64) (int64, error) {
	flags := os.O_WRONLY | os.O_CREATE
	if offset == 0 {
		flags |= os.O_TRUNC
	} else {
		flags |= os.O_APPEND
	}
	file, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		return 0, err
	}
	byteCount, err := copyProgress(t.clock, io.MultiWriter(file, hasher), body, offset, total, t.handleProgress)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return byteCount, err
}

func (t transfer) finish(hasher hash.Hash, size int64) error {
	found := hex.EncodeToString(hasher.Sum(nil))
	if t.sum != "" && found != t.sum {
		return fmt.Errorf("%w: %s holds %s, and %s is pinned", ErrChecksum, t.address, found, t.sum)
	}
	if t.handleDigest != nil {
		t.handleDigest(found)
	}
	if t.handleProgress != nil {
		t.handleProgress(size, size)
	}
	return nil
}

func hashExisting(path string, hasher hash.Hash) (_ int64, err error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer closeAndJoin(&err, file)
	return io.Copy(hasher, file)
}

func copyProgress(clock machineport.Clock, dst io.Writer, src io.Reader, offset, total int64, handleProgress func(count, total int64)) (int64, error) {
	buffer := make([]byte, 64*1024)
	var byteCount int64
	last := clock.Now()
	for {
		count, readErr := src.Read(buffer)
		if count > 0 {
			if _, err := dst.Write(buffer[:count]); err != nil {
				return byteCount, err
			}
			byteCount += int64(count)
			if handleProgress != nil && clock.Now().Sub(last) >= progressInterval {
				handleProgress(offset+byteCount, total)
				last = clock.Now()
			}
		}
		if errors.Is(readErr, io.EOF) {
			return byteCount, nil
		}
		if readErr != nil {
			return byteCount, readErr
		}
	}
}

// statusError is an HTTP answer that is not the file.
type statusError struct {
	address string
	status  string
	code    int
}

func (e *statusError) Error() string { return fmt.Sprintf("fetching %s: %s", e.address, e.status) }

func isTransient(err error) bool {
	if errors.Is(err, ErrChecksum) || errors.Is(err, ErrTooLarge) || errors.Is(err, ErrPrivateAddress) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	if status, ok := errors.AsType[*statusError](err); ok {
		return status.code >= 500 || status.code == http.StatusTooManyRequests
	}

	return !isAccessDenied(err)
}

func (t transfer) getStart(answer *http.Response, hasher hash.Hash, offset int64) (int64, bool, error) {
	switch {
	case answer.StatusCode == http.StatusRequestedRangeNotSatisfiable && offset > 0:
		return offset, true, t.finish(hasher, offset)
	case answer.StatusCode == http.StatusPartialContent && offset > 0:
		return offset, false, nil
	case answer.StatusCode == http.StatusOK:
		hasher.Reset()
		return 0, false, nil
	default:
		return 0, false, &statusError{address: t.address, status: answer.Status, code: answer.StatusCode}
	}
}
