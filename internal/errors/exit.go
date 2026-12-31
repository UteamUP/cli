package errors

import "fmt"

// ExitCodeError ends the process with a documented exit code after the command has
// already written its result. main prints no extra error line for it.
type ExitCodeError struct {
	Code int
}

func (e *ExitCodeError) Error() string {
	return fmt.Sprintf("exit code %d", e.Code)
}
