package main

import (
	"fmt"
	"slices"
	"testing"
)

func TestSimpleTransmitReceive(t *testing.T) {
	setup, err := setupSimulation()
	if err != nil {
		t.Fatalf("failed to setup simulation: %v", err)
	}

	nodeA := setup.nodes[0]
	aTXWriter := nodeA.smTX.FIFOTXWriter()

	testMessage := []uint32{0x00000000, 0xFFFFFFFF, 0x00FFAAAA, 0xDEADBEEF, 0xEDB05501, 0x12345678, 0xCAFECAFE, 0xABCDEF99}

	for i, word := range testMessage {
		err = aTXWriter.Write(word)
		if err != nil {
			t.Fatalf("failed to write word %d to TX FIFO: %v", i, err)
		}
	}

	rxBuffers := make([][]uint32, len(setup.nodes))

	fmt.Printf("Tick,TX Instruction,Delays,EBD,EBC,EBD+2,EBC+2,EBD+4,EBC+4,RX Instruction,Delays\n")

	for cycle := range 2_900 {
		txProgramCounter := nodeA.smTX.ProgramCounter()
		txProgramStrings, _ := programTX.Strings(2, false)
		currentTXInstructionString := txProgramStrings[txProgramCounter-19]
		currentTXDelaysRemaining := nodeA.smTX.DelaysRemaining()
		if currentTXDelaysRemaining > 0 {
			currentTXInstructionString = fmt.Sprintf("[%d]", currentTXDelaysRemaining)
		}
		if nodeA.smTX.Stalled() {
			currentTXInstructionString = ""
		}
		rxProgramCounter := nodeA.smRX.ProgramCounter()
		rxProgramStrings, _ := programRX.Strings(0, false)
		currentRXInstructionString := rxProgramStrings[rxProgramCounter-7]
		currentRXDelaysRemaining := nodeA.smRX.DelaysRemaining()
		if currentRXDelaysRemaining > 0 {
			currentRXInstructionString = fmt.Sprintf("[%d]", currentRXDelaysRemaining)
		}
		if nodeA.smRX.Stalled() {
			currentRXInstructionString = ""
		}

		err := setup.sim.Tick()
		if err != nil {
			t.Fatalf("error whilst ticking simulation: %v", err)
		}

		currentEBDOutput := ((nodeA.pio.PinOutputEnables()>>ebdPinNum)&1 == 1)
		currentEBCOutput := ((nodeA.pio.PinOutputEnables()>>ebcPinNum)&1 == 1)
		plus2EBDOutput := setup.ebd.LogicLevel()
		plus2EBCOutput := setup.ebc.LogicLevel()
		plus4EBDOutput := ((nodeA.pio.PinInputs()>>ebdPinNum)&1 == 1)
		plus4EBCOutput := ((nodeA.pio.PinInputs()>>ebcPinNum)&1 == 1)

		fmt.Printf("%d,\"%s\",%d,%v,%v,%v,%v,%v,%v,\"%s\",%d\n", cycle, currentTXInstructionString, currentTXDelaysRemaining, currentEBDOutput, currentEBCOutput, plus2EBDOutput, plus2EBCOutput, plus4EBDOutput, plus4EBCOutput, currentRXInstructionString, currentRXDelaysRemaining)

		for i, node := range setup.nodes {
			if (node.pio.IRQs()>>0)&1 == 1 {
				onErrorIRQ(node.smTX)
				err := node.pio.SetIRQ(0, false)
				if err != nil {
					t.Fatalf("failed to clear node [%s]'s error IRQ: %v", node.r.Label(), err)
				}
				t.Errorf("error: node [%s] raised an unexpected error IRQ at cycle %d", node.r.Label(), cycle)
			}
			if (node.pio.IRQs()>>1)&1 == 1 {
				onDoneIRQ(node.smTX)
				err := node.pio.SetIRQ(1, false)
				if err != nil {
					t.Fatalf("failed to clear node [%s]'s done IRQ: %v", node.r.Label(), err)
				}
				t.Logf("node [%s] raised a done IRQ at cycle %d", node.r.Label(), cycle)
			}

			if !node.smRX.FIFORXReader().IsEmpty() {
				word, err := node.smRX.FIFORXReader().Read()
				if err != nil {
					t.Fatalf("failed to read word from RX FIFO of node [%s]: %v", node.r.Label(), err)
				}
				t.Logf("node [%s] received word: 0x%08X at cycle %d", node.r.Label(), word, cycle)
				rxBuffers[i] = append(rxBuffers[i], word)
			}
		}
	}
	for i, node := range setup.nodes {
		if slices.Compare(rxBuffers[i], testMessage) != 0 {
			t.Errorf("error: node [%s] received incorrect data, expected %08X, got %08X", node.r.Label(), testMessage, rxBuffers[i])
		}
	}
}
