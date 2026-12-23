package main

import (
	"log"
	"slices"
	"testing"

	"net/http"
	_ "net/http/pprof"

	"git.edwardh.dev/pio/instr"
)

// TestMultiBroadcast checks that multiple message transmissions are receieved correctly by other nodes.
// In this test, the 0th node 'A' transmits many messages.
// The test is passed if all nodes in the bus (including 'A') receive all of the messages correctly.
func TestMultipleBroadcast(t0 *testing.T) {
	go func() {
		log.Println(http.ListenAndServe("localhost:6060", nil))
	}()

	// Run this test for each supported clock divisor value.
	testForEachClockDivisor(t0, "clockDivisor=%d", func(t1 *testing.T, divisor uint) {
		// Run this test with the clock divisor of the receiving nodes offset by all possible number of ticks from the transmitting node.
		testForEachTickOffset(t1, "tickOffset=%d", divisor, func(t2 *testing.T, tickOffset uint) {
			t := t2

			// Assume that the message will be sent and received within 3000 divided ticks.
			ticksToSimulate := divisor * 3000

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
			testMessage := [8]uint32{0x00000000, 0xFFFFFFFF, 0x00FFAAAA, 0xDEADBEEF, 0xEDB05501, 0x12345678, 0xCAFECAFE, 0xABCDEF99}
			// Copy testMessage to nodeA's outbound TX buffer.
			err = nodeA.WriteTXMessage(testMessage)
			if err != nil {
				t.Fatalf("error writing message to node [%s]: %v", nodeA.RP2040.Label(), err)
			}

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

			// Check that all nodes received the message correctly.
			for i, node := range edbus.Nodes {
				if !slices.Equal(rxBuffers[i], testMessage[:]) {
					t.Errorf("error: node [%s] received incorrect data, expected %08X, got %08X", node.RP2040.Label(), testMessage, rxBuffers[i])
				}
			}
		})
	})
}
