package main

import (
	"slices"
	"testing"
)

// TestSingleBroadcast checks that a single message transmission is receieved correctly by all nodes.
// In this test, the bus has 2 nodes ('A' and 'B') attached to it.
// The 0th node 'A' transmits a message.
// The test is passed if both nodes in the bus receive the message correctly.
func TestSingleBroadcast(t0 *testing.T) {
	// Run this test for each supported clock divisor value.
	testForEachClockDivisor(t0, "clockDivisor=%d", func(t1 *testing.T, divisor uint) {
		// Run this test with the clock divisor of node 'B' offset by all possible number of ticks from node 'A'.
		testForEachTickOffset(t1, "tickOffsetB=%d", divisor, func(t2 *testing.T, tickOffsetB uint) {
			t := t2
			ticksToSimulate := divisor * ticksPerTransmission

			// Create a new EDBUS setup with 2 nodes.
			edbus, err := newEDBUS(t, divisor, 2, ticksToSimulate)
			if err != nil {
				t.Fatalf("failed to create EDBUS: %v", err)
			}

			nodeB := edbus.nodes[1]
			err = nodeB.offsetTicks(tickOffsetB)
			if err != nil {
				t.Fatalf("failed to offset node B ticks: %v", err)
			}

			nodeA := edbus.nodes[0]
			testMessage := [8]uint32{0x00000000, 0xFFFFFFFF, 0x00FFAAAA, 0xDEADBEEF, 0xEDB05501, 0x12345678, 0xCAFECAFE, 0xABCDEF99}
			// Copy the testMessage to nodeA's outbound TX buffer.
			err = nodeA.writeTXMessage(testMessage)
			if err != nil {
				t.Fatalf("error writing testMessage to node [%s]: %v", nodeA.rp2040.Label(), err)
			}
			t.Logf("node [%s] wrote message %08X to its TX FIFO at cycle %d", nodeA.rp2040.Label(), testMessage, edbus.simulation.TickCount())

			rxBuffers := make([][]uint32, len(edbus.nodes))
			for range ticksToSimulate {
				// Tick the simulation one CPU cycle forward.
				err := edbus.tick()
				if err != nil {
					t.Fatalf("error performing tick: %v", err)
				}

				err = edbus.checkTXIRQs(func(_ int, node *edbusNode) error {
					t.Errorf("error: node [%s] raised an unexpected error IRQ at cycle %d", node.rp2040.Label(), edbus.simulation.TickCount())
					return nil
				}, func(_ int, node *edbusNode) error {
					t.Logf("node [%s] raised a done IRQ at cycle %d", node.rp2040.Label(), edbus.simulation.TickCount())
					return nil
				})
				if err != nil {
					t.Fatalf("error checking IRQs: %v", err)
				}

				data, err := edbus.readRXFIFOs()
				if err != nil {
					t.Fatalf("error reading RX FIFOs: %v", err)
				}
				for i, node := range edbus.nodes {
					if data[i] != nil {
						t.Logf("node [%s] received word 0x%08X at cycle %d", node.rp2040.Label(), *data[i], edbus.simulation.TickCount())
						rxBuffers[i] = append(rxBuffers[i], *data[i])
					}
				}
			}

			// Check that all nodes received the message correctly.
			for i, node := range edbus.nodes {
				if !slices.Equal(rxBuffers[i], testMessage[:]) {
					t.Errorf("error: node [%s] received incorrect data, expected %08X, got %08X", node.rp2040.Label(), testMessage, rxBuffers[i])
				}
			}
		})
	})
}
