package settings

// Header is what a settings file says about itself rather than about settings: the shape it was written
// at and the notices about its contents shown to the user.
type Header struct {
	Version int
	Notices []Notice
}

// Notice is one line about the contents of the settings file. Text is the key of a sentence of the core and Params
// are its values. Cause is the technical error behind it, for the terminal and the log, and nil for none.
type Notice struct {
	Text   string
	Params map[string]string
	Cause  error
}
