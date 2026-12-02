package settings

import settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"

// ReadFeedValues reads the values the feed of the setting changes measures a change against: the values in
// force with the connections the providers detected, else the defaults.
type ReadFeedValues struct {
	list        *ListSettingValues
	addDetected func(settingsdomain.Values)
	handleError func(error)
}

// NewReadFeedValues returns the use case over list. addDetected adds the detected connections to the values
// read, and handleError receives the failure to list the defaults.
func NewReadFeedValues(list *ListSettingValues, addDetected func(settingsdomain.Values), handleError func(error)) *ReadFeedValues {
	return &ReadFeedValues{list: list, addDetected: addDetected, handleError: handleError}
}

// Read lists the values in force with the detected connections added.
func (u *ReadFeedValues) Read() (settingsdomain.Values, error) {
	values, err := u.list.Execute()
	u.addDetected(values)
	return values, err
}

// GetInitial lists the defaults, and passes the failure to do so on.
func (u *ReadFeedValues) GetInitial() settingsdomain.Values {
	values, err := u.list.ListDefaults()
	if err != nil {
		u.handleError(err)
	}
	return values
}
