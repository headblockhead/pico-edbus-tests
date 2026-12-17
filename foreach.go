package main

import (
	"fmt"
	"testing"
)

func testForEachClockDivisor(t0 *testing.T, format string, test func(t *testing.T, divisor uint)) {
	for divisor := uint(1); divisor <= 10; divisor++ {
		t0.Run(fmt.Sprintf(format, divisor), func(t1 *testing.T) {
			t1.Parallel()
			test(t1, divisor)
		})
	}
}

func testForEachTickOffset(t0 *testing.T, format string, divisor uint, test func(t *testing.T, tickOffset uint)) {
	for tickOffset := range divisor {
		t0.Run(fmt.Sprintf(format, tickOffset), func(t1 *testing.T) {
			t1.Parallel()
			test(t1, tickOffset)
		})
	}
}
