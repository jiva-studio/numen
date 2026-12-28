package devicelanguage

import "golang.org/x/sys/windows"

// GetTag returns the first of the display languages of the person as a BCP-47 tag, empty where the system names none.
func GetTag() string {
	languages, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(languages) == 0 {
		return ""
	}
	return languages[0]
}
