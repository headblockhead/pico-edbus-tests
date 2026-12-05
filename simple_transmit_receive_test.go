package main

import (
	"encoding/csv"
	"testing"
)

func TestSimpleTransmitReceive(t *testing.T) {
	testForEachClockDivisor(t, func(t *testing.T, divisor uint) {
		retestWithCSVIfFailed(t, func(t *testing.T, withCSV bool) {
			setup, err := setupSimulation(divisor, 1)
			if err != nil {
				t.Fatalf("failed to setup simulation: %v", err)
			}

			nodeA := setup.nodes[0]
			testMessage := []uint32{0x00000000, 0xFFFFFFFF, 0x00FFAAAA, 0xDEADBEEF, 0xEDB05501, 0x12345678, 0xCAFECAFE, 0xABCDEF99}
			writeTXMessage(t, nodeA, testMessage)

			rxBuffers := make([][]uint32, len(setup.nodes))

			var csvWriter *csv.Writer
			if withCSV {
				csvWriter = createTestCSV(t, setup)
			}

			for range divisor * 2900 {
				if withCSV {
					tickAndWriteCSV(t, setup, csvWriter)
				} else {
					tick(t, setup)
				}

				resolveTXIRQs(t, setup)
				resolveRXFIFOs(t, setup, rxBuffers)
			}
			checkRXBuffers(t, setup, rxBuffers, testMessage)
		})
	})
}
