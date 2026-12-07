package main

import (
	"slices"
	"testing"

	"git.edwardh.dev/pio/instr"
)

func TestSingleTransmitReceive(t0 *testing.T) {
	testForEachClockDivisor(t0, func(t1 *testing.T, divisor uint) {
		testForEachTickOffset(t1, divisor, func(t2 *testing.T, rxTickOffset uint) {
			edbus, err := NewEDBUS(t2, divisor, 1)
			if err != nil {
				t2.Fatalf("failed to create EDBUS: %v", err)
			}

			for _, node := range edbus.Nodes {
				for range rxTickOffset {
					node.StateMachineRX.ForceInstruction(instr.EncodeNOP())
					err := node.StateMachineRX.Tick()
					if err != nil {
						t2.Fatalf("error ticking RX state machine for node [%s]: %v", node.RP2040.Label(), err)
					}
				}
			}

			nodeA := edbus.Nodes[0]
			testMessage := [8]uint32{0x00000000, 0xFFFFFFFF, 0x00FFAAAA, 0xDEADBEEF, 0xEDB05501, 0x12345678, 0xCAFECAFE, 0xABCDEF99}
			err = nodeA.TransmitMessage(testMessage)
			if err != nil {
				t2.Fatalf("error transmitting message from node [%s]: %v", nodeA.RP2040.Label(), err)
			}

			rxBuffers := make([][]uint32, len(edbus.Nodes))

			for range divisor * 2900 {
				err := edbus.Tick()
				if err != nil {
					t2.Fatalf("error performing tick: %v", err)
				}

				err = edbus.CheckTXIRQs(func(node *EDBUSNode) error {
					t2.Logf("node [%s] raised an error IRQ at cycle %d", node.RP2040.Label(), edbus.Simulation.TickCount())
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

			for i, node := range edbus.Nodes {
				if !slices.Equal(rxBuffers[i], testMessage[:]) {
					t2.Errorf("error: node [%s] received incorrect data, expected %08X, got %08X", node.RP2040.Label(), testMessage, rxBuffers[i])
				}
			}
		})
	})
}
