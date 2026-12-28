package settings

import (
	"errors"
	"strconv"

	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/locales"
)

const (
	valueIgnored = "settings.valueIgnored"
	paramOwner   = "owner"
	paramPath    = "path"
	paramReason  = "reason"
	paramValue   = "value"
)

// AddNotice records one line about the file's contents, shown to the user: text is the key of a sentence of the core
// and params are its values.
func (f *File) AddNotice(text string, params map[string]string) {
	f.Header.Notices = append(f.Header.Notices, settingsdomain.Notice{Text: text, Params: params})
}

// ListNoticeTexts returns the English sentences of the notices, for the terminal and the log.
func ListNoticeTexts(notices []settingsdomain.Notice) []string {
	texts := make([]string, 0, len(notices))
	for _, notice := range notices {
		texts = append(texts, locales.GetEnglishText(notice.Text, notice.Params))
	}
	return texts
}

func (f *File) addValueNotice(path string, err error) {
	if outside, isOutside := errors.AsType[*settingsdomain.RangeError](err); isOutside {
		f.AddNotice("settings.valueIgnored.outOfRange", map[string]string{paramPath: path, paramValue: outside.Number, "min": outside.Min, "max": outside.Max})
		return
	}
	if option, isOption := errors.AsType[*settingsdomain.OptionError](err); isOption {
		f.AddNotice(getOptionText(option), map[string]string{paramPath: path, paramValue: option.Value, "registry": option.Registry})
		return
	}
	if text := getValueText(err); text != valueIgnored {
		f.AddNotice(text, map[string]string{paramPath: path})
		return
	}
	f.AddNotice(valueIgnored, map[string]string{paramReason: err.Error()})
}

func getOptionText(option *settingsdomain.OptionError) string {
	if option.Registry == "" {
		return "settings.valueIgnored.notAnOption"
	}
	return "settings.valueIgnored.notListed"
}

func getValueText(err error) string {
	switch {
	case errors.Is(err, settingsdomain.ErrNotDiscoverable):
		return valueIgnored
	case errors.Is(err, settingsdomain.ErrUndeclared):
		return "settings.valueIgnored.undeclared"
	case errors.Is(err, settingsdomain.ErrExpectedBoolean):
		return "settings.valueIgnored.expectedBoolean"
	case errors.Is(err, settingsdomain.ErrExpectedNumber):
		return "settings.valueIgnored.expectedNumber"
	case errors.Is(err, settingsdomain.ErrExpectedString):
		return "settings.valueIgnored.expectedString"
	case errors.Is(err, settingsdomain.ErrExpectedStrings):
		return "settings.valueIgnored.expectedStrings"
	}
	return valueIgnored
}

func (f *File) addRowNotice(path string, issue settingsdomain.RowIssue) {
	params := map[string]string{paramPath: path, "row": strconv.Itoa(issue.Index)}
	limit, isBeyondMax := errors.AsType[*settingsdomain.RangeError](issue.Reason)
	option, isUnknown := errors.AsType[*settingsdomain.OptionError](issue.Reason)
	switch {
	case isBeyondMax:
		params["max"] = limit.Max
		f.AddNotice("settings.rowIgnored.tooMany", params)
	case isUnknown:
		params["connection"] = option.Value
		f.AddNotice("settings.rowIgnored.unknownConnection", params)
	case errors.Is(issue.Reason, settingsdomain.ErrRepeatedRow):
		f.AddNotice("settings.rowIgnored.repeated", params)
	default:
		params[paramReason] = issue.Reason.Error()
		f.AddNotice("settings.rowIgnored", params)
	}
}
