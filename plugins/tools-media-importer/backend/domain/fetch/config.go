package fetch

// Config lists the programs that this machine uses to access a video site, and the largest copy they
// may download, 0 for no limit.
type Config struct {
	Video       Tool
	Sound       Tool
	CopyMaxSize int64
}

// Tool is a program this machine holds.
type Tool struct {
	Command     []string
	Arguments   []string
	Environment map[string]string
}

// NewDefaultConfig is the programs PATH and the host name.
func NewDefaultConfig() Config {
	// gomutants:disable-next-line RETURN_ZERO reason="explicit nil fields equal zero Config"
	return Config{
		Video:       Tool{Command: nil, Arguments: nil, Environment: nil},
		Sound:       Tool{Command: nil, Arguments: nil, Environment: nil},
		CopyMaxSize: 0,
	}
}
