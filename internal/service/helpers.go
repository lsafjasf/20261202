package service

// ValidationError describes a client-facing business rule failure.
type ValidationError struct{ msg string }

func (e *ValidationError) Error() string { return e.msg }

func errInvalid(msg string) error { return &ValidationError{msg: msg} }
