package main

import (
	"testing"
)

func TestSingleTransmitReceive(t *testing.T) {
	testForEachClockDivisor(t, func(t *testing.T, divisor uint, rxTickOffset uint) {
		setup, err := setupSimulation(divisor, rxTickOffset, 1)
		if err != nil {
			t.Fatalf("failed to setup simulation: %v", err)
		}

		nodeA := setup.nodes[0]
		testMessage := []uint32{0x00000000, 0xFFFFFFFF, 0x00FFAAAA, 0xDEADBEEF, 0xEDB05501, 0x12345678, 0xCAFECAFE, 0xABCDEF99}
		writeTXMessage(t, nodeA, testMessage)

		rxBuffers := make([][]uint32, len(setup.nodes))

		csvWriter := createTestCSV(t, setup)

		for range divisor * 2900 {
			tickAndWriteCSV(t, setup, csvWriter)

			resolveTXIRQs(t, setup)
			resolveRXFIFOs(t, setup, rxBuffers)
		}
		checkRXBuffers(t, setup, rxBuffers, testMessage)
	})
}
