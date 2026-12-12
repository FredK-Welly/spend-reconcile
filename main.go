// Command spend-reconcile is a read-only cloud and SaaS spend
// reconciliation CLI. It reads exported billing CSV files locally and
// flags anomalies such as duplicate charges, unit-price increases and
// idle seats. It never connects to a cloud account, never asks for
// credentials and makes no network calls.
package main

import (
	"fmt"
	"os"
)

const usage = `spend-reconcile — read-only cloud & SaaS spend reconciliation

Usage:
  spend-reconcile check <billing.csv>   Flag anomalies in a billing export
  spend-reconcile mask  <billing.csv>   Print a masked copy of a CSV

The check command expects a CSV with a header row:
  date,provider,service,description,quantity,active_quantity,unit_price,amount

Lines starting with # are treated as comments. Everything runs locally;
no accounts, no credentials, no network.
`

func main() {
	if len(os.Args) != 3 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	cmd, path := os.Args[1], os.Args[2]
	var err error
	switch cmd {
	case "check":
		err = runCheck(path, os.Stdout)
	case "mask":
		err = runMask(path, os.Stdout)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
