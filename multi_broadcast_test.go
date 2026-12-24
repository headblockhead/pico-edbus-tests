package main

import (
	"slices"
	"testing"

	"git.edwardh.dev/pio/instr"
)

// TestMultiBroadcast checks that multiple message transmissions are receieved correctly by other nodes.
// In this test, the 0th node 'A' transmits many messages.
// The test is passed if all nodes in the bus (including 'A') receive all of the messages correctly.
func TestMultipleBroadcast(t0 *testing.T) {
	// Run this test for each supported clock divisor value.
	testForEachClockDivisor(t0, "clockDivisor=%d", func(t1 *testing.T, divisor uint) {
		// Run this test with the clock divisor of the receiving nodes offset by all possible number of ticks from the transmitting node.
		testForEachTickOffset(t1, "tickOffset=%d", divisor, func(t2 *testing.T, tickOffset uint) {
			t := t2

			// Assume that all 3 messages will be sent and received within 9000 divided ticks.
			ticksToSimulate := divisor * 9000

			// Create a new EDBUS setup with 2 nodes.
			edbus, err := NewEDBUS(t, divisor, 2, ticksToSimulate)
			if err != nil {
				t.Fatalf("failed to create EDBUS: %v", err)
			}

			for i, node := range edbus.Nodes {
				// Don't offset node A's clock divider.
				if i == 0 {
					continue
				}
				// Tick the TX and RX state machine clock dividers forward by the tickOffset value.
				for range tickOffset {
					// Execute 'nop' instructions so that the extra ticks don't affect the main program.
					node.StateMachineTX.ForceInstruction(instr.EncodeNOP())
					err := node.StateMachineTX.Tick()
					if err != nil {
						t.Fatalf("error ticking TX state machine for node [%s]: %v", node.RP2040.Label(), err)
					}
					node.StateMachineRX.ForceInstruction(instr.EncodeNOP())
					err = node.StateMachineRX.Tick()
					if err != nil {
						t.Fatalf("error ticking RX state machine for node [%s]: %v", node.RP2040.Label(), err)
					}
				}
			}

			nodeA := edbus.Nodes[0]
			testMessages := [][8]uint32{
				{0x00000000, 0xFFFFFFFF, 0x00FFAAAA, 0xDEADBEEF, 0xEDB05501, 0x12345678, 0xCAFECAFE, 0xABCDEF99},
				{0xAE6BDD6A, 0x9BC2983D, 0x8D2195BE, 0xC5E41DB7, 0x379C46EE, 0x1E69FC15, 0x289F7273, 0x31BF5EA9},
				{0xD626C71E, 0x1BCBFDA2, 0xC0FC7416, 0xB5BDCAA5, 0xE37A81A4, 0x933F7711, 0x4DB0E4E5, 0xC699CE42},
			}
			// Copy the 0th testMessage to nodeA's outbound TX buffer.
			testMessageIndex := 0
			err = nodeA.WriteTXMessage(testMessages[testMessageIndex])
			if err != nil {
				t.Fatalf("error writing message 0 to node [%s]: %v", nodeA.RP2040.Label(), err)
			}
			testMessageIndex++

			rxBuffers := make([][]uint32, len(edbus.Nodes))
			for range ticksToSimulate {
				// Tick the simulation one CPU cycle forward.
				err := edbus.Tick()
				if err != nil {
					t.Fatalf("error performing tick: %v", err)
				}

				err = edbus.CheckTXIRQs(func(node *EDBUSNode) error {
					t.Errorf("error: node [%s] raised an unexpected error IRQ at cycle %d", node.RP2040.Label(), edbus.Simulation.TickCount())
					return nil
				}, func(node *EDBUSNode) error {
					t.Logf("node [%s] raised a done IRQ at cycle %d", node.RP2040.Label(), edbus.Simulation.TickCount())
					if testMessageIndex >= len(testMessages) {
						return nil
					}
					// Copy the next testMessage to nodeA's outbound TX buffer.
					err = nodeA.WriteTXMessage(testMessages[testMessageIndex])
					if err != nil {
						t.Fatalf("error writing message %d to node [%s]: %v", testMessageIndex, nodeA.RP2040.Label(), err)
					}
					testMessageIndex++
					return nil
				})
				if err != nil {
					t.Fatalf("error checking IRQs: %v", err)
				}

				err = edbus.ReadRXFIFOs(rxBuffers)
				if err != nil {
					t.Fatalf("error reading RX FIFOs: %v", err)
				}
			}

			// Check that all nodes received all messages correctly.
			expectedMessages := append(testMessages[0][:], testMessages[1][:]...)
			expectedMessages = append(expectedMessages, testMessages[2][:]...)
			for i, node := range edbus.Nodes {
				if !slices.Equal(rxBuffers[i], expectedMessages) {
					t.Errorf("error: node [%s] received incorrect data, expected %08X, got %08X", node.RP2040.Label(), expectedMessages, rxBuffers[i])
				}
			}
		})
	})
}
