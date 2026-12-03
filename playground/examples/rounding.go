package main

import (
	"fmt"
	"math/decimal"
)

func main() {
	// Business rounding is explicit: quantize to the cent, in a rounding
	// direction that every call names.
	tax := decimal64(19.99) * 0.0825
	fmt.Println("tax:            ", tax)
	fmt.Println("to the cent:    ", decimal.Quantize(tax, 0.01, decimal.RoundTiesToEven))

	// Half a cent, rounded each way.
	half := decimal64(2.345)
	fmt.Println("half to even:   ", decimal.Quantize(half, 0.01, decimal.RoundTiesToEven))
	fmt.Println("half away:      ", decimal.Quantize(half, 0.01, decimal.RoundTiesToAway))
	fmt.Println("toward zero:    ", decimal.Quantize(half, 0.01, decimal.RoundTowardZero))

	// Round05Up rounds toward zero unless the last digit kept would be 0 or 5,
	// so that rounding again later to fewer digits never rounds twice.
	fmt.Println("05up of 2.301:  ", decimal.Quantize(decimal64(2.301), 0.01, decimal.Round05Up))

	// Reduce drops trailing zeros; Floor and Ceil work as for floats.
	fmt.Println("reduce 1.500:   ", decimal.Reduce(decimal64(1.500)))
	fmt.Println("floor, ceil:    ", decimal.Floor(decimal128(-2.5)), decimal.Ceil(decimal128(-2.5)))
}
