package main

import (
	"errors"

	"git.edwardh.dev/pio"
	"git.edwardh.dev/pio/gpio"
	"git.edwardh.dev/pio/instr"
	"git.edwardh.dev/pio/memory"
	"git.edwardh.dev/pio/pioblock"
	"git.edwardh.dev/pio/simulation"
	"git.edwardh.dev/pio/statemachine"
)

var programTX = memory.NewProgram([]uint16{
	instr.NewPushPull(true, false, true).Encode() | instr.NewSideset(0b00).Encode(2, false),                           //  0: pull   block           side 0
	instr.NewOut(instr.OutDestinationY, 1).Encode() | instr.NewSideset(0b00).Encode(2, false),                         //  1: out    y, 1            side 0
	instr.NewJump(instr.JumpYZero, 9).Encode() | instr.NewSideset(0b00).Encode(2, false) | instr.NewDelay(2).Encode(), //  2: jmp    !y, 9           side 0 [2]
	instr.NewWait(true, instr.WaitSourcePin, 1).Encode() | instr.NewSideset(0b11).Encode(2, false),                    //  3: wait   1 pin, 1        side 3
	instr.NewJump(instr.JumpPin, 10).Encode() | instr.NewSideset(0b11).Encode(2, false),                               //  4: jmp    pin, 10         side 3
	instr.NewIRQ(false, true, 0).Encode() | instr.NewSideset(0b11).Encode(2, false),                                   //  5: irq    wait 0          side 3
	//     .wrap_target
	instr.NewPushPull(true, false, true).Encode() | instr.NewSideset(0b11).Encode(2, false),                                     //  6: pull   block           side 3
	instr.NewWait(false, instr.WaitSourceIRQ, 7).Encode() | instr.NewSideset(0b11).Encode(2, false),                             //  7: wait   0 irq, 7        side 3
	instr.NewJump(instr.JumpAlways, 10).Encode() | instr.NewSideset(0b01).Encode(2, false) | instr.NewDelay(7).Encode(),         //  8: jmp    10              side 1 [7]
	instr.NewWait(true, instr.WaitSourcePin, 1).Encode() | instr.NewSideset(0b10).Encode(2, false) | instr.NewDelay(1).Encode(), //  9: wait   1 pin, 1        side 2 [1]
	instr.NewJump(instr.JumpOSRENotEmpty, 1).Encode() | instr.NewSideset(0b00).Encode(2, false),                                 // 10: jmp    !osre, 1        side 0
	instr.NewJump(instr.JumpXNonZeroThenDecrement, 0).Encode() | instr.NewSideset(0b00).Encode(2, false),                        // 11: jmp    x--, 0          side 0
	instr.NewIRQ(false, true, 1).Encode() | instr.NewSideset(0b11).Encode(2, false) | instr.NewDelay(7).Encode(),                // 12: irq    wait 1          side 3 [7]
	//     .wrap
})
var txProgramStrings, _ = programTX.Strings(2, false)

var programTXEntryPoint uint = 6
var programTXWrapFrom uint = 12
var programTXWrapTo uint = 6

var programRX = memory.NewProgram([]uint16{
	instr.NewSet(instr.SetDestinationY, 31).Encode(),                                  //  0: set    y, 31
	instr.NewWait(true, instr.WaitSourcePin, 1).Encode() | instr.NewDelay(1).Encode(), //  1: wait   1 pin, 1               [1]
	instr.NewIn(instr.InSourcePins, 1).Encode() | instr.NewDelay(2).Encode(),          //  2: in     pins, 1                [2]
	instr.NewJump(instr.JumpYNonZeroThenDecrement, 1).Encode(),                        //  3: jmp    y--, 1
	instr.NewJump(instr.JumpXNonZeroThenDecrement, 0).Encode(),                        //  4: jmp    x--, 0
	instr.NewSet(instr.SetDestinationX, 7).Encode(),                                   //  5: set    x, 7
	instr.NewIRQ(true, false, 7).Encode(),                                             //  6: irq    clear 7
	instr.NewWait(false, instr.WaitSourcePin, 1).Encode(),                             //  7: wait   0 pin, 1
	instr.NewIRQ(false, false, 7).Encode(),                                            //  8: irq    7
	instr.NewJump(instr.JumpPin, 0).Encode() | instr.NewDelay(5).Encode(),             //  9: jmp    pin, 0                 [5]
	//     .wrap_target
	instr.NewWait(true, instr.WaitSourcePin, 1).Encode() | instr.NewDelay(6).Encode(), // 10: wait   1 pin, 1               [6]
	instr.NewJump(instr.JumpPin, 6).Encode(),                                          // 11: jmp    pin, 6
	//     .wrap
})
var rxProgramStrings, _ = programRX.Strings(0, false)

var programRXEntryPoint uint = 5
var programRXWrapFrom uint = 11
var programRXWrapTo uint = 10

var ebdPinNum uint = 6
var ebcPinNum uint = 7
var edbusPIONum uint = 0
var txSMNum uint = 0
var rxSMNum uint = 1

func setupTX(r *pio.RP2040, clockDivisor uint) (offset uint, err error) {
	if ebdPinNum+1 != ebcPinNum {
		return offset, errors.New("ebd+1 != ebc")
	}

	pio, err := r.PIO(edbusPIONum)
	if err != nil {
		return offset, err
	}

	memoryWriter := pio.MemoryWriter()
	offset, err = memoryWriter.AddProgram(programTX)
	if err != nil {
		return offset, err
	}

	sm, err := pio.StateMachine(txSMNum)
	if err != nil {
		return offset, err
	}

	err = sm.SetWrap(programTXWrapTo+offset, programTXWrapFrom+offset)
	if err != nil {
		return offset, err
	}
	err = sm.SetBaseInPin(ebdPinNum)
	if err != nil {
		return offset, err
	}
	err = sm.SetJumpPin(ebdPinNum)
	if err != nil {
		return offset, err
	}
	err = sm.SetBaseSidesetPin(ebdPinNum)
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

	err = pio.SetPinOutput(ebdPinNum, true)
	if err != nil {
		return offset, err
	}
	err = pio.SetPinOutputEnable(ebdPinNum, true)
	if err != nil {
		return offset, err
	}
	err = pio.SetPinOutput(ebcPinNum, true)
	if err != nil {
		return offset, err
	}
	err = pio.SetPinOutputEnable(ebcPinNum, true)
	if err != nil {
		return offset, err
	}

	var gpioFunction gpio.Function
	switch edbusPIONum {
	case 0:
		gpioFunction = gpio.FunctionPIO0
	case 1:
		gpioFunction = gpio.FunctionPIO1
	default:
		return offset, errors.New("unknown pio")
	}
	ebdG, err := r.GPIO(ebdPinNum)
	if err != nil {
		return offset, err
	}
	ebdP, err := r.Pad(ebdPinNum)
	if err != nil {
		return offset, err
	}
	ebcG, err := r.GPIO(ebcPinNum)
	if err != nil {
		return offset, err
	}
	ebcP, err := r.Pad(ebcPinNum)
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

	err = pio.SetPinOutput(ebdPinNum, false)
	if err != nil {
		return offset, err
	}
	err = pio.SetPinOutput(ebcPinNum, false)
	if err != nil {
		return offset, err
	}

	sm.Init(offset + programTXEntryPoint)
	sm.ForceInstruction(instr.NewSet(instr.SetDestinationX, 7).Encode() | instr.NewSideset(0b11).Encode(2, false))
	sm.SetEnabled(true)

	return offset, nil
}

func setupRX(r *pio.RP2040, clockDivisor uint) (offset uint, err error) {
	if ebdPinNum+1 != ebcPinNum {
		return offset, errors.New("ebd+1 != ebc")
	}

	pio, err := r.PIO(edbusPIONum)
	if err != nil {
		return offset, err
	}

	memoryWriter := pio.MemoryWriter()
	offset, err = memoryWriter.AddProgram(programRX)
	if err != nil {
		return offset, err
	}

	sm, err := pio.StateMachine(rxSMNum)
	if err != nil {
		return offset, err
	}

	err = sm.SetWrap(programRXWrapTo+offset, programRXWrapFrom+offset)
	if err != nil {
		return offset, err
	}
	err = sm.SetBaseInPin(ebdPinNum)
	if err != nil {
		return offset, err
	}
	err = sm.SetJumpPin(ebdPinNum)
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

	sm.Init(offset + programRXEntryPoint)
	sm.SetEnabled(true)

	return offset, nil
}

type edbusSetupNode struct {
	r               *pio.RP2040
	pio             *pioblock.PIOBlock
	smTX            *statemachine.StateMachine
	smRX            *statemachine.StateMachine
	txProgramOffset uint
	rxProgramOffset uint
}

func newEDBUSSetupRP2040(label string, clockDivisor uint, rxTickOffset uint) (node edbusSetupNode, err error) {
	node.r = pio.NewRP2040(label)

	node.pio, err = node.r.PIO(edbusPIONum)
	if err != nil {
		return node, err
	}

	node.txProgramOffset, err = setupTX(node.r, clockDivisor)
	if err != nil {
		return node, err
	}
	node.smTX, err = node.pio.StateMachine(txSMNum)
	if err != nil {
		return node, err
	}

	node.rxProgramOffset, err = setupRX(node.r, clockDivisor)
	if err != nil {
		return node, err
	}
	node.smRX, err = node.pio.StateMachine(rxSMNum)
	if err != nil {
		return node, err
	}

	for range rxTickOffset {
		node.smRX.ForceInstruction(instr.EncodeNOP())
		node.smRX.Tick()
	}

	return node, nil
}

type edbusSetup struct {
	sim *simulation.Simulation

	ebd *simulation.Net
	ebc *simulation.Net

	nodes []edbusSetupNode
}

func setupSimulation(clockDivisor uint, rxTickOffset uint, nodeCount uint) (setup edbusSetup, err error) {
	setup.sim = simulation.New()

	setup.ebd = simulation.NewNet("EBD")
	err = setup.sim.AddNet(setup.ebd)
	if err != nil {
		return setup, err
	}

	setup.ebc = simulation.NewNet("EBC")
	err = setup.sim.AddNet(setup.ebc)
	if err != nil {
		return setup, err
	}

	if nodeCount > 5 {
		return setup, errors.New("nodeCount > 5")
	}

	for _, l := range []string{"A", "B", "C", "D", "E"}[:nodeCount] {
		node, err := newEDBUSSetupRP2040(l, clockDivisor, rxTickOffset)
		if err != nil {
			return setup, err
		}
		err = setup.sim.AddTicker(node.r)
		if err != nil {
			return setup, err
		}

		ebdCon, err := node.r.Connection(ebdPinNum)
		if err != nil {
			return setup, err
		}
		err = setup.ebd.Connect(ebdCon)
		if err != nil {
			return setup, err
		}
		ebcCon, err := node.r.Connection(ebcPinNum)
		if err != nil {
			return setup, err
		}
		err = setup.ebc.Connect(ebcCon)
		if err != nil {
			return setup, err
		}

		setup.nodes = append(setup.nodes, node)
	}

	return setup, nil
}

func onDoneIRQ(smTX *statemachine.StateMachine) {
	smTX.ForceInstruction(instr.NewSet(instr.SetDestinationX, 7).Encode() | instr.NewSideset(0b11).Encode(2, false))
}

func onErrorIRQ(smTX *statemachine.StateMachine) {
	smTX.ClearFIFOs()
	smTX.ForceInstruction(instr.NewSet(instr.SetDestinationX, 7).Encode() | instr.NewSideset(0b11).Encode(2, false))
}
