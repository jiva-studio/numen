//go:build !windows

package filedialog

func getDocumentsFolder(home string) string {
	return getHomeDocumentsFolder(home)
}
