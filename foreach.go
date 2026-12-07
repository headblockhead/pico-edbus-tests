package main

import (
	"fmt"
	"testing"
)

func testForEachClockDivisor(t0 *testing.T, test func(t *testing.T, divisor uint)) {
	for divisor := uint(1); divisor <= 10; divisor++ {
		t0.Run(fmt.Sprintf("divisor=%d", divisor), func(t1 *testing.T) {
			t1.Parallel()
			test(t1, divisor)
		})
	}
}

func testForEachTickOffset(t0 *testing.T, divisor uint, test func(t *testing.T, tickOffset uint)) {
	for rxTickOffset := range divisor {
		t0.Run(fmt.Sprintf("rxTickOffset=%d", rxTickOffset), func(t1 *testing.T) {
			t1.Parallel()
			test(t1, rxTickOffset)
		})
	}
}
