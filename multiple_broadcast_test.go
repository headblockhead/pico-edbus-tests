package main

import (
	"slices"
	"testing"
)

// TestMultipleBroadcast checks that multiple message transmissions are receieved correctly by all nodes.
// In this test, the bus has 2 nodes ('A' and 'B') attached to it.
// The 0th node 'A' transmits multiple messages.
// The test is passed if both nodes in the bus receive all of the messages correctly.
func TestMultipleBroadcast(t0 *testing.T) {
	// Run this test for each supported clock divisor value.
	testForEachClockDivisor(t0, "clockDivisor=%d", func(t1 *testing.T, divisor uint) {
		// Run this test with the clock divisor of node 'B' offset by all possible number of ticks from node 'A'.
		testForEachTickOffset(t1, "tickOffsetB=%d", divisor, func(t2 *testing.T, tickOffsetB uint) {
			t := t2
			ticksToSimulate := divisor * ticksPerTransmission * 3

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
			testMessages := [][8]uint32{
				{0x4326132E, 0x60871DC4, 0xE4375C0A, 0x190F63C9, 0x91E12464, 0x411FAD5D, 0x18B27E4F, 0x878D049C},
				{0xAE6BDD6A, 0x9BC2983D, 0x8D2195BE, 0xC5E41DB7, 0x379C46EE, 0x1E69FC15, 0x289F7273, 0x31BF5EA9},
				{0xD626C71E, 0x1BCBFDA2, 0xC0FC7416, 0xB5BDCAA5, 0xE37A81A4, 0x933F7711, 0x4DB0E4E5, 0xC699CE42},
			}
			// Copy the 0th testMessage to nodeA's outbound TX buffer.
			testMessageIndex := 0
			err = nodeA.writeTXMessage(testMessages[testMessageIndex])
			if err != nil {
				t.Fatalf("error writing testMessage[%d] to node [%s]: %v", testMessageIndex, nodeA.rp2040.Label(), err)
			}
			t.Logf("node [%s] wrote message %08X to its TX FIFO at cycle %d", nodeA.rp2040.Label(), testMessages[testMessageIndex], edbus.simulation.TickCount())
			testMessageIndex++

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
					if testMessageIndex >= len(testMessages) {
						return nil
					}
					// Copy the next testMessage to nodeA's outbound TX buffer.
					err = nodeA.writeTXMessage(testMessages[testMessageIndex])
					if err != nil {
						t.Fatalf("error writing testMessage[%d] to node [%s]: %v", testMessageIndex, nodeA.rp2040.Label(), err)
					}
					t.Logf("node [%s] wrote message %08X to its TX FIFO at cycle %d", nodeA.rp2040.Label(), testMessages[testMessageIndex], edbus.simulation.TickCount())
					testMessageIndex++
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

			// Check that all nodes received all messages correctly.
			expectedMessages := append(testMessages[0][:], testMessages[1][:]...)
			for _, message := range testMessages[2:] {
				expectedMessages = append(expectedMessages, message[:]...)
			}
			for i, node := range edbus.nodes {
				if !slices.Equal(rxBuffers[i], expectedMessages) {
					t.Errorf("error: node [%s] received incorrect data, expected %08X, got %08X", node.rp2040.Label(), expectedMessages, rxBuffers[i])
				}
			}
		})
	})
}
