package recordnotification

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Command struct {
	UserID     uuid.UUID
	EventID    uuid.UUID
	EventType  string
	Payload    json.RawMessage
	OccurredAt time.Time
}
