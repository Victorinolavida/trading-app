package passwordreset

import (
	"os"
	"testing"

	"github.com/victorinolavida/auth/internal/domain"
)

func TestMain(m *testing.M) {
	domain.UseFastHashingInTests()
	os.Exit(m.Run())
}
