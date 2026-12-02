package file

import (
	"context"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// foldersCalls are the calls the Folders part answers: it lists what the folders hold and makes folders.
type foldersCalls interface {
	ListFiles(
		ctx context.Context, r *connect.Request[v1.ListFilesRequest],
	) (*connect.Response[v1.ListFilesResponse], error)
	ListFileKinds(
		ctx context.Context, r *connect.Request[v1.ListFileKindsRequest],
	) (*connect.Response[v1.ListFileKindsResponse], error)
	CreateFolder(
		ctx context.Context, r *connect.Request[v1.CreateFolderRequest],
	) (*connect.Response[v1.CreateFolderResponse], error)
}

// changesCalls are the calls the Changes part answers: it moves and removes files.
type changesCalls interface {
	MoveFile(
		ctx context.Context, r *connect.Request[v1.MoveFileRequest],
	) (*connect.Response[v1.MoveFileResponse], error)
	RemoveFile(
		ctx context.Context, r *connect.Request[v1.RemoveFileRequest],
	) (*connect.Response[v1.RemoveFileResponse], error)
	EmptyTrash(
		ctx context.Context, r *connect.Request[v1.EmptyTrashRequest],
	) (*connect.Response[v1.EmptyTrashResponse], error)
}

// downloadsCalls are the calls the Downloads part answers: it fills and drops the files the provider keeps.
type downloadsCalls interface {
	FetchFile(
		ctx context.Context, r *connect.Request[v1.FetchFileRequest],
	) (*connect.Response[v1.FetchFileResponse], error)
	DropDownload(
		ctx context.Context, r *connect.Request[v1.DropDownloadRequest],
	) (*connect.Response[v1.DropDownloadResponse], error)
	GetDownloadProgress(
		ctx context.Context, r *connect.Request[v1.GetDownloadProgressRequest],
	) (*connect.Response[v1.GetDownloadProgressResponse], error)
}

// textsCalls are the calls the Texts part answers: it reads and writes whole text files.
type textsCalls interface {
	ReadTextFile(
		ctx context.Context, r *connect.Request[v1.ReadTextFileRequest],
	) (*connect.Response[v1.ReadTextFileResponse], error)
	WriteTextFile(
		ctx context.Context, r *connect.Request[v1.WriteTextFileRequest],
	) (*connect.Response[v1.WriteTextFileResponse], error)
}
