package tools

import (
	"regexp"

	"github.com/biaobiaobiao108/gogoclaw/pkg/media"
	fstools "github.com/biaobiaobiao108/gogoclaw/pkg/tools/fs"
)

type (
	ReadFileTool        = fstools.ReadFileTool
	ReadFileLinesTool   = fstools.ReadFileLinesTool
	WriteFileTool       = fstools.WriteFileTool
	ListDirTool         = fstools.ListDirTool
	EditFileTool        = fstools.EditFileTool
	AppendFileTool      = fstools.AppendFileTool
	LoadImageTool       = fstools.LoadImageTool
	SendFileTool        = fstools.SendFileTool
	ExtractDocumentTool = fstools.ExtractDocumentTool
	SearchFilesTool     = fstools.SearchFilesTool
)

const (
	MaxReadFileSize        = fstools.MaxReadFileSize
	DefaultMaxEditFileSize = fstools.DefaultMaxEditFileSize
)

func NewReadFileTool(
	workspace string,
	restrict bool,
	maxReadFileSize int,
	allowPaths ...[]*regexp.Regexp,
) *ReadFileTool {
	return fstools.NewReadFileTool(workspace, restrict, maxReadFileSize, allowPaths...)
}

func NewReadFileBytesTool(
	workspace string,
	restrict bool,
	maxReadFileSize int,
	allowPaths ...[]*regexp.Regexp,
) *ReadFileTool {
	return fstools.NewReadFileBytesTool(workspace, restrict, maxReadFileSize, allowPaths...)
}

func NewReadFileLinesTool(
	workspace string,
	restrict bool,
	maxReadFileSize int,
	allowPaths ...[]*regexp.Regexp,
) *ReadFileLinesTool {
	return fstools.NewReadFileLinesTool(workspace, restrict, maxReadFileSize, allowPaths...)
}

func NewWriteFileTool(
	workspace string,
	restrict bool,
	allowPaths ...[]*regexp.Regexp,
) *WriteFileTool {
	return fstools.NewWriteFileTool(workspace, restrict, allowPaths...)
}

func NewListDirTool(
	workspace string,
	restrict bool,
	allowPaths ...[]*regexp.Regexp,
) *ListDirTool {
	return fstools.NewListDirTool(workspace, restrict, allowPaths...)
}

func NewExtractDocumentTool(
	workspace string,
	restrict bool,
	allowPaths ...[]*regexp.Regexp,
) *ExtractDocumentTool {
	return fstools.NewExtractDocumentTool(workspace, restrict, allowPaths...)
}

func NewSearchFilesTool(
	workspace string,
	restrict bool,
	allowPaths ...[]*regexp.Regexp,
) *SearchFilesTool {
	return fstools.NewSearchFilesTool(workspace, restrict, allowPaths...)
}

func NewEditFileTool(
	workspace string,
	restrict bool,
	allowPaths ...[]*regexp.Regexp,
) *EditFileTool {
	return fstools.NewEditFileTool(workspace, restrict, allowPaths...)
}

func NewEditFileToolWithLimit(
	workspace string,
	restrict bool,
	maxFileSize int64,
	allowPaths ...[]*regexp.Regexp,
) *EditFileTool {
	return fstools.NewEditFileToolWithLimit(workspace, restrict, maxFileSize, allowPaths...)
}

func NewAppendFileTool(
	workspace string,
	restrict bool,
	allowPaths ...[]*regexp.Regexp,
) *AppendFileTool {
	return fstools.NewAppendFileTool(workspace, restrict, allowPaths...)
}

func NewAppendFileToolWithLimit(
	workspace string,
	restrict bool,
	maxFileSize int64,
	allowPaths ...[]*regexp.Regexp,
) *AppendFileTool {
	return fstools.NewAppendFileToolWithLimit(workspace, restrict, maxFileSize, allowPaths...)
}

func NewLoadImageTool(
	workspace string,
	restrict bool,
	maxFileSize int,
	store media.MediaStore,
	allowPaths ...[]*regexp.Regexp,
) *LoadImageTool {
	return fstools.NewLoadImageTool(workspace, restrict, maxFileSize, store, allowPaths...)
}

func NewSendFileTool(
	workspace string,
	restrict bool,
	maxFileSize int,
	store media.MediaStore,
	allowPaths ...[]*regexp.Regexp,
) *SendFileTool {
	return fstools.NewSendFileTool(workspace, restrict, maxFileSize, store, allowPaths...)
}
