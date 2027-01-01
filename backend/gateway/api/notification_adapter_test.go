package api

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	notificationsapi "github.com/victorinolavida/notifications/api"
	"github.com/victorinolavida/pkg/apperror"
)

func TestCursorRoundTrip(t *testing.T) {
	want := notificationsapi.Cursor{ID: "last", CreatedAt: time.Date(2027, 1, 1, 10, 0, 0, 123456000, time.UTC)}
	value, err := encodeCursor(&want)
	require.NoError(t, err)
	got, err := decodeCursor(*value)
	require.NoError(t, err)
	require.Equal(t, want, *got)

	value, err = encodeCursor(nil)
	require.NoError(t, err)
	require.Nil(t, value, "the last page has no cursor")
	got, err = decodeCursor("")
	require.NoError(t, err)
	require.Nil(t, got)

	for _, invalid := range []string{"!", "bm9wZQ"} {
		_, err := decodeCursor(invalid)
		require.Equal(t, apperror.InvalidArgument, apperror.KindOf(err))
	}
}
