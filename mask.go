package main

import (
	"encoding/csv"
	"io"
	"os"
	"regexp"
	"strings"
)

var (
	emailRe  = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	digitsRe = regexp.MustCompile(`\d{6,}`)
)

// sensitiveColumn reports whether a header names a field that should be
// masked wholesale, such as an account id, email or owner name. Matching
// is token based so ordinary columns like "provider" stay untouched.
func sensitiveColumn(header string) bool {
	tokens := strings.FieldsFunc(strings.ToLower(header), func(r rune) bool {
		return r < 'a' || r > 'z'
	})
	for _, token := range tokens {
		switch token {
		case "account", "email", "name", "owner", "user", "id":
			return true
		}
	}
	return false
}

func maskCell(value string) string {
	value = emailRe.ReplaceAllString(value, "***@***")
	value = digitsRe.ReplaceAllString(value, "******")
	return value
}

func maskValue(value string) string {
	if value == "" {
		return value
	}
	runes := []rune(value)
	if len(runes) == 1 {
		return "*"
	}
	return string(runes[0]) + "***"
}

// runMask prints a masked copy of a CSV so a billing export can be
// shared for review without exposing account ids, emails or names.
// Masking happens locally; the original file is never modified.
func runMask(path string, w io.Writer) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	cr := csv.NewReader(f)
	cr.Comment = '#'
	cr.TrimLeadingSpace = true
	records, err := cr.ReadAll()
	if err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	for i, rec := range records {
		out := make([]string, len(rec))
		for j, cell := range rec {
			switch {
			case i == 0:
				out[j] = cell
			case j < len(records[0]) && sensitiveColumn(records[0][j]):
				out[j] = maskValue(cell)
			default:
				out[j] = maskCell(cell)
			}
		}
		if err := cw.Write(out); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
