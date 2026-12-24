package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
)

type CSV struct {
	Rows       []CSVRow
	RowIndex   uint
	NodeLabels []string
}

type CSVRow struct {
	TickCount int
	NodeRows  []CSVNodeRow
}

type CSVNodeRow struct {
	Prefix string

	TXDividerTicksRemaining int
	TXInstruction           string
	TXDelays                int
	TXEBD                   bool
	TXEBC                   bool

	RXEBD                   bool
	RXEBC                   bool
	RXDividerTicksRemaining int
	RXInstruction           string
	RXDelays                int
}

func NewCSV(edbus *EDBUS, maximumRows uint) *CSV {
	c := &CSV{}
	for _, node := range edbus.Nodes {
		c.NodeLabels = append(c.NodeLabels, node.RP2040.Label())
	}
	c.Rows = make([]CSVRow, maximumRows)
	for i := range c.Rows {
		c.Rows[i].NodeRows = make([]CSVNodeRow, len(edbus.Nodes))
	}
	return c
}

func (c *CSV) BeginRow(edbus *EDBUS) {
	row := &c.Rows[c.RowIndex]
	row.TickCount = int(edbus.Simulation.TickCount())

	for i, node := range edbus.Nodes {
		nodeRow := &row.NodeRows[i]

		nodeRow.Prefix = node.RP2040.Label()

		nodeRow.TXDividerTicksRemaining = int(node.StateMachineTX.ClockDividerTicksRemaining())
		txProgramCounter := node.StateMachineTX.ProgramCounter()
		nodeRow.TXInstruction = edbus.ProgramTXStrings[txProgramCounter-node.ProgramTXOffset]
		nodeRow.TXDelays = int(node.StateMachineTX.DelaysRemaining())
		if node.StateMachineTX.Stalled() {
			nodeRow.TXInstruction = ""
		}

		nodeRow.RXDividerTicksRemaining = int(node.StateMachineRX.ClockDividerTicksRemaining())
		rxProgramCounter := node.StateMachineRX.ProgramCounter()
		nodeRow.RXInstruction = edbus.ProgramRXStrings[rxProgramCounter-node.ProgramRXOffset]
		nodeRow.RXDelays = int(node.StateMachineRX.DelaysRemaining())
		if node.StateMachineRX.Stalled() {
			nodeRow.RXInstruction = ""
		}
	}

	c.RowIndex++
}

func (c *CSV) EndRow(edbus *EDBUS) {
	row := c.Rows[len(c.Rows)-1]
	for i := range row.NodeRows {
		node := edbus.Nodes[i]

		row.NodeRows[i].TXEBD = ((node.PIOBlock.PinOutputEnables()>>EBDPinNumber)&1 == 1)
		row.NodeRows[i].TXEBC = ((node.PIOBlock.PinOutputEnables()>>EBCPinNumber)&1 == 1)
		row.NodeRows[i].RXEBD = ((node.PIOBlock.PinInputs()>>EBDPinNumber)&1 == 1)
		row.NodeRows[i].RXEBC = ((node.PIOBlock.PinInputs()>>EBCPinNumber)&1 == 1)
	}
	c.Rows[len(c.Rows)-1] = row
}

func (c *CSV) WriteToFile(filePath string) error {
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
	for _, label := range c.NodeLabels {
		for _, col := range nodeColumns {
			header = append(header, label+" "+col)
		}
	}
	w.Write(header)

	for _, row := range c.Rows {
		record := []string{strconv.Itoa(row.TickCount)}
		for _, n := range row.NodeRows {
			if n.TXDelays > 0 {
				n.TXInstruction = "[" + strconv.Itoa(n.TXDelays) + "]"
			}
			if n.RXDelays > 0 {
				n.RXInstruction = "[" + strconv.Itoa(n.RXDelays) + "]"
			}
			record = append(record,
				strconv.Itoa(n.TXDividerTicksRemaining),
				n.TXInstruction,
				strconv.Itoa(n.TXDelays),
				strconv.FormatBool(n.TXEBD),
				strconv.FormatBool(n.TXEBC),

				strconv.FormatBool(n.RXEBD),
				strconv.FormatBool(n.RXEBC),
				strconv.Itoa(n.RXDividerTicksRemaining),
				n.RXInstruction,
				strconv.Itoa(n.RXDelays),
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
