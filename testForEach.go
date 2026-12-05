package main

import (
	"fmt"
	"testing"
)

func testForEachClockDivisor(t1 *testing.T, f func(t *testing.T, divisor uint)) {
	for divisor := uint(1); divisor <= 5; divisor++ {
		t1.Run(fmt.Sprintf("divisor=%d", divisor), func(t2 *testing.T) {
			t2.Parallel()
			f(t2, divisor)
		})
	}
}
