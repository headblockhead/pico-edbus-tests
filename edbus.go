package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"git.edwardh.dev/pio"
	"git.edwardh.dev/pio/gpio"
	"git.edwardh.dev/pio/instr"
	"git.edwardh.dev/pio/memory"
	"git.edwardh.dev/pio/pioblock"
	"git.edwardh.dev/pio/simulation"
	"git.edwardh.dev/pio/statemachine"
)

var ticksPerTransmission uint = 3000

var ebdPinNumber uint = 6
var ebcPinNumber uint = 7
var pioBlockNumber uint = 0
var txStateMachineNumber uint = 0
var rxStateMachineNumber uint = 1

var errorIRQNumber uint = 0
var doneIRQNumber uint = 1
var busyIRQNumber uint = 7

var programTX = memory.NewProgram([]uint16{
	instr.NewPushPull(true, false, true).Encode() | instr.NewSideset(0b00).Encode(2, false),                           //  0: pull   block           side 0
	instr.NewOut(instr.OutDestinationY, 1).Encode() | instr.NewSideset(0b00).Encode(2, false),                         //  1: out    y, 1            side 0
	instr.NewJump(instr.JumpYZero, 9).Encode() | instr.NewSideset(0b00).Encode(2, false) | instr.NewDelay(2).Encode(), //  2: jmp    !y, 9           side 0 [2]
	instr.NewWait(true, instr.WaitSourcePin, 1).Encode() | instr.NewSideset(0b11).Encode(2, false),                    //  3: wait   1 pin, 1        side 3
	instr.NewJump(instr.JumpPin, 10).Encode() | instr.NewSideset(0b11).Encode(2, false),                               //  4: jmp    pin, 10         side 3
	instr.NewIRQ(false, true, errorIRQNumber).Encode() | instr.NewSideset(0b11).Encode(2, false),                      //  5: irq    wait error_irq  side 3
	//     .wrap_target
	instr.NewPushPull(true, false, true).Encode() | instr.NewSideset(0b11).Encode(2, false),                                     //  6: pull   block           side 3
	instr.NewWait(false, instr.WaitSourceIRQ, busyIRQNumber).Encode() | instr.NewSideset(0b11).Encode(2, false),                 //  7: wait   0 irq, busy_irq side 3
	instr.NewJump(instr.JumpAlways, 10).Encode() | instr.NewSideset(0b01).Encode(2, false) | instr.NewDelay(7).Encode(),         //  8: jmp    10              side 1 [7]
	instr.NewWait(true, instr.WaitSourcePin, 1).Encode() | instr.NewSideset(0b10).Encode(2, false) | instr.NewDelay(1).Encode(), //  9: wait   1 pin, 1        side 2 [1]
	instr.NewJump(instr.JumpOSRENotEmpty, 1).Encode() | instr.NewSideset(0b00).Encode(2, false),                                 // 10: jmp    !osre, 1        side 0
	instr.NewJump(instr.JumpXNonZeroThenDecrement, 0).Encode() | instr.NewSideset(0b00).Encode(2, false),                        // 11: jmp    x--, 0          side 0
	instr.NewIRQ(false, true, doneIRQNumber).Encode() | instr.NewSideset(0b11).Encode(2, false) | instr.NewDelay(7).Encode(),    // 12: irq    wait done_irq   side 3 [7]
	//     .wrap
})

var programTXEntryPoint uint = 6
var programTXWrapFrom uint = 12
var programTXWrapTo uint = 6

func programTXInit(r *pio.RP2040, clockDivisor uint) (offset uint, err error) {
	if ebdPinNumber+1 != ebcPinNumber {
		return offset, errors.New("ebd+1 != ebc")
	}

	pio, err := r.PIO(pioBlockNumber)
	if err != nil {
		return offset, err
	}

	memoryWriter := pio.MemoryWriter()
	offset, err = memoryWriter.AddProgram(programTX)
	if err != nil {
		return offset, err
	}

	sm, err := pio.StateMachine(txStateMachineNumber)
	if err != nil {
		return offset, err
	}

	err = sm.SetWrap(programTXWrapTo+offset, programTXWrapFrom+offset)
	if err != nil {
		return offset, err
	}
	err = sm.SetBaseInPin(ebdPinNumber)
	if err != nil {
		return offset, err
	}
	err = sm.SetJumpPin(ebdPinNumber)
	if err != nil {
		return offset, err
	}
	err = sm.SetBaseSidesetPin(ebdPinNumber)
	if err != nil {
		return offset, err
	}
	err = sm.SetSideset(2, false, true)
	if err != nil {
		return offset, err
	}
	err = sm.SetFIFOJoin(statemachine.FIFOJoinTX)
	if err != nil {
		return offset, err
	}
	err = sm.SetClockDivisor(float32(clockDivisor))
	if err != nil {
		return offset, err
	}
	err = sm.SetOutShift(false, false, 32)
	if err != nil {
		return offset, err
	}

	err = pio.SetPinOutput(ebdPinNumber, true)
	if err != nil {
		return offset, err
	}
	err = pio.SetPinOutputEnable(ebdPinNumber, true)
	if err != nil {
		return offset, err
	}
	err = pio.SetPinOutput(ebcPinNumber, true)
	if err != nil {
		return offset, err
	}
	err = pio.SetPinOutputEnable(ebcPinNumber, true)
	if err != nil {
		return offset, err
	}

	var gpioFunction gpio.Function
	switch pioBlockNumber {
	case 0:
		gpioFunction = gpio.FunctionPIO0
	case 1:
		gpioFunction = gpio.FunctionPIO1
	default:
		return offset, errors.New("unknown pio")
	}
	ebdG, err := r.GPIO(ebdPinNumber)
	if err != nil {
		return offset, err
	}
	ebdP, err := r.Pad(ebdPinNumber)
	if err != nil {
		return offset, err
	}
	ebcG, err := r.GPIO(ebcPinNumber)
	if err != nil {
		return offset, err
	}
	ebcP, err := r.Pad(ebcPinNumber)
	if err != nil {
		return offset, err
	}

	err = ebdG.SetFunction(gpioFunction)
	if err != nil {
		return offset, err
	}
	err = ebdG.SetOutputEnableOverride(gpio.OverrideInvert)
	if err != nil {
		return offset, err
	}
	ebdP.SetPullDown(false)
	ebdP.SetPullUp(true)
	err = ebcG.SetFunction(gpioFunction)
	if err != nil {
		return offset, err
	}
	err = ebcG.SetOutputEnableOverride(gpio.OverrideInvert)
	if err != nil {
		return offset, err
	}
	ebcP.SetPullDown(false)
	ebcP.SetPullUp(true)

	err = pio.SetPinOutput(ebdPinNumber, false)
	if err != nil {
		return offset, err
	}
	err = pio.SetPinOutput(ebcPinNumber, false)
	if err != nil {
		return offset, err
	}

	err = sm.Init(offset + programTXEntryPoint)
	if err != nil {
		return offset, err
	}
	err = sm.ForceInstruction(instr.NewSet(instr.SetDestinationX, 7).Encode() | instr.NewSideset(0b11).Encode(2, false))
	if err != nil {
		return offset, err
	}
	sm.SetEnabled(true)

	return offset, nil
}

func onErrorIRQ(stateMachineRX *statemachine.StateMachine) error {
	stateMachineRX.ClearFIFOs()
	return stateMachineRX.ForceInstruction(instr.NewSet(instr.SetDestinationX, 7).Encode() | instr.NewSideset(0b11).Encode(2, false))
}

func onDoneIRQ(stateMachineTX *statemachine.StateMachine) error {
	return stateMachineTX.ForceInstruction(instr.NewSet(instr.SetDestinationX, 7).Encode() | instr.NewSideset(0b11).Encode(2, false))
}

var programRX = memory.NewProgram([]uint16{
	instr.NewSet(instr.SetDestinationY, 31).Encode(),                                  //  0: set    y, 31
	instr.NewWait(true, instr.WaitSourcePin, 1).Encode() | instr.NewDelay(1).Encode(), //  1: wait   1 pin, 1               [1]
	instr.NewIn(instr.InSourcePins, 1).Encode() | instr.NewDelay(2).Encode(),          //  2: in     pins, 1                [2]
	instr.NewJump(instr.JumpYNonZeroThenDecrement, 1).Encode(),                        //  3: jmp    y--, 1
	instr.NewJump(instr.JumpXNonZeroThenDecrement, 0).Encode(),                        //  4: jmp    x--, 0
	instr.NewSet(instr.SetDestinationX, 7).Encode(),                                   //  5: set    x, 7
	instr.NewIRQ(true, false, busyIRQNumber).Encode(),                                 //  6: irq    clear busy_irq
	instr.NewWait(false, instr.WaitSourcePin, 1).Encode(),                             //  7: wait   0 pin, 1
	instr.NewIRQ(false, false, busyIRQNumber).Encode(),                                //  8: irq    busy_irq
	instr.NewJump(instr.JumpPin, 0).Encode() | instr.NewDelay(5).Encode(),             //  9: jmp    pin, 0                 [5]
	//     .wrap_target
	instr.NewWait(true, instr.WaitSourcePin, 1).Encode() | instr.NewDelay(6).Encode(), // 10: wait   1 pin, 1               [6]
	instr.NewJump(instr.JumpPin, 6).Encode(),                                          // 11: jmp    pin, 6
	//     .wrap
})

var programRXEntryPoint uint = 5
var programRXWrapFrom uint = 11
var programRXWrapTo uint = 10

func programRXInit(r *pio.RP2040, clockDivisor uint) (offset uint, err error) {
	if ebdPinNumber+1 != ebcPinNumber {
		return offset, errors.New("ebd+1 != ebc")
	}

	pio, err := r.PIO(pioBlockNumber)
	if err != nil {
		return offset, err
	}

	memoryWriter := pio.MemoryWriter()
	offset, err = memoryWriter.AddProgram(programRX)
	if err != nil {
		return offset, err
	}

	sm, err := pio.StateMachine(rxStateMachineNumber)
	if err != nil {
		return offset, err
	}

	err = sm.SetWrap(programRXWrapTo+offset, programRXWrapFrom+offset)
	if err != nil {
		return offset, err
	}
	err = sm.SetBaseInPin(ebdPinNumber)
	if err != nil {
		return offset, err
	}
	err = sm.SetJumpPin(ebdPinNumber)
	if err != nil {
		return offset, err
	}
	err = sm.SetFIFOJoin(statemachine.FIFOJoinRX)
	if err != nil {
		return offset, err
	}
	err = sm.SetClockDivisor(float32(clockDivisor))
	if err != nil {
		return offset, err
	}
	err = sm.SetInShift(false, true, 32)
	if err != nil {
		return offset, err
	}

	err = sm.Init(offset + programRXEntryPoint)
	if err != nil {
		return offset, err
	}
	sm.SetEnabled(true)

	return offset, nil
}

var programTXStrings []string
var programRXStrings []string

type edbus struct {
	simulation *simulation.Simulation
	ebd        *simulation.Net
	ebc        *simulation.Net
	nodes      []*edbusNode
	csv        *edbusCSV
}

func uintToNodeLabel(i uint) string {
	c := string(rune('A' + i%26))
	if i < 26 {
		return c
	}
	return uintToNodeLabel(i/26-1) + c
}

func newEDBUS(t *testing.T, clockDivisor uint, nodeCount uint, maximumTicks uint) (*edbus, error) {
	edbus := &edbus{}
	edbus.simulation = simulation.New()

	edbus.ebd = simulation.NewNet("EBD")
	err := edbus.simulation.AddNet(edbus.ebd)
	if err != nil {
		return nil, err
	}

	edbus.ebc = simulation.NewNet("EBC")
	err = edbus.simulation.AddNet(edbus.ebc)
	if err != nil {
		return nil, err
	}

	for i := range nodeCount {
		label := uintToNodeLabel(i)

		node, err := newEDBUSNode(label, clockDivisor)
		if err != nil {
			return nil, err
		}
		err = edbus.simulation.AddTicker(node.rp2040)
		if err != nil {
			return nil, err
		}

		ebdCon, err := node.rp2040.Connection(ebdPinNumber)
		if err != nil {
			return nil, err
		}
		err = edbus.ebd.Connect(ebdCon)
		if err != nil {
			return nil, err
		}
		ebcCon, err := node.rp2040.Connection(ebcPinNumber)
		if err != nil {
			return nil, err
		}
		err = edbus.ebc.Connect(ebcCon)
		if err != nil {
			return nil, err
		}

		edbus.nodes = append(edbus.nodes, node)
	}

	edbus.csv = newCSV(edbus, maximumTicks)
	if programTXStrings == nil {
		programTXStrings, err = programTX.Strings(2, false)
		if err != nil {
			return nil, err
		}
	}
	if programRXStrings == nil {
		programRXStrings, err = programRX.Strings(0, false)
		if err != nil {
			return nil, err
		}
	}

	t.Cleanup(func() {
		if t.Failed() {
			err := edbus.csv.writeToFile(filepath.Join(t.ArtifactDir(), "trace.csv"))
			if err != nil {
				t.Errorf("failed to write trace.csv: %v", err)
			}
		} else {
			edbus.csv = nil
		}
	})

	return edbus, nil
}

func (edbus *edbus) tick() error {
	edbus.csv.beginRow(edbus)
	err := edbus.simulation.Tick()
	if err != nil {
		return err
	}
	edbus.csv.endRow(edbus)
	return nil
}

func (edbus *edbus) checkTXIRQs(onError func(i int, node *edbusNode) error, onDone func(i int, node *edbusNode) error) error {
	for i, node := range edbus.nodes {
		err := node.checkTXIRQs(func() error {
			return onError(i, node)
		}, func() error {
			return onDone(i, node)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (edbus *edbus) readRXFIFOs() ([]*uint32, error) {
	data := make([]*uint32, len(edbus.nodes))
	for i, node := range edbus.nodes {
		if !node.stateMachineRX.FIFORXReader().IsEmpty() {
			word, err := node.stateMachineRX.FIFORXReader().Read()
			if err != nil {
				return nil, fmt.Errorf("error reading node [%s]'s RX FIFO: %w", node.rp2040.Label(), err)
			}
			data[i] = &word
		}
	}
	return data, nil
}

type edbusNode struct {
	rp2040   *pio.RP2040
	pioBlock *pioblock.PIOBlock

	stateMachineTX  *statemachine.StateMachine
	programTXOffset uint

	stateMachineRX  *statemachine.StateMachine
	programRXOffset uint
}

func newEDBUSNode(label string, clockDivisor uint) (*edbusNode, error) {
	node := &edbusNode{}
	node.rp2040 = pio.NewRP2040(label)

	var err error
	node.pioBlock, err = node.rp2040.PIO(pioBlockNumber)
	if err != nil {
		return nil, err
	}

	node.programTXOffset, err = programTXInit(node.rp2040, clockDivisor)
	if err != nil {
		return nil, err
	}
	node.stateMachineTX, err = node.pioBlock.StateMachine(txStateMachineNumber)
	if err != nil {
		return nil, err
	}

	node.programRXOffset, err = programRXInit(node.rp2040, clockDivisor)
	if err != nil {
		return nil, err
	}
	node.stateMachineRX, err = node.pioBlock.StateMachine(rxStateMachineNumber)
	if err != nil {
		return nil, err
	}

	err = node.rp2040.Tick()
	if err != nil {
		return nil, err
	}

	return node, nil
}

func (node *edbusNode) checkTXIRQs(onError func() error, onDone func() error) error {
	if (node.pioBlock.IRQs()>>errorIRQNumber)&1 == 1 {
		err := onErrorIRQ(node.stateMachineTX)
		if err != nil {
			return fmt.Errorf("error handling node [%s]'s error IRQ: %w", node.rp2040.Label(), err)
		}
		err = node.pioBlock.SetIRQ(errorIRQNumber, false)
		if err != nil {
			return fmt.Errorf("error clearing node [%s]'s error IRQ: %w", node.rp2040.Label(), err)
		}
		err = onError()
		if err != nil {
			return fmt.Errorf("error running node [%s]'s onError function: %w", node.rp2040.Label(), err)
		}
	}
	if (node.pioBlock.IRQs()>>uint8(doneIRQNumber))&1 == 1 {
		err := onDoneIRQ(node.stateMachineTX)
		if err != nil {
			return fmt.Errorf("error handling node [%s]'s done IRQ: %w", node.rp2040.Label(), err)
		}
		err = node.pioBlock.SetIRQ(doneIRQNumber, false)
		if err != nil {
			return fmt.Errorf("error clearing node [%s]'s done IRQ: %w", node.rp2040.Label(), err)
		}
		err = onDone()
		if err != nil {
			return fmt.Errorf("error running node [%s]'s onDone function: %w", node.rp2040.Label(), err)
		}
	}
	return nil
}

func (node *edbusNode) writeTXMessage(message [8]uint32) error {
	for i, word := range message {
		err := node.stateMachineTX.FIFOTXWriter().Write(word)
		if err != nil {
			return fmt.Errorf("failed to write word index %d to node [%s]'s TX FIFO: %w", i, node.rp2040.Label(), err)
		}
	}
	return nil
}

func (node *edbusNode) offsetTicks(offset uint) error {
	for range offset {
		// Execute 'nop' instructions so that the extra ticks don't affect the main program.
		err := node.stateMachineTX.ForceInstruction(instr.EncodeNOP())
		if err != nil {
			return fmt.Errorf("error forcing instruction on TX state machine for node [%s]: %v", node.rp2040.Label(), err)
		}
		err = node.stateMachineTX.Tick()
		if err != nil {
			return fmt.Errorf("error ticking TX state machine for node [%s]: %v", node.rp2040.Label(), err)
		}
		err = node.stateMachineRX.ForceInstruction(instr.EncodeNOP())
		if err != nil {
			return fmt.Errorf("error forcing instruction on RX state machine for node [%s]: %v", node.rp2040.Label(), err)
		}
		err = node.stateMachineRX.Tick()
		if err != nil {
			return fmt.Errorf("error ticking RX state machine for node [%s]: %v", node.rp2040.Label(), err)
		}
	}
	return nil
}
