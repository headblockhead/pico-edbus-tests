package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func tickAndWriteCSV(t *testing.T, setup edbusSetup, w *csv.Writer) {
	row := beginTestCSVRow(setup)
	err := setup.sim.Tick()
	if err != nil {
		t.Fatalf("error whilst ticking simulation: %v", err)
	}
	endTestCSVRow(setup, &row)
	writeTestCSVRow(t, w, row)
}

func createTestCSV(t *testing.T, setup edbusSetup) *csv.Writer {
	tracePath := filepath.Join(t.TempDir(), "trace.csv")
	fileWriter, err := os.Create(tracePath)
	if err != nil {
		t.Fatalf("failed to create csv file: %v", err)
	}

	w := csv.NewWriter(fileWriter)
	header := []string{}
	header = append(header, "TickCount")
	for _, node := range setup.nodes {
		prefix := node.r.Label()
		header = append(header, fmt.Sprintf("%s TX Divider", prefix))
		header = append(header, fmt.Sprintf("%s TX Instruction", prefix))
		header = append(header, fmt.Sprintf("%s TX Delays", prefix))
		header = append(header, fmt.Sprintf("%s TX EBD", prefix))
		header = append(header, fmt.Sprintf("%s TX EBC", prefix))

		header = append(header, fmt.Sprintf("%s RX EBD", prefix))
		header = append(header, fmt.Sprintf("%s RX EBC", prefix))
		header = append(header, fmt.Sprintf("%s RX Divider", prefix))
		header = append(header, fmt.Sprintf("%s RX Instruction", prefix))
		header = append(header, fmt.Sprintf("%s RX Delays", prefix))
	}
	err = w.Write(header)
	if err != nil {
		t.Fatalf("failed to write csv header: %v", err)
	}

	t.Cleanup(func() {
		w.Flush()
		err = fileWriter.Close()
		if err != nil {
			t.Fatalf("failed to close csv file: %v", err)
		}
		if t.Failed() {
			artefactPath := filepath.Join(t.ArtifactDir(), "trace.csv")
			os.Rename(tracePath, artefactPath)
		}
	})
	return w
}

type csvNodeRow struct {
	Prefix string

	TXDividerTicksRemaining uint32
	TXInstruction           string
	TXDelays                uint
	TXEBD                   bool
	TXEBC                   bool

	RXEBD                   bool
	RXEBC                   bool
	RXDividerTicksRemaining uint32
	RXInstruction           string
	RXDelays                uint
}

type csvRow struct {
	TickCount uint64

	nodes []csvNodeRow
}

func beginTestCSVRow(setup edbusSetup) (row csvRow) {
	row.TickCount = setup.sim.TickCount()
	for _, node := range setup.nodes {
		nodeRow := csvNodeRow{}

		nodeRow.Prefix = node.r.Label()

		nodeRow.TXDividerTicksRemaining = node.smTX.ClockDividerTicksRemaining()
		txProgramCounter := node.smTX.ProgramCounter()
		nodeRow.TXInstruction = txProgramStrings[txProgramCounter-node.txProgramOffset]
		nodeRow.TXDelays = node.smTX.DelaysRemaining()
		if nodeRow.TXDelays > 0 {
			nodeRow.TXInstruction = fmt.Sprintf("[%d]", nodeRow.TXDelays)
		}
		if node.smTX.Stalled() {
			nodeRow.TXInstruction = ""
		}

		nodeRow.RXDividerTicksRemaining = node.smRX.ClockDividerTicksRemaining()
		rxProgramCounter := node.smRX.ProgramCounter()
		nodeRow.RXInstruction = rxProgramStrings[rxProgramCounter-node.rxProgramOffset]
		nodeRow.RXDelays = node.smRX.DelaysRemaining()
		if nodeRow.RXDelays > 0 {
			nodeRow.RXInstruction = fmt.Sprintf("[%d]", nodeRow.RXDelays)
		}
		if node.smRX.Stalled() {
			nodeRow.RXInstruction = ""
		}

		row.nodes = append(row.nodes, nodeRow)
	}
	return row
}

func endTestCSVRow(setup edbusSetup, row *csvRow) {
	for i := range row.nodes {
		node := setup.nodes[i]

		row.nodes[i].TXEBD = ((node.pio.PinOutputEnables()>>ebdPinNum)&1 == 1)
		row.nodes[i].TXEBC = ((node.pio.PinOutputEnables()>>ebcPinNum)&1 == 1)
		row.nodes[i].RXEBD = ((node.pio.PinInputs()>>ebdPinNum)&1 == 1)
		row.nodes[i].RXEBC = ((node.pio.PinInputs()>>ebcPinNum)&1 == 1)
	}
}

func writeTestCSVRow(t *testing.T, w *csv.Writer, row csvRow) {
	record := []string{}
	record = append(record, fmt.Sprintf("%d", row.TickCount))
	for _, nodeRow := range row.nodes {
		record = append(record, fmt.Sprintf("%d", nodeRow.TXDividerTicksRemaining))
		record = append(record, nodeRow.TXInstruction)
		record = append(record, fmt.Sprintf("%d", nodeRow.TXDelays))
		record = append(record, fmt.Sprintf("%t", nodeRow.TXEBD))
		record = append(record, fmt.Sprintf("%t", nodeRow.TXEBC))

		record = append(record, fmt.Sprintf("%t", nodeRow.RXEBD))
		record = append(record, fmt.Sprintf("%t", nodeRow.RXEBC))
		record = append(record, fmt.Sprintf("%d", nodeRow.RXDividerTicksRemaining))
		record = append(record, nodeRow.RXInstruction)
		record = append(record, fmt.Sprintf("%d", nodeRow.RXDelays))
	}

	err := w.Write(record)
	if err != nil {
		t.Fatalf("failed to write csv row: %v", err)
	}
}
