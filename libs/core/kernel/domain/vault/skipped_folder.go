package vault

import "context"

type skippedFolderKey struct{}

// WithSkippedFolders returns a context under which a walk of the vault calls report with the path of each folder
// below the vault root that it could not list and skipped.
func WithSkippedFolders(ctx context.Context, report func(path string)) context.Context {
	return context.WithValue(ctx, skippedFolderKey{}, report)
}

// ReportSkippedFolder passes path to the report WithSkippedFolders set on ctx, and does nothing without one.
func ReportSkippedFolder(ctx context.Context, path string) {
	if report, ok := ctx.Value(skippedFolderKey{}).(func(string)); ok {
		report(path)
	}
}
