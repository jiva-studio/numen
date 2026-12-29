package hostvault

import (
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
)

// sessionAccess is what the groups of the vault read of the session: the vault of a call, and the
// notice that a call changed a file.
type sessionAccess interface {
	open() (domain.Vault, error)
	ReportWrites(domain.VaultID, ...error)
}

// NewAccess returns the capabilities of the open vault the way hostendpoint serves them, each in the
// group that answers it. Each group reads the vault of a call through session.
func NewAccess(
	session Session, files Files, writer Writer, lookups Lookups, arranger Arranger, stores Stores,
) *vault.Access {
	session.rebuild = func(found domain.Vault) *vault.Access {
		return NewAccess(session.selectVault(found), files, writer, lookups, arranger, stores)
	}
	files.session, writer.session, lookups.Notes.session, lookups.Changes.session, lookups.Links.session, arranger.session, stores.session =
		&session, &session, &session, &session, &session, &session, &session
	var ops vault.FileOperations = writer
	var writes vault.FileWriter = writer
	if files.Data.Write != nil {
		data := dataWriter{FileWriter: writer, FileOperations: writer, data: files.Data.Write, staged: writer, session: &session}
		ops, writes = data, data
	}
	var reads vault.FileReader = files
	var ranges vault.FileRanges = files
	if files.Data.Read != nil {
		data := dataReader{FileReader: files, FileRanges: files, data: files.Data.Read, session: &session}
		reads, ranges = data, data
	}
	return &vault.Access{
		Notes: lookups.Notes, Frontmatter: lookups.Changes, FileChanges: lookups.Changes, Links: lookups.Links,
		Files: reads, Ranges: ranges, Ops: ops, Writer: writes, Arranger: arranger, LinkEditor: LinkEditor{arranger},
		Watch: &session, Switch: &session, Storage: stores,
		Locks: writer.Locks, Absent: writer.newAbsent(),
	}
}
