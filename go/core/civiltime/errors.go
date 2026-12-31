package civiltime

import "fmt"

// Code says why a call was refused. The codes are the same in every
// language.
type Code string

const (
	CodeInvalidZone   Code = "invalid_zone"
	CodeInvalidDate   Code = "invalid_date"
	CodeInvalidTime   Code = "invalid_time"
	CodeInvalidOption Code = "invalid_option"
	CodeSkippedTime   Code = "skipped_time"
	CodeDoubledTime   Code = "doubled_time"
	CodeUnrecognized  Code = "unrecognized"
	CodeOutOfRange    Code = "out_of_range"
)

// Error is every refusal of this package. errors.Is matches on the code.
type Error struct {
	Code   Code
	Detail string
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Detail }

// Is reports whether target is an *Error with the same code.
func (e *Error) Is(target error) bool {
	other, ok := target.(*Error)
	return ok && other.Code == e.Code
}

// One sentinel per code, for errors.Is.
var (
	ErrInvalidZone   = &Error{Code: CodeInvalidZone}
	ErrInvalidDate   = &Error{Code: CodeInvalidDate}
	ErrInvalidTime   = &Error{Code: CodeInvalidTime}
	ErrInvalidOption = &Error{Code: CodeInvalidOption}
	ErrSkippedTime   = &Error{Code: CodeSkippedTime}
	ErrDoubledTime   = &Error{Code: CodeDoubledTime}
	ErrUnrecognized  = &Error{Code: CodeUnrecognized}
	ErrOutOfRange    = &Error{Code: CodeOutOfRange}
)

func refuse(code Code, format string, args ...any) error {
	return &Error{Code: code, Detail: fmt.Sprintf(format, args...)}
}
