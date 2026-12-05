package main

import (
	"slices"
	"testing"
)

func tick(t *testing.T, setup edbusSetup) {
	err := setup.sim.Tick()
	if err != nil {
		t.Fatalf("error whilst ticking simulation: %v", err)
	}
}

func resolveTXIRQs(t *testing.T, setup edbusSetup) {
	for _, node := range setup.nodes {
		if (node.pio.IRQs()>>0)&1 == 1 {
			onErrorIRQ(node.smTX)
			err := node.pio.SetIRQ(0, false)
			if err != nil {
				t.Fatalf("failed to clear node [%s]'s error IRQ: %v", node.r.Label(), err)
			}
			t.Errorf("error: node [%s] raised an unexpected error IRQ at cycle %d", node.r.Label(), setup.sim.TickCount())
		}
		if (node.pio.IRQs()>>1)&1 == 1 {
			onDoneIRQ(node.smTX)
			err := node.pio.SetIRQ(1, false)
			if err != nil {
				t.Fatalf("failed to clear node [%s]'s done IRQ: %v", node.r.Label(), err)
			}
			t.Logf("node [%s] raised a done IRQ at cycle %d", node.r.Label(), setup.sim.TickCount())
		}
	}
}

func resolveRXFIFOs(t *testing.T, setup edbusSetup, rxBuffers [][]uint32) {
	for i, node := range setup.nodes {
		if !node.smRX.FIFORXReader().IsEmpty() {
			word, err := node.smRX.FIFORXReader().Read()
			if err != nil {
				t.Fatalf("failed to read word from RX FIFO of node [%s]: %v", node.r.Label(), err)
			}
			t.Logf("node [%s] received word: 0x%08X at cycle %d", node.r.Label(), word, setup.sim.TickCount())
			rxBuffers[i] = append(rxBuffers[i], word)
		}
	}
}

func checkRXBuffers(t *testing.T, setup edbusSetup, rxBuffers [][]uint32, expectedContents []uint32) {
	for i, node := range setup.nodes {
		if slices.Compare(rxBuffers[i], expectedContents) != 0 {
			t.Errorf("error: node [%s] received incorrect data, expected %08X, got %08X", node.r.Label(), expectedContents, rxBuffers[i])
		}
	}
}

func writeTXMessage(t *testing.T, node edbusSetupNode, message []uint32) {
	for i, word := range message {
		err := node.smTX.FIFOTXWriter().Write(word)
		if err != nil {
			t.Fatalf("failed to write word index %d to node [%s]'s TX FIFO: %v", i, node.r.Label(), err)
		}
	}
}
