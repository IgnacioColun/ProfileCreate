package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSequenceIncrementAndHardwareIdempotency(t *testing.T) {
	dir := t.TempDir()
	st, err := LoadStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Peek must not advance counter
	h1Peek, key, num, reused, err := st.ResolveSequence("NOT-{SEQ:5}", "AA11BB22CC33", "SER001", false)
	if err != nil || reused || num != 1 || key != "NOT-" || h1Peek != "NOT-00001" {
		t.Fatalf("unexpected peek: host=%q key=%q num=%d reused=%v err=%v", h1Peek, key, num, reused, err)
	}
	if st.NextNumber("NOT-") != 1 {
		t.Fatalf("peek mutated counter")
	}

	// Commit advances counter to 2
	h1, key, num, _, err := st.ResolveSequence("NOT-{SEQ:5}", "AA11BB22CC33", "SER001", true)
	if err != nil || h1 != "NOT-00001" || num != 1 {
		t.Fatalf("unexpected commit: %q (%v)", h1, err)
	}
	if err := st.RecordDeployment(dir, MachineRecord{
		ProfileName: "Notebooks",
		Serial:      "SER001",
		MAC:         "AA11BB22CC33",
		OldHost:     "WIN-ABC",
		NewHost:     h1,
		PrefixKey:   key,
		Status:      "OK",
	}); err != nil {
		t.Fatal(err)
	}

	// Re-running on same machine reuses NOT-00001 without advancing counter
	stReloaded, err := LoadStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	h1Again, _, _, reusedAgain, err := stReloaded.ResolveSequence("NOT-{SEQ:5}", "AA11BB22CC33", "SER001", false)
	if err != nil || !reusedAgain || h1Again != "NOT-00001" {
		t.Fatalf("expected hardware reuse NOT-00001, got %q (reused=%v, err=%v)", h1Again, reusedAgain, err)
	}

	// Different machine gets NOT-00002
	h2, _, num2, reused2, err := stReloaded.ResolveSequence("NOT-{SEQ:5}", "DDEEFF001122", "SER002", true)
	if err != nil || reused2 || num2 != 2 || h2 != "NOT-00002" {
		t.Fatalf("expected NOT-00002 for new hardware, got %q (num=%d, err=%v)", h2, num2, err)
	}

	// Inventory CSV created cleanly with UTF-8 BOM + row
	csvBytes, err := os.ReadFile(filepath.Join(dir, "logs", "inventario_equipos.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(csvBytes), "NOT-00001") {
		t.Fatalf("expected NOT-00001 in CSV, got %s", string(csvBytes))
	}
}

func TestSetNextNumberManualOverride(t *testing.T) {
	dir := t.TempDir()
	st, _ := LoadStore(dir)
	if err := st.SetNextNumber("PC-", 25); err != nil {
		t.Fatal(err)
	}
	h, _, _, _, err := st.ResolveSequence("PC-{SEQ:5}", "112233445566", "SER99", false)
	if err != nil || h != "PC-00025" {
		t.Fatalf("expected PC-00025, got %q (%v)", h, err)
	}
}
