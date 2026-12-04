package settings

import (
	"strconv"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

// WriteLogLevel keeps the log level in the settings of the application, under logging.level.
type WriteLogLevel struct {
	write *WriteSettings
}

// NewWriteLogLevel makes the use case over the write of the settings.
func NewWriteLogLevel(write *WriteSettings) *WriteLogLevel {
	return &WriteLogLevel{write: write}
}

// Execute writes the level to the logging level setting of the application.
func (u *WriteLogLevel) Execute(level logs.Level) error {
	return u.write.Execute([]settingsdomain.Setting{{Path: []string{settingsdomain.AppOwner, "logging", "level"}, JSON: strconv.Quote(level.String())}})
}
