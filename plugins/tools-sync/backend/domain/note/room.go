package note

const maxHeld = 100_000

// CheckRoom refuses a list that already holds the most changes a pull may hold.
func CheckRoom(held int) error {
	if held >= maxHeld {
		return ErrTooManyPages
	}
	return nil
}
