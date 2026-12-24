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

var EBDPinNumber uint = 6
var EBCPinNumber uint = 7
var PIOBlockNumber uint = 0
var TXStateMachineNumber uint = 0
var RXStateMachineNumber uint = 1

var ErrorIRQNumber uint = 0
var DoneIRQNumber uint = 1
var BusyIRQNumber uint = 7

var ProgramTX = memory.NewProgram([]uint16{
	instr.NewPushPull(true, false, true).Encode() | instr.NewSideset(0b00).Encode(2, false),                           //  0: pull   block           side 0
	instr.NewOut(instr.OutDestinationY, 1).Encode() | instr.NewSideset(0b00).Encode(2, false),                         //  1: out    y, 1            side 0
	instr.NewJump(instr.JumpYZero, 9).Encode() | instr.NewSideset(0b00).Encode(2, false) | instr.NewDelay(2).Encode(), //  2: jmp    !y, 9           side 0 [2]
	instr.NewWait(true, instr.WaitSourcePin, 1).Encode() | instr.NewSideset(0b11).Encode(2, false),                    //  3: wait   1 pin, 1        side 3
	instr.NewJump(instr.JumpPin, 10).Encode() | instr.NewSideset(0b11).Encode(2, false),                               //  4: jmp    pin, 10         side 3
	instr.NewIRQ(false, true, ErrorIRQNumber).Encode() | instr.NewSideset(0b11).Encode(2, false),                      //  5: irq    wait error_irq  side 3
	//     .wrap_target
	instr.NewPushPull(true, false, true).Encode() | instr.NewSideset(0b11).Encode(2, false),                                     //  6: pull   block           side 3
	instr.NewWait(false, instr.WaitSourceIRQ, BusyIRQNumber).Encode() | instr.NewSideset(0b11).Encode(2, false),                 //  7: wait   0 irq, busy_irq side 3
	instr.NewJump(instr.JumpAlways, 10).Encode() | instr.NewSideset(0b01).Encode(2, false) | instr.NewDelay(7).Encode(),         //  8: jmp    10              side 1 [7]
	instr.NewWait(true, instr.WaitSourcePin, 1).Encode() | instr.NewSideset(0b10).Encode(2, false) | instr.NewDelay(1).Encode(), //  9: wait   1 pin, 1        side 2 [1]
	instr.NewJump(instr.JumpOSRENotEmpty, 1).Encode() | instr.NewSideset(0b00).Encode(2, false),                                 // 10: jmp    !osre, 1        side 0
	instr.NewJump(instr.JumpXNonZeroThenDecrement, 0).Encode() | instr.NewSideset(0b00).Encode(2, false),                        // 11: jmp    x--, 0          side 0
	instr.NewIRQ(false, true, DoneIRQNumber).Encode() | instr.NewSideset(0b11).Encode(2, false) | instr.NewDelay(7).Encode(),    // 12: irq    wait done_irq   side 3 [7]
	//     .wrap
})

var ProgramTXEntryPoint uint = 6
var ProgramTXWrapFrom uint = 12
var ProgramTXWrapTo uint = 6

func ProgramTXInit(r *pio.RP2040, clockDivisor uint) (offset uint, err error) {
	if EBDPinNumber+1 != EBCPinNumber {
		return offset, errors.New("ebd+1 != ebc")
	}

	pio, err := r.PIO(PIOBlockNumber)
	if err != nil {
		return offset, err
	}

	memoryWriter := pio.MemoryWriter()
	offset, err = memoryWriter.AddProgram(ProgramTX)
	if err != nil {
		return offset, err
	}

	sm, err := pio.StateMachine(TXStateMachineNumber)
	if err != nil {
		return offset, err
	}

	err = sm.SetWrap(ProgramTXWrapTo+offset, ProgramTXWrapFrom+offset)
	if err != nil {
		return offset, err
	}
	err = sm.SetBaseInPin(EBDPinNumber)
	if err != nil {
		return offset, err
	}
	err = sm.SetJumpPin(EBDPinNumber)
	if err != nil {
		return offset, err
	}
	err = sm.SetBaseSidesetPin(EBDPinNumber)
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

	err = pio.SetPinOutput(EBDPinNumber, true)
	if err != nil {
		return offset, err
	}
	err = pio.SetPinOutputEnable(EBDPinNumber, true)
	if err != nil {
		return offset, err
	}
	err = pio.SetPinOutput(EBCPinNumber, true)
	if err != nil {
		return offset, err
	}
	err = pio.SetPinOutputEnable(EBCPinNumber, true)
	if err != nil {
		return offset, err
	}

	var gpioFunction gpio.Function
	switch PIOBlockNumber {
	case 0:
		gpioFunction = gpio.FunctionPIO0
	case 1:
		gpioFunction = gpio.FunctionPIO1
	default:
		return offset, errors.New("unknown pio")
	}
	ebdG, err := r.GPIO(EBDPinNumber)
	if err != nil {
		return offset, err
	}
	ebdP, err := r.Pad(EBDPinNumber)
	if err != nil {
		return offset, err
	}
	ebcG, err := r.GPIO(EBCPinNumber)
	if err != nil {
		return offset, err
	}
	ebcP, err := r.Pad(EBCPinNumber)
	if err != nil {
		return offset, err
	}

	ebdG.SetFunction(gpioFunction)
	ebdG.SetOutputEnableOverride(gpio.OverrideInvert)
	ebdP.SetPullDown(false)
	ebdP.SetPullUp(true)
	ebcG.SetFunction(gpioFunction)
	ebcG.SetOutputEnableOverride(gpio.OverrideInvert)
	ebcP.SetPullDown(false)
	ebcP.SetPullUp(true)

	err = pio.SetPinOutput(EBDPinNumber, false)
	if err != nil {
		return offset, err
	}
	err = pio.SetPinOutput(EBCPinNumber, false)
	if err != nil {
		return offset, err
	}

	err = sm.Init(offset + ProgramTXEntryPoint)
	if err != nil {
		return offset, err
	}
	sm.ForceInstruction(instr.NewSet(instr.SetDestinationX, 7).Encode() | instr.NewSideset(0b11).Encode(2, false))
	sm.SetEnabled(true)

	return offset, nil
}

func onErrorIRQ(stateMachineRX *statemachine.StateMachine) {
	stateMachineRX.ClearFIFOs()
	stateMachineRX.ForceInstruction(instr.NewSet(instr.SetDestinationX, 7).Encode() | instr.NewSideset(0b11).Encode(2, false))
}

func onDoneIRQ(stateMachineTX *statemachine.StateMachine) {
	stateMachineTX.ForceInstruction(instr.NewSet(instr.SetDestinationX, 7).Encode() | instr.NewSideset(0b11).Encode(2, false))
}

var ProgramRX = memory.NewProgram([]uint16{
	instr.NewSet(instr.SetDestinationY, 31).Encode(),                                  //  0: set    y, 31
	instr.NewWait(true, instr.WaitSourcePin, 1).Encode() | instr.NewDelay(1).Encode(), //  1: wait   1 pin, 1               [1]
	instr.NewIn(instr.InSourcePins, 1).Encode() | instr.NewDelay(2).Encode(),          //  2: in     pins, 1                [2]
	instr.NewJump(instr.JumpYNonZeroThenDecrement, 1).Encode(),                        //  3: jmp    y--, 1
	instr.NewJump(instr.JumpXNonZeroThenDecrement, 0).Encode(),                        //  4: jmp    x--, 0
	instr.NewSet(instr.SetDestinationX, 7).Encode(),                                   //  5: set    x, 7
	instr.NewIRQ(true, false, BusyIRQNumber).Encode(),                                 //  6: irq    clear busy_irq
	instr.NewWait(false, instr.WaitSourcePin, 1).Encode(),                             //  7: wait   0 pin, 1
	instr.NewIRQ(false, false, BusyIRQNumber).Encode(),                                //  8: irq    busy_irq
	instr.NewJump(instr.JumpPin, 0).Encode() | instr.NewDelay(5).Encode(),             //  9: jmp    pin, 0                 [5]
	//     .wrap_target
	instr.NewWait(true, instr.WaitSourcePin, 1).Encode() | instr.NewDelay(6).Encode(), // 10: wait   1 pin, 1               [6]
	instr.NewJump(instr.JumpPin, 6).Encode(),                                          // 11: jmp    pin, 6
	//     .wrap
})

var ProgramRXEntryPoint uint = 5
var ProgramRXWrapFrom uint = 11
var ProgramRXWrapTo uint = 10

func ProgramRXInit(r *pio.RP2040, clockDivisor uint) (offset uint, err error) {
	if EBDPinNumber+1 != EBCPinNumber {
		return offset, errors.New("ebd+1 != ebc")
	}

	pio, err := r.PIO(PIOBlockNumber)
	if err != nil {
		return offset, err
	}

	memoryWriter := pio.MemoryWriter()
	offset, err = memoryWriter.AddProgram(ProgramRX)
	if err != nil {
		return offset, err
	}

	sm, err := pio.StateMachine(RXStateMachineNumber)
	if err != nil {
		return offset, err
	}

	err = sm.SetWrap(ProgramRXWrapTo+offset, ProgramRXWrapFrom+offset)
	if err != nil {
		return offset, err
	}
	err = sm.SetBaseInPin(EBDPinNumber)
	if err != nil {
		return offset, err
	}
	err = sm.SetJumpPin(EBDPinNumber)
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

	err = sm.Init(offset + ProgramRXEntryPoint)
	if err != nil {
		return offset, err
	}
	sm.SetEnabled(true)

	return offset, nil
}

type EDBUS struct {
	Simulation       *simulation.Simulation
	EBD              *simulation.Net
	EBC              *simulation.Net
	Nodes            []*EDBUSNode
	CSV              *CSV
	ProgramTXStrings []string
	ProgramRXStrings []string
}

func uintToNodeLabel(i uint) string {
	c := string(rune('A' + i%26))
	if i < 26 {
		return c
	}
	return uintToNodeLabel(i/26-1) + c
}

func NewEDBUS(t *testing.T, clockDivisor uint, nodeCount uint, maximumTicks uint) (*EDBUS, error) {
	edbus := &EDBUS{}
	edbus.Simulation = simulation.New()

	edbus.EBD = simulation.NewNet("EBD")
	err := edbus.Simulation.AddNet(edbus.EBD)
	if err != nil {
		return nil, err
	}

	edbus.EBC = simulation.NewNet("EBC")
	err = edbus.Simulation.AddNet(edbus.EBC)
	if err != nil {
		return nil, err
	}

	for i := range nodeCount {
		label := uintToNodeLabel(i)

		node, err := NewEDBUSNode(label, clockDivisor)
		if err != nil {
			return nil, err
		}
		err = edbus.Simulation.AddTicker(node.RP2040)
		if err != nil {
			return nil, err
		}

		ebdCon, err := node.RP2040.Connection(EBDPinNumber)
		if err != nil {
			return nil, err
		}
		err = edbus.EBD.Connect(ebdCon)
		if err != nil {
			return nil, err
		}
		ebcCon, err := node.RP2040.Connection(EBCPinNumber)
		if err != nil {
			return nil, err
		}
		err = edbus.EBC.Connect(ebcCon)
		if err != nil {
			return nil, err
		}

		edbus.Nodes = append(edbus.Nodes, node)
	}

	edbus.CSV = NewCSV(edbus, maximumTicks)
	edbus.ProgramTXStrings, err = ProgramTX.Strings(2, false)
	if err != nil {
		return nil, err
	}
	edbus.ProgramRXStrings, err = ProgramRX.Strings(0, false)
	if err != nil {
		return nil, err
	}

	t.Cleanup(func() {
		if t.Failed() {
			err := edbus.CSV.WriteToFile(filepath.Join(t.ArtifactDir(), "trace.csv"))
			if err != nil {
				t.Errorf("failed to write trace.csv: %v", err)
			}
		}
	})

	return edbus, nil
}

func (edbus *EDBUS) Tick() error {
	edbus.CSV.BeginRow(edbus)
	err := edbus.Simulation.Tick()
	if err != nil {
		return err
	}
	edbus.CSV.EndRow(edbus)
	return nil
}

func (edbus *EDBUS) CheckTXIRQs(onError func(node *EDBUSNode) error, onDone func(node *EDBUSNode) error) error {
	for _, node := range edbus.Nodes {
		err := node.CheckTXIRQs(func() error {
			return onError(node)
		}, func() error {
			return onDone(node)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (edbus *EDBUS) ReadRXFIFOs(rxBuffers [][]uint32) error {
	for i, node := range edbus.Nodes {
		if !node.StateMachineRX.FIFORXReader().IsEmpty() {
			word, err := node.StateMachineRX.FIFORXReader().Read()
			if err != nil {
				return fmt.Errorf("error reading node [%s]'s RX FIFO: %w", node.RP2040.Label(), err)
			}
			rxBuffers[i] = append(rxBuffers[i], word)
		}
	}
	return nil
}

type EDBUSNode struct {
	RP2040   *pio.RP2040
	PIOBlock *pioblock.PIOBlock

	StateMachineTX  *statemachine.StateMachine
	ProgramTXOffset uint

	StateMachineRX  *statemachine.StateMachine
	ProgramRXOffset uint
}

func NewEDBUSNode(label string, clockDivisor uint) (*EDBUSNode, error) {
	node := &EDBUSNode{}
	node.RP2040 = pio.NewRP2040(label)

	var err error
	node.PIOBlock, err = node.RP2040.PIO(PIOBlockNumber)
	if err != nil {
		return nil, err
	}

	node.ProgramTXOffset, err = ProgramTXInit(node.RP2040, clockDivisor)
	if err != nil {
		return nil, err
	}
	node.StateMachineTX, err = node.PIOBlock.StateMachine(TXStateMachineNumber)
	if err != nil {
		return nil, err
	}

	node.ProgramRXOffset, err = ProgramRXInit(node.RP2040, clockDivisor)
	if err != nil {
		return nil, err
	}
	node.StateMachineRX, err = node.PIOBlock.StateMachine(RXStateMachineNumber)
	if err != nil {
		return nil, err
	}

	return node, nil
}

func (node *EDBUSNode) CheckTXIRQs(onError func() error, onDone func() error) error {
	if (node.PIOBlock.IRQs()>>ErrorIRQNumber)&1 == 1 {
		onErrorIRQ(node.StateMachineTX)
		err := node.PIOBlock.SetIRQ(ErrorIRQNumber, false)
		if err != nil {
			return fmt.Errorf("error clearing node [%s]'s error IRQ: %w", node.RP2040.Label(), err)
		}
		err = onError()
		if err != nil {
			return fmt.Errorf("error handling node [%s]'s error IRQ: %w", node.RP2040.Label(), err)
		}
	}
	if (node.PIOBlock.IRQs()>>uint8(DoneIRQNumber))&1 == 1 {
		onDoneIRQ(node.StateMachineTX)
		err := node.PIOBlock.SetIRQ(DoneIRQNumber, false)
		if err != nil {
			return fmt.Errorf("error clearing node [%s]'s done IRQ: %w", node.RP2040.Label(), err)
		}
		err = onDone()
		if err != nil {
			return fmt.Errorf("error handling node [%s]'s done IRQ: %w", node.RP2040.Label(), err)
		}
	}
	return nil
}

func (node *EDBUSNode) WriteTXMessage(message [8]uint32) error {
	for i, word := range message {
		err := node.StateMachineTX.FIFOTXWriter().Write(word)
		if err != nil {
			return fmt.Errorf("failed to write word index %d to node [%s]'s TX FIFO: %w", i, node.RP2040.Label(), err)
		}
	}
	return nil
}
