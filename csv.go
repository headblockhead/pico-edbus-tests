package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"strings"
	"testing"
)

func retestWithCSVIfFailed(t *testing.T, f func(t *testing.T, withCSV bool)) {
	f(t, false)
	if t.Failed() {
		t.Logf("csv: test failed, re-running with csv output")
		f(t, true)
	}
}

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
	nameWithoutSlashes := strings.ReplaceAll(t.Name(), "/", "-")
	fileWriter, err := os.CreateTemp(os.TempDir(), fmt.Sprintf("%s-*.csv", nameWithoutSlashes))
	if err != nil {
		t.Fatalf("failed to create csv file: %v", err)
	}
	t.Logf("csv: writing to %s", fileWriter.Name())

	w := csv.NewWriter(fileWriter)
	header := []string{}
	header = append(header, "TickCount")
	for _, node := range setup.nodes {
		prefix := node.r.Label()
		header = append(header, fmt.Sprintf("%s-TXInstruction", prefix))
		header = append(header, fmt.Sprintf("%s-TXDelays", prefix))
		header = append(header, fmt.Sprintf("%s-TXEBD", prefix))
		header = append(header, fmt.Sprintf("%s-TXEBC", prefix))

		header = append(header, fmt.Sprintf("%s-RXInstruction", prefix))
		header = append(header, fmt.Sprintf("%s-RXDelays", prefix))
		header = append(header, fmt.Sprintf("%s-RXEBD", prefix))
		header = append(header, fmt.Sprintf("%s-RXEBC", prefix))
	}
	header = append(header, "EBDShared")
	header = append(header, "EBCShared")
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
	})
	return w
}

type csvNodeRow struct {
	Prefix string

	TXInstruction string
	TXDelays      uint
	TXEBD         bool
	TXEBC         bool

	RXInstruction string
	RXDelays      uint
	RXEBD         bool
	RXEBC         bool
}

type csvRow struct {
	TickCount uint64

	nodes []csvNodeRow

	EBDShared bool
	EBCShared bool
}

func beginTestCSVRow(setup edbusSetup) (row csvRow) {
	row.TickCount = setup.sim.TickCount()
	for _, node := range setup.nodes {
		nodeRow := csvNodeRow{}

		nodeRow.Prefix = node.r.Label()

		txProgramCounter := node.smTX.ProgramCounter()
		nodeRow.TXInstruction = txProgramStrings[txProgramCounter-node.txProgramOffset]
		nodeRow.TXDelays = node.smTX.DelaysRemaining()
		if nodeRow.TXDelays > 0 {
			nodeRow.TXInstruction = fmt.Sprintf("[%d]", nodeRow.TXDelays)
		}
		if node.smTX.Stalled() {
			nodeRow.TXInstruction = ""
		}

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

	row.EBDShared = setup.ebd.LogicLevel()
	row.EBCShared = setup.ebc.LogicLevel()
}

func writeTestCSVRow(t *testing.T, w *csv.Writer, row csvRow) {
	record := []string{}
	record = append(record, fmt.Sprintf("%d", row.TickCount))
	for _, nodeRow := range row.nodes {
		record = append(record, nodeRow.TXInstruction)
		record = append(record, fmt.Sprintf("%d", nodeRow.TXDelays))
		record = append(record, fmt.Sprintf("%t", nodeRow.TXEBD))
		record = append(record, fmt.Sprintf("%t", nodeRow.TXEBC))

		record = append(record, nodeRow.RXInstruction)
		record = append(record, fmt.Sprintf("%d", nodeRow.RXDelays))
		record = append(record, fmt.Sprintf("%t", nodeRow.RXEBD))
		record = append(record, fmt.Sprintf("%t", nodeRow.RXEBC))
	}
	record = append(record, fmt.Sprintf("%t", row.EBDShared))
	record = append(record, fmt.Sprintf("%t", row.EBCShared))

	err := w.Write(record)
	if err != nil {
		t.Fatalf("failed to write csv row: %v", err)
	}
}
