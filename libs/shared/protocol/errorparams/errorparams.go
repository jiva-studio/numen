// Package errorparams carries the params of a translated error in a failed call: the message of the error is a key of the
// locale files of a plugin, and a google.protobuf.Struct in its details holds the values of the parameters of the key.
package errorparams

import (
	"errors"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/structpb"
)

// NewError returns the failure of a call with the code, the key as its message and the params in its details.
func NewError(code connect.Code, key string, params map[string]string) *connect.Error {
	failure := connect.NewError(code, errors.New(key))
	if len(params) == 0 {
		return failure
	}
	fields := make(map[string]*structpb.Value, len(params))
	for name, value := range params {
		fields[name] = structpb.NewStringValue(value)
	}
	if detail, err := connect.NewErrorDetail(&structpb.Struct{Fields: fields}); err == nil {
		failure.AddDetail(detail)
	}
	return failure
}

// GetParams returns the params in the details of a failed call, and nil for an error that holds none.
func GetParams(err error) map[string]string {
	failure, ok := errors.AsType[*connect.Error](err)
	if !ok {
		return nil
	}
	for _, detail := range failure.Details() {
		value, err := detail.Value()
		if err != nil {
			continue
		}
		if message, ok := value.(*structpb.Struct); ok {
			return readParams(message)
		}
	}
	return nil
}

func readParams(message *structpb.Struct) map[string]string {
	params := make(map[string]string, len(message.GetFields()))
	for name, field := range message.GetFields() {
		params[name] = field.GetStringValue()
	}
	return params
}
