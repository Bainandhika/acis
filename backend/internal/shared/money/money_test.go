package money

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMoneyExactArithmetic(t *testing.T) {
	// Classic IEEE-754 drift: 0.1 + 0.2 == 0.30000000000000004
	assert.Equal(t, int64(30), ToCents(0.1)+ToCents(0.2))
	assert.Equal(t, 0.3, Add(0.1, 0.2))
	assert.Equal(t, 0.1, Sub(0.3, 0.2))
	assert.Equal(t, int64(5000050), ToCents(50000.50))
	assert.Equal(t, 50000.50, FromCents(5000050))
}

func TestMoneyNegativeAndZero(t *testing.T) {
	assert.Equal(t, int64(0), ToCents(0))
	assert.Equal(t, int64(-12345), ToCents(-123.45))
	assert.Equal(t, -123.45, FromCents(-12345))
}
