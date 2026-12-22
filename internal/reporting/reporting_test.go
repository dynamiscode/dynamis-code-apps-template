package reporting

import (
	"bytes"
	"encoding/csv"
	"errors"
	"strings"
	"testing"
)

func TestCSVEscapesFormulaTextAndPreservesExactValues(t *testing.T) {
	columns := []Column{
		{Key: "name", Kind: Text},
		{Key: "amount", Kind: Number},
		{Key: "date", Kind: Date},
		{Key: "id", Kind: Identifier},
	}
	rows := [][]string{
		{"=SUM(A1:A2)", "-12.30", "2024-01-31", "+cmd"},
		{"+cmd", "100", "2024-02-01", "@handle"},
		{"-1+1", "0.00", "2024-02-02", "abc"},
		{" safe", "-5", "2024-02-03", "def"},
	}
	table, err := NewTable("payments", "Payments", "owner", "scope", columns, rows)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := CSV(table)
	if err != nil {
		t.Fatal(err)
	}
	records, err := csv.NewReader(bytes.NewReader(encoded)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 5 || strings.Join(records[0], ",") != "name,amount,date,id" {
		t.Fatalf("CSV header or rows: %q", encoded)
	}
	wants := [][]string{
		{"'=SUM(A1:A2)", "-12.30", "2024-01-31", "'+cmd"},
		{"'+cmd", "100", "2024-02-01", "'@handle"},
		{"'-1+1", "0.00", "2024-02-02", "abc"},
		{" safe", "-5", "2024-02-03", "def"},
	}
	for index, want := range wants {
		got := records[index+1]
		for column := range want {
			if got[column] != want[column] {
				t.Fatalf("row %d column %d = %q, want %q", index+1, column, got[column], want[column])
			}
		}
	}
}

func TestEscapeFormulaLeadingWhitespaceAndControls(t *testing.T) {
	cases := []struct{ input, want string }{
		{"\tplain", "'\tplain"},
		{" \tplain", "' \tplain"},
		{"  =SUM(A1)", "'  =SUM(A1)"},
		{" \t=1", "' \t=1"},
		{"\rplain", "'\rplain"},
		{" \rplain", "' \rplain"},
		{"\t", "'\t"},
		{" safe", " safe"},
		{"   ", "   "},
	}
	for _, tc := range cases {
		if got := EscapeFormula(tc.input); got != tc.want {
			t.Fatalf("EscapeFormula(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestCSVEnforcesRowAndByteLimitsWithoutPartialOutput(t *testing.T) {
	columns := []Column{{Key: "value", Kind: Text}}
	rows := make([][]string, MaxRows+1)
	for index := range rows {
		rows[index] = []string{"x"}
	}
	table := Table{Report: "test", Title: "Test", Columns: columns, Rows: rows}
	if _, err := CSV(table); !errors.Is(err, ErrTooManyRows) {
		t.Fatalf("row limit error = %v", err)
	}
	large := Table{Report: "test", Title: "Test", Columns: columns, Rows: [][]string{{strings.Repeat("x", MaxBytes)}}}
	if encoded, err := CSV(large); !errors.Is(err, ErrTooLarge) || encoded != nil {
		t.Fatalf("byte limit = %d bytes, %v", len(encoded), err)
	}
}

func TestMinorDecimalAndSortRows(t *testing.T) {
	for _, tc := range []struct {
		minor    int64
		decimals int
		want     string
	}{
		{12345, 2, "123.45"},
		{-5, 2, "-0.05"},
		{7, 0, "7"},
		{0, 3, "0.000"},
	} {
		if got := MinorDecimal(tc.minor, tc.decimals); got != tc.want {
			t.Fatalf("MinorDecimal(%d,%d)=%q want %q", tc.minor, tc.decimals, got, tc.want)
		}
	}
	rows := [][]string{{"b", "-1.00"}, {"a", "10.00"}, {"a", "2.00"}}
	SortRows(rows, []int{0, 1}, []bool{false, true}, []bool{false, true})
	if rows[0][0] != "a" || rows[0][1] != "10.00" || rows[1][1] != "2.00" || rows[2][0] != "b" {
		t.Fatalf("sorted rows = %v", rows)
	}
}
