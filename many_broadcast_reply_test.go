package main

import (
	"slices"
	"testing"
)

// TestManyBroadcastReply checks that multiple message transmissions from many nodes are receieved correctly by all nodes.
// In this test, the bus has 3 nodes ('A', 'B', and 'C') attached to it.
// Each node (starting with node 'A') takes turns sending 3 messages.
// The next node will start sending its messages only after receiving the last message from the previous node.
// The test is passed if all nodes in the bus receive all of the messages correctly.
func TestManyBroadcastReply(t0 *testing.T) {
	// Run this test for each supported clock divisor value.
	testForEachClockDivisor(t0, "clockDivisor=%d", func(t1 *testing.T, divisor uint) {
		// Run this test with the clock divisor of the 'B' node offset by all possible number of ticks from the A node.
		testForEachTickOffset(t1, "tickOffsetB=%d", divisor, func(t2 *testing.T, tickOffsetB uint) {
			// Run this test with the clock divisor of the 'C' node offset by all possible number of ticks from the A node.
			testForEachTickOffset(t2, "tickOffsetC=%d", divisor, func(t3 *testing.T, tickOffsetC uint) {
				t := t3
				ticksToSimulate := divisor * ticksPerTransmission * 3 * 3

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
					// nodeA's messages:
					{0x4326132E, 0x60871DC4, 0xE4375C0A, 0x190F63C9, 0x91E12464, 0x411FAD5D, 0x18B27E4F, 0x878D049C},
					{0xAE6BDD6A, 0x9BC2983D, 0x8D2195BE, 0xC5E41DB7, 0x379C46EE, 0x1E69FC15, 0x289F7273, 0x31BF5EA9},
					{0xD626C71E, 0x1BCBFDA2, 0xC0FC7416, 0xB5BDCAA5, 0xE37A81A4, 0x933F7711, 0x4DB0E4E5, 0xC699CE42},
					// nodeB's messages:
					{0xD2C1531E, 0xC61E2841, 0x04E9343B, 0x0B27DDD5, 0x9F01A294, 0x4B5695C1, 0x8FED81CE, 0x8E034A43},
					{0xC38AE948, 0x530A293F, 0x824F29AD, 0x568F4640, 0x02C612B2, 0xF6E26FB7, 0xE3867F33, 0xABEADD8F},
					{0x72963B21, 0x01BAFD41, 0x55BD6656, 0xD95CEBE2, 0xEDCD0C2D, 0x36903474, 0xE70564A5, 0x7D6B2ACA},
					// nodeC's messages:
					{0x50D4BDD6, 0x5C19794B, 0x129AD3D0, 0x3CC10F58, 0xC9AE96CA, 0x894B3746, 0xAFD0EDDE, 0x263F7649},
					{0x64FD53E7, 0x7C46032C, 0x13A2F2B9, 0xAF60881E, 0x189DA20B, 0xD57D19F8, 0x1187DD96, 0x1044D65E},
					{0xE7F7F343, 0xA1574F05, 0x0ACD0D6B, 0x66C23CC9, 0x33E46206, 0xFE9FA911, 0x597CBB2C, 0x7A37C243},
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
					}, func(i int, node *edbusNode) error {
						t.Logf("node [%s] raised a done IRQ at cycle %d", node.rp2040.Label(), edbus.simulation.TickCount())
						testNodeIndex := (testMessageIndex) / 3
						if i == testNodeIndex {
							// Copy the next testMessage to this nodes's outbound TX buffer.
							err = node.writeTXMessage(testMessages[testMessageIndex])
							if err != nil {
								t.Fatalf("error writing testMessage[%d] to node [%s]: %v", testMessageIndex, node.rp2040.Label(), err)
							}
							t.Logf("node [%s] wrote message %08X to its TX FIFO at cycle %d", node.rp2040.Label(), testMessages[testMessageIndex], edbus.simulation.TickCount())
							testMessageIndex++
						}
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

							// Don't copy the next message if:
							// - this word is not the last word of the previous message, or
							// - this word is not the last message of the previous node, or
							// - if this node is not the one that should next transmit.
							testNodeIndex := (testMessageIndex) / 3
							if len(rxBuffers[i])%8 != 0 || len(rxBuffers[i])%3 != 0 || i != testNodeIndex {
								continue
							}
							// Otherwise, copy the next testMessage to this nodes's outbound TX buffer.
							err = node.writeTXMessage(testMessages[testMessageIndex])
							if err != nil {
								t.Fatalf("error writing testMessage[%d] to node [%s]: %v", testMessageIndex, node.rp2040.Label(), err)
							}
							t.Logf("node [%s] wrote message %08X to its TX FIFO at cycle %d", node.rp2040.Label(), testMessages[testMessageIndex], edbus.simulation.TickCount())
							testMessageIndex++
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
