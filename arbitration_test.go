package main

import (
	"slices"
	"testing"
)

// TestArbitration checks that competing message transmissions from many nodes don't interfere.
// In this test, the bus has 3 nodes ('A', 'B', and 'C') attached to it.
// All nodes attempt to send different messages at roughly (but not exactly) the same starting time.
// Nodes which transmit a '1' whilst another node transmits a '0' will lose arbitration and stop transmitting, producing an 'error IRQ'.
// This test implements edbus's retransmission logic, so nodes that lose arbitration will automatically attempt to retransmit their message when the bus is next free.
// The test is passed if all 3 messages are received correctly by all nodes, in any order.
func TestArbitration(t0 *testing.T) {
	// Run this test for each supported clock divisor value.
	testForEachClockDivisor(t0, "clockDivisor=%d", func(t1 *testing.T, divisor uint) {
		// Run this test with the clock divisor of the 'B' node offset by all possible number of ticks from the A node.
		testForEachTickOffset(t1, "tickOffsetB=%d", divisor, func(t2 *testing.T, tickOffsetB uint) {
			// Run this test with the clock divisor of the 'C' node offset by all possible number of ticks from the A node.
			testForEachTickOffset(t2, "tickOffsetC=%d", divisor, func(t3 *testing.T, tickOffsetC uint) {
				// Run this test with the transmission start time of the 'B' node offset by all possible number of divided ticks from the A node.
				testForEachTickOffset(t3, "txStartOffsetB=%d", 10, func(t4 *testing.T, txStartOffsetB uint) {
					// Run this test with the transmission start time of the 'C' node offset by all possible number of divivded ticks from the A node.
					testForEachTickOffset(t4, "txStartOffsetC=%d", 10, func(t5 *testing.T, txStartOffsetC uint) {
						t := t5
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
							// nodeA's message, all 1s
							{0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFF},
							// nodeB's message, all 1s except for a 0 at the end of the 2nd word.
							{0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFE, 0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFF},
							// nodeC's message, all 1s except for a 0 at the start of the 0th word.
							{0x7FFFFFFF, 0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFF},
						}
						// Copy the 0th testMessage to nodeA's outbound TX buffer.
						err = nodeA.writeTXMessage(testMessages[0])
						if err != nil {
							t.Fatalf("error writing testMessage[%d] to node [%s]: %v", 0, nodeA.rp2040.Label(), err)
						}
						t.Logf("node [%s] wrote message %08X to its TX FIFO at cycle %d", nodeA.rp2040.Label(), testMessages[0], edbus.simulation.TickCount())

						rxBuffers := make([][]uint32, len(edbus.nodes))
						for range ticksToSimulate {
							if edbus.simulation.TickCount() == uint64(tickOffsetB+txStartOffsetB*divisor) {
								// Copy the 1st testMessage to nodeB's outbound TX buffer.
								err = nodeB.writeTXMessage(testMessages[1])
								if err != nil {
									t.Fatalf("error writing testMessage[%d] to node [%s]: %v", 1, nodeB.rp2040.Label(), err)
								}
								t.Logf("node [%s] wrote message %08X to its TX FIFO at cycle %d", nodeB.rp2040.Label(), testMessages[1], edbus.simulation.TickCount())
							}

							if edbus.simulation.TickCount() == uint64(tickOffsetC+txStartOffsetC*divisor) {
								// Copy the 2nd testMessage to nodeC's outbound TX buffer.
								err = nodeC.writeTXMessage(testMessages[2])
								if err != nil {
									t.Fatalf("error writing testMessage[%d] to node [%s]: %v", 2, nodeC.rp2040.Label(), err)
								}
								t.Logf("node [%s] wrote message %08X to its TX FIFO at cycle %d", nodeC.rp2040.Label(), testMessages[2], edbus.simulation.TickCount())
							}

							// Tick the simulation one CPU cycle forward.
							err := edbus.tick()
							if err != nil {
								t.Fatalf("error performing tick: %v", err)
							}

							err = edbus.checkTXIRQs(func(i int, node *edbusNode) error {
								t.Logf("node [%s] raised an error IRQ at cycle %d", node.rp2040.Label(), edbus.simulation.TickCount())

								// Retransmit the message that lost arbitration.
								err := node.writeTXMessage(testMessages[i])
								if err != nil {
									t.Fatalf("error retransmitting testMessage[%d] to node [%s]: %v", i, node.rp2040.Label(), err)
								}
								t.Logf("node [%s] re-wrote message %08X to its TX FIFO at cycle %d", node.rp2040.Label(), testMessages[i], edbus.simulation.TickCount())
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

						// Check that all nodes received all messages correctly, in any order.
						for i, node := range edbus.nodes {
							if len(rxBuffers[i]) != 24 {
								t.Fatalf("error: node [%s] received incorrect number of words, expected 24, got %d", node.rp2040.Label(), len(rxBuffers[i]))
							}
							message0 := rxBuffers[i][0:8]
							message1 := rxBuffers[i][8:16]
							message2 := rxBuffers[i][16:24]
							if !slices.Equal(message0, testMessages[0][:]) && !slices.Equal(message1, testMessages[0][:]) && !slices.Equal(message2, testMessages[0][:]) {
								t.Errorf("error: node [%s] didn't receive testMessages[0], %08X not found within %08X", node.rp2040.Label(), testMessages[0], rxBuffers[i])
							}
							if !slices.Equal(message0, testMessages[1][:]) && !slices.Equal(message1, testMessages[1][:]) && !slices.Equal(message2, testMessages[1][:]) {
								t.Errorf("error: node [%s] didn't receive testMessages[1], %08X not found within %08X", node.rp2040.Label(), testMessages[1], rxBuffers[i])
							}
							if !slices.Equal(message0, testMessages[2][:]) && !slices.Equal(message1, testMessages[2][:]) && !slices.Equal(message2, testMessages[2][:]) {
								t.Errorf("error: node [%s] didn't receive testMessages[2], %08X not found within %08X", node.rp2040.Label(), testMessages[2], rxBuffers[i])
							}
						}
					})
				})
			})
		})
	})
}
