package domain

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// UseFastHashingInTests lowers the bcrypt cost to the minimum. It panics
// outside tests, so production always hashes with defaultCost.
func UseFastHashingInTests() {
	if !testing.Testing() {
		panic("domain: fast password hashing is only for tests")
	}
	cost = bcrypt.MinCost
}
