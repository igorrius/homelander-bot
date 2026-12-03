package domain

import (
	"encoding/csv"
	"io"
)

// NewCSV starts a CSV file for a spreadsheet in lang: UTF-8 with a BOM (so
// Excel reads Cyrillic), CRLF line ends, and ";" in Ukrainian, where Excel
// expects it because the decimal separator is a comma. Flush the writer when
// done.
func NewCSV(w io.Writer, lang string) (*csv.Writer, error) {
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return nil, err
	}
	cw := csv.NewWriter(w)
	cw.UseCRLF = true
	if lang == "uk" {
		cw.Comma = ';'
	}
	return cw, nil
}

// WriteReportCSV writes a report's per-flat table at its level: a header row of
// the columns, then the rows; amounts without grouping and with the language's
// decimal separator, every cell guarded against being read as a formula. A
// report without a table writes the header only (an empty file with a BOM).
func WriteReportCSV(w io.Writer, r Report) error {
	lang := csvLang(r.Lang)
	cw, err := NewCSV(w, lang)
	if err != nil {
		return err
	}
	if r.Table != nil {
		head := make([]string, len(r.Table.Columns))
		for i, c := range r.Table.Columns {
			head[i] = cell(c.Title)
		}
		if err := cw.Write(head); err != nil {
			return err
		}
		for _, row := range r.Table.Rows {
			out := make([]string, len(row))
			for i, c := range row {
				if c.Amount != nil {
					out[i] = csvAmount(lang, *c.Amount)
				} else {
					out[i] = cell(c.Text)
				}
			}
			if err := cw.Write(out); err != nil {
				return err
			}
		}
	}
	cw.Flush()
	return cw.Error()
}
