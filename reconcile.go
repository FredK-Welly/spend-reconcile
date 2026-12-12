package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
)

// Row is one line item from a cloud or SaaS billing export.
type Row struct {
	Date           string
	Provider       string
	Service        string
	Description    string
	Quantity       float64
	ActiveQuantity float64
	UnitPrice      float64
	Amount         float64
}

// Anomaly is a flagged line item with the dollar impact of the finding.
type Anomaly struct {
	Kind   string
	Detail string
	Impact float64
}

// Report summarises a reconciliation run.
type Report struct {
	Rows         int
	Total        float64
	Anomalies    []Anomaly
	AnomalyTotal float64
}

func parseRows(r io.Reader) ([]Row, error) {
	cr := csv.NewReader(r)
	cr.Comment = '#'
	cr.TrimLeadingSpace = true
	records, err := cr.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(records) < 1 {
		return nil, fmt.Errorf("empty CSV: header row missing")
	}
	col := map[string]int{}
	for i, name := range records[0] {
		col[strings.ToLower(strings.TrimSpace(name))] = i
	}
	for _, required := range []string{"date", "provider", "service", "quantity", "unit_price", "amount"} {
		if _, ok := col[required]; !ok {
			return nil, fmt.Errorf("missing required column %q", required)
		}
	}
	get := func(rec []string, name string) string {
		i, ok := col[name]
		if !ok || i >= len(rec) {
			return ""
		}
		return strings.TrimSpace(rec[i])
	}
	num := func(rec []string, name string) (float64, error) {
		s := strings.ReplaceAll(get(rec, name), ",", "")
		s = strings.TrimPrefix(s, "$")
		if s == "" {
			return 0, fmt.Errorf("empty %s value", name)
		}
		return strconv.ParseFloat(s, 64)
	}
	var rows []Row
	for ln, rec := range records[1:] {
		if len(rec) == 0 || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "") {
			continue
		}
		row := Row{
			Date:        get(rec, "date"),
			Provider:    get(rec, "provider"),
			Service:     get(rec, "service"),
			Description: get(rec, "description"),
		}
		var err error
		if row.Quantity, err = num(rec, "quantity"); err != nil {
			return nil, fmt.Errorf("line %d: %w", ln+2, err)
		}
		if row.UnitPrice, err = num(rec, "unit_price"); err != nil {
			return nil, fmt.Errorf("line %d: %w", ln+2, err)
		}
		if row.Amount, err = num(rec, "amount"); err != nil {
			return nil, fmt.Errorf("line %d: %w", ln+2, err)
		}
		row.ActiveQuantity = row.Quantity
		if _, ok := col["active_quantity"]; ok && get(rec, "active_quantity") != "" {
			if row.ActiveQuantity, err = num(rec, "active_quantity"); err != nil {
				return nil, fmt.Errorf("line %d: %w", ln+2, err)
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// Reconcile flags duplicate charges, unit-price increases, idle seats
// and amount mismatches in a set of billing rows.
func Reconcile(rows []Row) Report {
	rep := Report{Rows: len(rows)}
	for _, r := range rows {
		rep.Total += r.Amount
	}

	// Duplicate charges: identical line items billed more than once.
	type dupKey struct {
		date, provider, service, description string
		quantity, unitPrice, amount          float64
	}
	seen := map[dupKey]int{}
	for _, r := range rows {
		k := dupKey{r.Date, r.Provider, r.Service, r.Description, r.Quantity, r.UnitPrice, r.Amount}
		seen[k]++
		if seen[k] > 1 {
			rep.Anomalies = append(rep.Anomalies, Anomaly{
				Kind:   "duplicate",
				Detail: fmt.Sprintf("%s %s %s — identical charge appears %d times", r.Date, r.Provider, r.Service, seen[k]),
				Impact: r.Amount,
			})
		}
	}

	// Unit-price increases: same provider and service, later date,
	// higher unit price than the previous occurrence.
	byService := map[string][]Row{}
	for _, r := range rows {
		key := r.Provider + "|" + r.Service
		byService[key] = append(byService[key], r)
	}
	for _, group := range byService {
		sort.Slice(group, func(i, j int) bool { return group[i].Date < group[j].Date })
		for i := 1; i < len(group); i++ {
			prev, cur := group[i-1], group[i]
			if cur.UnitPrice > prev.UnitPrice {
				rep.Anomalies = append(rep.Anomalies, Anomaly{
					Kind: "price-increase",
					Detail: fmt.Sprintf("%s %s — unit price %s -> %s on %s",
						cur.Provider, cur.Service, money(prev.UnitPrice), money(cur.UnitPrice), cur.Date),
					Impact: (cur.UnitPrice - prev.UnitPrice) * cur.Quantity,
				})
			}
		}
	}

	// Idle seats and amount mismatches.
	for _, r := range rows {
		if r.ActiveQuantity < r.Quantity {
			idle := r.Quantity - r.ActiveQuantity
			rep.Anomalies = append(rep.Anomalies, Anomaly{
				Kind: "idle-seats",
				Detail: fmt.Sprintf("%s %s %s — %s of %s seats inactive",
					r.Date, r.Provider, r.Service, trimNum(idle), trimNum(r.Quantity)),
				Impact: idle * r.UnitPrice,
			})
		}
		expected := r.Quantity * r.UnitPrice
		if math.Abs(r.Amount-expected) > 0.01 {
			rep.Anomalies = append(rep.Anomalies, Anomaly{
				Kind: "amount-mismatch",
				Detail: fmt.Sprintf("%s %s %s — billed %s, quantity x unit price is %s",
					r.Date, r.Provider, r.Service, money(r.Amount), money(expected)),
				Impact: math.Abs(r.Amount - expected),
			})
		}
	}

	sort.Slice(rep.Anomalies, func(i, j int) bool {
		if rep.Anomalies[i].Kind != rep.Anomalies[j].Kind {
			return rep.Anomalies[i].Kind < rep.Anomalies[j].Kind
		}
		return rep.Anomalies[i].Detail < rep.Anomalies[j].Detail
	})
	for _, a := range rep.Anomalies {
		rep.AnomalyTotal += a.Impact
	}
	return rep
}

func money(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	intPart, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	out := "$" + b.String() + "." + frac
	if neg {
		return "-" + out
	}
	return out
}

func trimNum(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func runCheck(path string, w io.Writer) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	rows, err := parseRows(f)
	if err != nil {
		return err
	}
	rep := Reconcile(rows)
	fmt.Fprintf(w, "Rows: %d\n", rep.Rows)
	fmt.Fprintf(w, "Total spend: %s\n\n", money(rep.Total))
	if len(rep.Anomalies) == 0 {
		fmt.Fprintln(w, "No anomalies found.")
		return nil
	}
	fmt.Fprintf(w, "Anomalies found: %d (+%s)\n", len(rep.Anomalies), money(rep.AnomalyTotal))
	for _, a := range rep.Anomalies {
		fmt.Fprintf(w, "  [%s] %s (+%s)\n", a.Kind, a.Detail, money(a.Impact))
	}
	return nil
}
