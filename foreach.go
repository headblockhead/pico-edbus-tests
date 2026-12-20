package main

import (
	"fmt"
	"testing"
)

// testedDivisors is the list of clock divisor values to be covered by these tests.
// Note that because testForEachTickOffset may be called and nested multiple times within testForEachClockDivisor, and the number of simulation ticks performed is usually multiplied by the clock divisor value, adding to the list of testedDivisors may increase the time taken to perform most tests significantly.
var testedDivisors = []uint{
	1, 2, 3, 4, 5, 6, 7, 8, 9, 10,
	25,
}

// testForEachClockDivisor runs the test() function in a new subtest for all clock divisor values to be tested.
func testForEachClockDivisor(t0 *testing.T, format string, test func(t *testing.T, divisor uint)) {
	for _, divisor := range testedDivisors {
		t0.Run(fmt.Sprintf(format, divisor), func(t1 *testing.T) {
			t1.Parallel()
			test(t1, divisor)
		})
	}
}

// testForEachTickOffset runs the test() function in a new subtest for all possible tick offsets created by the selected clock divisor.
func testForEachTickOffset(t0 *testing.T, format string, divisor uint, test func(t *testing.T, tickOffset uint)) {
	for tickOffset := range divisor {
		t0.Run(fmt.Sprintf(format, tickOffset), func(t1 *testing.T) {
			t1.Parallel()
			test(t1, tickOffset)
		})
	}
}
