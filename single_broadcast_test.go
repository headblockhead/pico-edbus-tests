package main

import (
	"slices"
	"testing"

	"git.edwardh.dev/pio/instr"
)

func TestSingleBroadcast(t0 *testing.T) {
	// Run the echo test using many clock divisor values.
	testForEachClockDivisor(t0, func(t1 *testing.T, divisor uint) {
		// For each clock divisor value, try running the test with the RX state machine offset from the TX state machine.
		testForEachTickOffset(t1, divisor, func(t2 *testing.T, rxTickOffset uint) {
			// Create a new EDBUS setup with 3 nodes.
			edbus, err := NewEDBUS(t2, divisor, 3)
			if err != nil {
				t2.Fatalf("failed to create EDBUS: %v", err)
			}

			for _, node := range edbus.Nodes {
				// For every node, tick the RX state machine's clock divider forward by the rxTickOffset value.
				for range rxTickOffset {
					// Execute 'nop' instructions so that the extra ticks don't affect the actual program.
					node.StateMachineRX.ForceInstruction(instr.EncodeNOP())
					err := node.StateMachineRX.Tick()
					if err != nil {
						t2.Fatalf("error ticking RX state machine for node [%s]: %v", node.RP2040.Label(), err)
					}
				}
			}

			// Send out a test message on the 0th node.
			nodeA := edbus.Nodes[0]
			testMessage := [8]uint32{0x00000000, 0xFFFFFFFF, 0x00FFAAAA, 0xDEADBEEF, 0xEDB05501, 0x12345678, 0xCAFECAFE, 0xABCDEF99}
			err = nodeA.TransmitMessage(testMessage)
			if err != nil {
				t2.Fatalf("error transmitting message from node [%s]: %v", nodeA.RP2040.Label(), err)
			}

			rxBuffers := make([][]uint32, len(edbus.Nodes))
			// Assume that the message will be sent and received within 3000 divided ticks.
			for range divisor * 3000 {
				err := edbus.Tick()
				if err != nil {
					t2.Fatalf("error performing tick: %v", err)
				}

				err = edbus.CheckTXIRQs(func(node *EDBUSNode) error {
					t2.Errorf("error: node [%s] raised an error IRQ at cycle %d", node.RP2040.Label(), edbus.Simulation.TickCount())
					return nil
				}, func(node *EDBUSNode) error {
					t2.Logf("node [%s] raised a done IRQ at cycle %d", node.RP2040.Label(), edbus.Simulation.TickCount())
					return nil
				})
				if err != nil {
					t2.Fatalf("error checking IRQs: %v", err)
				}

				err = edbus.ReadRXFIFOs(rxBuffers)
				if err != nil {
					t2.Fatalf("error reading RX FIFOs: %v", err)
				}
			}

			// Check that all nodes received the message correctly.
			for i, node := range edbus.Nodes {
				if !slices.Equal(rxBuffers[i], testMessage[:]) {
					t2.Errorf("error: node [%s] received incorrect data, expected %08X, got %08X", node.RP2040.Label(), testMessage, rxBuffers[i])
				}
			}
		})
	})
}
