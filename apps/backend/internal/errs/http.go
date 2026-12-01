package errs

import (
	"slices"
	"strings"
)

type FieldError struct {
	Field string `json:"field"`
	Error string `json:"error"`
}

type ActionType string

const (
	ActionTypeRedirect ActionType = "redirect"
)

type Action struct {
	Type    ActionType `json:"type"`
	Message string     `json:"message"`
	Value   string     `json:"value"`
}

type HTTPError struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Status   int    `json:"status"`
	Override bool   `json:"override"`
	// field level errors
	Errors []FieldError `json:"errors,omitempty"`
	// action to be taken
	Action *Action `json:"action,omitempty"`
	// underlying cause preserved for errors.Is / errors.As
	Err error `json:"-"`
}

func (e *HTTPError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

func (e *HTTPError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func (e *HTTPError) Is(target error) bool {
	if e == nil || target == nil {
		return e == target
	}
	t, ok := target.(*HTTPError)
	if !ok || t == nil {
		return false
	}
	return e.Status == t.Status && e.Code == t.Code
}

func (e *HTTPError) WithMessage(message string) *HTTPError {
	if e == nil {
		return nil
	}
	var actionCopy *Action
	if e.Action != nil {
		c := *e.Action
		actionCopy = &c
	}
	return &HTTPError{
		Code:     e.Code,
		Message:  message,
		Status:   e.Status,
		Override: e.Override,
		Errors:   slices.Clone(e.Errors),
		Action:   actionCopy,
		Err:      e.Err,
	}
}

func MakeUpperCaseWithUnderscores(str string) string {
	return strings.ToUpper(strings.ReplaceAll(str, " ", "_"))
}
