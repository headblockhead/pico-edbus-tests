package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
)

type CSV struct {
	Rows       []CSVRow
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

func NewCSV(edbus *EDBUS, prepareRows uint) *CSV {
	c := &CSV{}
	for _, node := range edbus.Nodes {
		c.NodeLabels = append(c.NodeLabels, node.RP2040.Label())
	}
	c.Rows = make([]CSVRow, 0, prepareRows)
	for _, row := range c.Rows {
		row.NodeRows = make([]CSVNodeRow, 0, len(edbus.Nodes))
	}
	return c
}

func (c *CSV) BeginRow(edbus *EDBUS) {
	row := CSVRow{}
	row.TickCount = int(edbus.Simulation.TickCount())

	for _, node := range edbus.Nodes {
		nodeRow := CSVNodeRow{}

		nodeRow.Prefix = node.RP2040.Label()

		nodeRow.TXDividerTicksRemaining = int(node.StateMachineTX.ClockDividerTicksRemaining())
		txProgramCounter := node.StateMachineTX.ProgramCounter()
		nodeRow.TXInstruction = edbus.ProgramTXStrings[txProgramCounter-node.ProgramTXOffset]
		nodeRow.TXDelays = int(node.StateMachineTX.DelaysRemaining())
		if nodeRow.TXDelays > 0 {
			nodeRow.TXInstruction = "[" + strconv.Itoa(nodeRow.TXDelays) + "]"
		}
		if node.StateMachineTX.Stalled() {
			nodeRow.TXInstruction = ""
		}

		nodeRow.RXDividerTicksRemaining = int(node.StateMachineRX.ClockDividerTicksRemaining())
		rxProgramCounter := node.StateMachineRX.ProgramCounter()
		nodeRow.RXInstruction = edbus.ProgramRXStrings[rxProgramCounter-node.ProgramRXOffset]
		nodeRow.RXDelays = int(node.StateMachineRX.DelaysRemaining())
		if nodeRow.RXDelays > 0 {
			nodeRow.RXInstruction = "[" + strconv.Itoa(nodeRow.RXDelays) + "]"
		}
		if node.StateMachineRX.Stalled() {
			nodeRow.RXInstruction = ""
		}

		row.NodeRows = append(row.NodeRows, nodeRow)
	}

	c.Rows = append(c.Rows, row)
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
