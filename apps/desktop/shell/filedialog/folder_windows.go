package filedialog

import "golang.org/x/sys/windows"

func getDocumentsFolder(home string) string {
	if documents, err := windows.KnownFolderPath(windows.FOLDERID_Documents, 0); err == nil {
		return documents
	}
	return getHomeDocumentsFolder(home)
}
