package main

import (
	"slices"
	"testing"
)

// TestManyBroadcastBusy checks that multiple message transmissions from many nodes are receieved correctly by all nodes.
// In this test, the bus has 3 nodes ('A', 'B', and 'C') attached to it.
// Each node (starting with node 'A') sends 1 message.
// The next node will attempt to start sending its message whilst the previous node is still roughly halfway through sending its message.
// This tests the TX program's ability to coordinate with the RX program in order to avoid transmitting while the bus is busy.
// The TX program should wait until the busy IRQ is cleared by the RX program before attempting to transmit its next message.
// The test is passed if all nodes in the bus receive all of the messages correctly.
func TestManyBroadcastBusy(t0 *testing.T) {
	// Run this test for each supported clock divisor value.
	testForEachClockDivisor(t0, "clockDivisor=%d", func(t1 *testing.T, divisor uint) {
		// Run this test with the clock divisor of the 'B' node offset by all possible number of ticks from the A node.
		testForEachTickOffset(t1, "tickOffsetB=%d", divisor, func(t2 *testing.T, tickOffsetB uint) {
			// Run this test with the clock divisor of the 'C' node offset by all possible number of ticks from the A node.
			testForEachTickOffset(t2, "tickOffsetC=%d", divisor, func(t3 *testing.T, tickOffsetC uint) {
				t := t3
				ticksToSimulate := divisor * ticksPerTransmission * 3

				// Create a new EDBUS setup with 3 nodes.
				edbus, err := newEDBUS(t, divisor, 3, ticksToSimulate)
				if err != nil {
					t.Fatalf("failed to create EDBUS: %v", err)
				}

				nodeB := edbus.nodes[1]
				err = nodeB.offsetTicks(tickOffsetB)
				if err != nil {
					t.Fatalf("failed to offset node B ticks: %v", err)
				}
				nodeC := edbus.nodes[2]
				err = nodeC.offsetTicks(tickOffsetC)
				if err != nil {
					t.Fatalf("failed to offset node C ticks: %v", err)
				}

				nodeA := edbus.nodes[0]
				testMessages := [][8]uint32{
					// nodeA's message
					{0xCCC1CD95, 0x048DC95B, 0x06137E4E, 0x45EC589C, 0x63431EAE, 0xCA1D1164, 0x06D7F08F, 0x9192B5AD},
					// nodeB's message
					{0x7A87E9A6, 0x1C256CC6, 0xA72E4500, 0xBFC0BCD5, 0xD1F70ED3, 0x37174DB3, 0x5D82701D, 0x73F009F8},
					// nodeC's message
					{0x2771C8E4, 0xADB05E5D, 0x54181D2C, 0xCFD9AAC2, 0x93B1B165, 0x568454AD, 0x4AF48C6D, 0xE7E39AFF},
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

					// If the current tick is half way through a message transmission, attempt to start the next node's transmission.
					if (edbus.simulation.TickCount()*2)%uint64(divisor*ticksPerTransmission) == 0 && testMessageIndex < len(testMessages) {
						// Copy the next testMessage to the next nodes's outbound TX buffer.
						node := edbus.nodes[testMessageIndex]
						err = node.writeTXMessage(testMessages[testMessageIndex])
						if err != nil {
							t.Fatalf("error writing testMessage[%d] to node [%s]: %v", testMessageIndex, node.rp2040.Label(), err)
						}
						t.Logf("node [%s] wrote message %08X to its TX FIFO at cycle %d", node.rp2040.Label(), testMessages[testMessageIndex], edbus.simulation.TickCount())
						testMessageIndex++
					}

					err = edbus.checkTXIRQs(func(_ int, node *edbusNode) error {
						t.Errorf("error: node [%s] raised an unexpected error IRQ at cycle %d", node.rp2040.Label(), edbus.simulation.TickCount())
						return nil
					}, func(i int, node *edbusNode) error {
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
	})
}
