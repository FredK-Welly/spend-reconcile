package main

import (
	"bytes"
	"math"
	"os"
	"strings"
	"testing"
)

func TestSampleDataTotals(t *testing.T) {
	f, err := os.Open("examples/sample-cloud-spend.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := parseRows(f)
	if err != nil {
		t.Fatal(err)
	}
	rep := Reconcile(rows)
	if math.Abs(rep.Total-12480) > 0.001 {
		t.Errorf("total = %.2f, want 12480.00", rep.Total)
	}
	if math.Abs(rep.AnomalyTotal-480) > 0.001 {
		t.Errorf("anomaly total = %.2f, want 480.00", rep.AnomalyTotal)
	}
	if len(rep.Anomalies) != 3 {
		t.Errorf("anomalies = %d, want 3: %+v", len(rep.Anomalies), rep.Anomalies)
	}
}

func TestDuplicateDetection(t *testing.T) {
	rows := []Row{
		{Date: "2026-11-01", Provider: "AWS", Service: "S3", Quantity: 1, ActiveQuantity: 1, UnitPrice: 50, Amount: 50},
		{Date: "2026-11-01", Provider: "AWS", Service: "S3", Quantity: 1, ActiveQuantity: 1, UnitPrice: 50, Amount: 50},
		{Date: "2026-11-01", Provider: "GCP", Service: "Storage", Quantity: 1, ActiveQuantity: 1, UnitPrice: 50, Amount: 50},
	}
	rep := Reconcile(rows)
	if len(rep.Anomalies) != 1 || rep.Anomalies[0].Kind != "duplicate" {
		t.Fatalf("anomalies = %+v, want one duplicate", rep.Anomalies)
	}
	if rep.AnomalyTotal != 50 {
		t.Errorf("anomaly total = %.2f, want 50.00", rep.AnomalyTotal)
	}
}

func TestPriceIncreaseAndIdleSeats(t *testing.T) {
	rows := []Row{
		{Date: "2026-10-01", Provider: "SaaS", Service: "Seats", Quantity: 10, ActiveQuantity: 10, UnitPrice: 10, Amount: 100},
		{Date: "2026-11-01", Provider: "SaaS", Service: "Seats", Quantity: 10, ActiveQuantity: 8, UnitPrice: 12, Amount: 120},
	}
	rep := Reconcile(rows)
	// Price increase: (12-10)*10 = 20. Idle seats: 2*12 = 24.
	if math.Abs(rep.AnomalyTotal-44) > 0.001 {
		t.Errorf("anomaly total = %.2f, want 44.00 (%+v)", rep.AnomalyTotal, rep.Anomalies)
	}
}

func TestMask(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/in.csv"
	content := "account_id,owner_email,service,amount\n123456789012,admin@acme.example,EC2,100.00\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := runMask(path, &buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, leaked := range []string{"123456789012", "admin@acme.example"} {
		if strings.Contains(out, leaked) {
			t.Errorf("masked output leaks %q:\n%s", leaked, out)
		}
	}
	if !strings.Contains(out, "EC2") || !strings.Contains(out, "100.00") {
		t.Errorf("masked output lost safe fields:\n%s", out)
	}
}
