package adapter

import (
	"errors"
)

var (
	ErrUnavailable = errors.New("adapter unavailable")
	ErrOwnership   = errors.New("ownership conflict")
	ErrInvalidPlan = errors.New("invalid projection")
)
