package markread

import "github.com/google/uuid"

type Command struct {
	UserID         uuid.UUID
	NotificationID uuid.UUID
}
