package rabbitmq

import (
	"errors"
	"fmt"
	"testing"

	amqp "github.com/rabbitmq/amqp091-go"
)

func TestPermanentSurvivesWrapping(t *testing.T) {
	cause := errors.New("malformed")
	err := fmt.Errorf("decode: %w", Permanent(cause))
	var permanent permanentError
	if !errors.As(err, &permanent) || !errors.Is(err, cause) {
		t.Fatalf("permanent error lost its mark or its cause: %v", err)
	}
	if Permanent(nil) != nil {
		t.Fatal("a nil error became permanent")
	}
}

func TestRetryCount(t *testing.T) {
	for _, tc := range []struct {
		name    string
		headers amqp.Table
		want    int32
	}{
		{"no headers", nil, 0},
		{"counted", amqp.Table{"retries": int32(2)}, 2},
		{"another header", amqp.Table{"other": int32(2)}, 0},
		{"negative", amqp.Table{"retries": int32(-1)}, 0},
		{"wrong type", amqp.Table{"retries": "2"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := RetryCount(amqp.Delivery{Headers: tc.headers}, "retries"); got != tc.want {
				t.Fatalf("got %d, want %d", got, tc.want)
			}
		})
	}
}
