package domainerrors

import (
	"errors"
	"slices"
)

var (
	ErrInvalidUserID         = errors.New("invalid user id")
	ErrInvalidNotificationID = errors.New("invalid notification id")
	ErrInvalidEventID        = errors.New("invalid event id")
	ErrInvalidEventType      = errors.New("invalid event type")
	ErrInvalidEventTime      = errors.New("invalid event time")
	ErrInvalidPayload        = errors.New("invalid payload")
	ErrInvalidLimit          = errors.New("limit must be between 1 and 100")
	ErrInvalidCursor         = errors.New("invalid cursor")

	ErrNotificationNotFound = errors.New("notification not found")
)

var validation = []error{
	ErrInvalidUserID,
	ErrInvalidNotificationID,
	ErrInvalidEventID,
	ErrInvalidEventType,
	ErrInvalidEventTime,
	ErrInvalidPayload,
	ErrInvalidLimit,
	ErrInvalidCursor,
}

// IsValidation reports whether the input caused the error, so that repeating
// the same request cannot succeed.
func IsValidation(err error) bool {
	return slices.ContainsFunc(validation, func(target error) bool { return errors.Is(err, target) })
}
