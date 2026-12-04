package upload

import (
	"context"
	"crypto/sha256"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/upload/parts"
)

type run struct {
	deps  Deps
	parts *parts.SendParts
	in    transfer.UploadInput
	plain *parts.PlainFile
}

func (r *run) execute(ctx context.Context) (transfer.UploadResult, error) {
	source := r.deps.Host.GetTransfers(r.in.Vault)
	r.plain = parts.NewPlainFile(func(start, length int64) (host.ByteRange, error) {
		return source.ReadBytes(ctx, r.in.Path, start, length)
	}, r.in.Stat)
	key, salt, err := r.newSecrets()
	if err != nil {
		return transfer.UploadResult{}, err
	}
	sealer, err := r.deps.Cipher.NewSealer(key, [16]byte(r.in.FileID), salt, r.in.Stat.Size)
	if err != nil {
		return transfer.UploadResult{}, err
	}
	if !isBig(sealer.GetStoredSize()) {
		return r.sendWhole(ctx, key)
	}
	return r.parts.Execute(ctx, r.in, r.plain, key, salt)
}

func (r *run) newSecrets() (key [32]byte, salt [16]byte, err error) {
	if _, err := r.deps.Random.Read(key[:]); err != nil {
		return key, salt, fmt.Errorf("make the key of a file: %w", err)
	}
	salt, err = r.deps.Cipher.GenerateSalt(r.deps.Random)
	return key, salt, err
}

func (r *run) sendWhole(ctx context.Context, key [32]byte) (transfer.UploadResult, error) {
	whole, err := readAll(r.plain, r.in.Stat.Size)
	if err != nil {
		return transfer.UploadResult{}, err
	}
	if note.Hash(whole) != r.in.Stat.Hash {
		return transfer.UploadResult{}, ErrFileChanged
	}
	if err := r.plain.Check(); err != nil {
		return transfer.UploadResult{}, err
	}
	blob, err := r.deps.Cipher.Seal(r.deps.Random, key, [16]byte(r.in.FileID), whole, isText(r.in.Path))
	if err != nil {
		return transfer.UploadResult{}, err
	}
	up, err := r.deps.Uploads.Start(ctx, r.in.RemoteID, int64(len(blob)))
	if err != nil {
		return transfer.UploadResult{}, err
	}
	if err := r.deps.Uploads.PutPart(ctx, up, 1, blob); err != nil {
		return transfer.UploadResult{}, err
	}
	if err := r.deps.Uploads.Finish(ctx, up); err != nil {
		return transfer.UploadResult{}, err
	}
	return transfer.UploadResult{BlobID: up.Blob, BlobHash: sha256.Sum256(blob), BlobSize: uint64(len(blob)), Key: key}, nil
}
