// Package reporting provides bounded report tables and CSV export helpers.
package reporting

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
)

const (
	// MaxRows is the maximum number of report rows returned or exported.
	MaxRows = 10000
	// MaxBytes is the maximum encoded CSV size returned or exported.
	MaxBytes = 10 << 20
)

var (
	ErrTooManyRows = errors.New("report exceeds row limit")
	ErrTooLarge    = errors.New("report exceeds size limit")
	ErrInvalid     = errors.New("invalid report table")
	ErrUnresolved  = errors.New("report sources unresolved")
)

// ColumnKind controls CSV escaping for a column.
type ColumnKind string

const (
	// Text and Identifier columns receive formula-prefix protection.
	Text       ColumnKind = "text"
	Identifier ColumnKind = "identifier"
	// Number and Date columns retain exact machine values and are never escaped.
	Number ColumnKind = "number"
	Date   ColumnKind = "date"
)

// Column describes one report column.
type Column struct {
	Key  string     `json:"key"`
	Kind ColumnKind `json:"kind"`
}

// Table is a complete, ordered set of authorized report rows.
type Table struct {
	Report      string     `json:"report"`
	Title       string     `json:"title"`
	Role        string     `json:"role"`
	Actor       string     `json:"actor,omitempty"`
	Scope       string     `json:"scope"`
	GeneratedAt string     `json:"generatedAt,omitempty"`
	Columns     []Column   `json:"columns"`
	Rows        [][]string `json:"rows"`
}

// Validate checks the table shape and bounds.
func (t Table) Validate() error {
	if strings.TrimSpace(t.Report) == "" || strings.TrimSpace(t.Title) == "" || len(t.Columns) == 0 {
		return ErrInvalid
	}
	if len(t.Rows) > MaxRows {
		return ErrTooManyRows
	}
	for _, column := range t.Columns {
		switch column.Kind {
		case Text, Identifier, Number, Date:
		default:
			return ErrInvalid
		}
		if strings.TrimSpace(column.Key) == "" {
			return ErrInvalid
		}
	}
	for _, row := range t.Rows {
		if len(row) != len(t.Columns) {
			return ErrInvalid
		}
	}
	return nil
}

// CSV encodes the table as UTF-8 CSV. It fails before returning bytes when
// the row or byte limit is exceeded, so callers never write a partial file.
func CSV(table Table) ([]byte, error) {
	if err := table.Validate(); err != nil {
		return nil, err
	}
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	header := make([]string, len(table.Columns))
	for index, column := range table.Columns {
		header[index] = column.Key
	}
	if err := writer.Write(header); err != nil {
		return nil, err
	}
	if buffer.Len() > MaxBytes {
		return nil, ErrTooLarge
	}
	for _, row := range table.Rows {
		encoded := make([]string, len(row))
		for index, value := range row {
			kind := table.Columns[index].Kind
			if kind == Number || kind == Date {
				encoded[index] = value
			} else {
				encoded[index] = EscapeFormula(value)
			}
		}
		if err := writer.Write(encoded); err != nil {
			return nil, err
		}
		if buffer.Len() > MaxBytes {
			return nil, ErrTooLarge
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	if buffer.Len() > MaxBytes {
		return nil, ErrTooLarge
	}
	return buffer.Bytes(), nil
}

// EscapeFormula prefixes user text that a spreadsheet could treat as a formula.
// Text beginning with =, +, -, @, tab, or carriage return is prefixed with an
// apostrophe, including text with leading spaces before one of those triggers.
func EscapeFormula(value string) string {
	trimmed := strings.TrimLeft(value, " \t")
	if trimmed == "" {
		return value
	}
	switch trimmed[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + value
	}
	return value
}

// NewTable builds a table with a shallow copy of columns and rows.
func NewTable(report, title, role, scope string, columns []Column, rows [][]string) (Table, error) {
	table := Table{
		Report:  report,
		Title:   title,
		Role:    role,
		Scope:   scope,
		Columns: append([]Column(nil), columns...),
		Rows:    rows,
	}
	if err := table.Validate(); err != nil {
		return Table{}, err
	}
	return table, nil
}

// AddRow appends a row while enforcing the row limit.
func (t *Table) AddRow(row ...string) error {
	if len(t.Rows) >= MaxRows {
		return ErrTooManyRows
	}
	if len(row) != len(t.Columns) {
		return ErrInvalid
	}
	t.Rows = append(t.Rows, append([]string(nil), row...))
	return nil
}

// MinorDecimal formats signed minor units with the configured decimal places.
func MinorDecimal(minor int64, decimals int) string {
	if decimals < 0 || decimals > 18 {
		return fmt.Sprintf("%d", minor)
	}
	bigValue := big.NewInt(minor)
	return BigMinorDecimal(bigValue, decimals)
}

// BigMinorDecimal formats arbitrary-size signed minor units exactly.
func BigMinorDecimal(minor *big.Int, decimals int) string {
	if minor == nil {
		return ""
	}
	if decimals < 0 || decimals > 18 {
		return minor.String()
	}
	negative := minor.Sign() < 0
	digits := new(big.Int).Abs(new(big.Int).Set(minor)).String()
	if decimals == 0 {
		if negative {
			return "-" + digits
		}
		return digits
	}
	if len(digits) <= decimals {
		digits = strings.Repeat("0", decimals-len(digits)+1) + digits
	}
	whole := digits[:len(digits)-decimals]
	fraction := digits[len(digits)-decimals:]
	if negative {
		return "-" + whole + "." + fraction
	}
	return whole + "." + fraction
}

// SortRows sorts rows by the selected column indexes and direction signs.
// Each index is compared as a decimal integer when numeric is true.
func SortRows(rows [][]string, keys []int, numeric []bool, descending []bool) {
	sort.SliceStable(rows, func(i, j int) bool {
		for keyIndex, column := range keys {
			if column < 0 || column >= len(rows[i]) || column >= len(rows[j]) {
				continue
			}
			left, right := rows[i][column], rows[j][column]
			comparison := 0
			if keyIndex < len(numeric) && numeric[keyIndex] {
				comparison = compareDecimal(left, right)
			} else {
				comparison = strings.Compare(left, right)
			}
			if comparison == 0 {
				continue
			}
			if keyIndex < len(descending) && descending[keyIndex] {
				return comparison > 0
			}
			return comparison < 0
		}
		return false
	})
}

func compareDecimal(left, right string) int {
	leftValue, leftOK := new(big.Rat).SetString(left)
	rightValue, rightOK := new(big.Rat).SetString(right)
	if leftOK && rightOK {
		return leftValue.Cmp(rightValue)
	}
	return strings.Compare(left, right)
}
