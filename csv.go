package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
)

type edbusCSV struct {
	rows       []edbusCSVRow
	rowIndex   uint
	nodeLabels []string
}

type edbusCSVRow struct {
	tickCount int
	nodeRows  []edbusCSVNodeRow
}

type edbusCSVNodeRow struct {
	prefix string

	txDividerTicksRemaining int
	txInstruction           string
	txDelays                int
	txEBD                   bool
	txEBC                   bool

	rxEBD                    bool
	rxEBC                    bool
	rxDividerTicksRemaininge int
	rxInstruction            string
	rxDelays                 int
}

func newCSV(edbus *edbus, maximumRows uint) *edbusCSV {
	c := &edbusCSV{}
	for _, node := range edbus.nodes {
		c.nodeLabels = append(c.nodeLabels, node.rp2040.Label())
	}
	c.rows = make([]edbusCSVRow, maximumRows)
	for i := range c.rows {
		c.rows[i].nodeRows = make([]edbusCSVNodeRow, len(edbus.nodes))
	}
	return c
}

func (c *edbusCSV) beginRow(edbus *edbus) {
	row := &c.rows[c.rowIndex]
	row.tickCount = int(edbus.simulation.TickCount())

	for i, node := range edbus.nodes {
		nodeRow := &row.nodeRows[i]

		nodeRow.prefix = node.rp2040.Label()

		nodeRow.txDividerTicksRemaining = int(node.stateMachineTX.ClockDividerTicksRemaining())
		txProgramCounter := node.stateMachineTX.ProgramCounter()
		nodeRow.txInstruction = edbus.programTXStrings[txProgramCounter-node.programTXOffset]
		nodeRow.txDelays = int(node.stateMachineTX.DelaysRemaining())
		if node.stateMachineTX.Stalled() {
			nodeRow.txInstruction = ""
		}

		nodeRow.rxDividerTicksRemaininge = int(node.stateMachineRX.ClockDividerTicksRemaining())
		rxProgramCounter := node.stateMachineRX.ProgramCounter()
		nodeRow.rxInstruction = edbus.programRXStrings[rxProgramCounter-node.programRXOffset]
		nodeRow.rxDelays = int(node.stateMachineRX.DelaysRemaining())
		if node.stateMachineRX.Stalled() {
			nodeRow.rxInstruction = ""
		}
	}

	c.rowIndex++
}

func (c *edbusCSV) endRow(edbus *edbus) {
	row := c.rows[len(c.rows)-1]
	for i := range row.nodeRows {
		node := edbus.nodes[i]

		row.nodeRows[i].txEBD = ((node.pioBlock.PinOutputEnables()>>ebdPinNumber)&1 == 1)
		row.nodeRows[i].txEBC = ((node.pioBlock.PinOutputEnables()>>ebcPinNumber)&1 == 1)
		row.nodeRows[i].rxEBD = ((node.pioBlock.PinInputs()>>ebdPinNumber)&1 == 1)
		row.nodeRows[i].rxEBC = ((node.pioBlock.PinInputs()>>ebcPinNumber)&1 == 1)
	}
	c.rows[len(c.rows)-1] = row
}

func (c *edbusCSV) writeToFile(filePath string) error {
	fileWriter, err := os.Create(filePath)
	if err != nil {
		return fmt.Errorf("failed to create csv file: %v", err)
	}
	w := csv.NewWriter(fileWriter)

	header := []string{"Tick"}
	nodeColumns := []string{
		"TX Divider", "TX Instruction", "TX Delays", "TX EBD", "TX EBC",
		"RX EBD", "RX EBC", "RX Divider", "RX Instruction", "RX Delays",
	}
	for _, label := range c.nodeLabels {
		for _, col := range nodeColumns {
			header = append(header, label+" "+col)
		}
	}
	err = w.Write(header)
	if err != nil {
		return fmt.Errorf("failed to write csv header: %v", err)
	}

	for _, row := range c.rows {
		record := []string{strconv.Itoa(row.tickCount)}
		for _, n := range row.nodeRows {
			if n.txDelays > 0 {
				n.txInstruction = "[" + strconv.Itoa(n.txDelays) + "]"
			}
			if n.rxDelays > 0 {
				n.rxInstruction = "[" + strconv.Itoa(n.rxDelays) + "]"
			}
			record = append(record,
				strconv.Itoa(n.txDividerTicksRemaining),
				n.txInstruction,
				strconv.Itoa(n.txDelays),
				strconv.FormatBool(n.txEBD),
				strconv.FormatBool(n.txEBC),

				strconv.FormatBool(n.rxEBD),
				strconv.FormatBool(n.rxEBC),
				strconv.Itoa(n.rxDividerTicksRemaininge),
				n.rxInstruction,
				strconv.Itoa(n.rxDelays),
			)
		}
		err := w.Write(record)
		if err != nil {
			return fmt.Errorf("failed to write csv row: %v", err)
		}
	}

	w.Flush()
	err = fileWriter.Close()
	if err != nil {
		return fmt.Errorf("failed to close csv file: %v", err)
	}

	return nil
}
