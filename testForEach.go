package main

import (
	"fmt"
	"testing"
)

func testForEachClockDivisor(t1 *testing.T, f func(t *testing.T, divisor uint, rxTickOffset uint)) {
	for divisor := uint(1); divisor <= 100; divisor++ {
		t1.Run(fmt.Sprintf("divisor=%d", divisor), func(t2 *testing.T) {
			t2.Parallel()
			for rxTickOffset := uint(0); rxTickOffset < divisor; rxTickOffset++ {
				t2.Run(fmt.Sprintf("rxTickOffset=%d", rxTickOffset), func(t3 *testing.T) {
					t3.Parallel()
					f(t3, divisor, rxTickOffset)
				})
			}
		})
	}
}
