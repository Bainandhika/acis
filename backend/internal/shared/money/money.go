package money

import "math"

// ToCents converts a currency amount to integer cents using half-away-from-zero rounding
// to eliminate IEEE-754 floating-point drift during ledger arithmetic.
func ToCents(amount float64) int64 {
	return int64(math.Round(amount * 100))
}

// FromCents converts integer cents back to a standard decimal currency representation.
func FromCents(cents int64) float64 {
	return float64(cents) / 100.0
}

// Add performs exact cent-level addition on two currency amounts.
func Add(a, b float64) float64 {
	return FromCents(ToCents(a) + ToCents(b))
}

// Sub performs exact cent-level subtraction (a - b) on two currency amounts.
func Sub(a, b float64) float64 {
	return FromCents(ToCents(a) - ToCents(b))
}
