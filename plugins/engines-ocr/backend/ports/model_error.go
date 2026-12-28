package ports

import "fmt"

// ModelError is a model of the recognizer that is not available. Role is what the recognizer reads with the model,
// and Model is its name or its path.
type ModelError struct {
	Role  string
	Model string
	Err   error
}

func (e *ModelError) Error() string {
	return fmt.Sprintf("the %s model %s is not available: %v; connect to the internet and run Recognize again", e.Role, e.Model, e.Err)
}

// Unwrap returns the reason the model is not available.
func (e *ModelError) Unwrap() error { return e.Err }
