package report

import (
	"math"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Table rows in millimetres.
const (
	rowH     = 6.2
	tableHdH = 9.0
	tablePt  = 8.0
)

// tableWidths shares w between the columns: a wide column takes two shares.
func tableWidths(cols []domain.Column, w float64) []float64 {
	shares := 0.0
	for _, c := range cols {
		shares += 1 + b2f(c.Wide)
	}
	out := make([]float64, len(cols))
	for i, c := range cols {
		out[i] = w * (1 + b2f(c.Wide)) / shares
	}
	return out
}

// tablePages draws the per-flat table from a new page on, the header row
// repeated on every page.
func (d *doc) tablePages(f *flow, t domain.Table) error {
	title := t.Title
	if title == "" {
		title = d.t("report.table", nil)
	}
	widths := tableWidths(t.Columns, contentW)
	f.newPage()
	y := sectionTitle(f.cur, margin, f.y, contentW, title)
	y = d.tableHead(f.cur, y, t.Columns, widths)
	for i, row := range t.Rows {
		if y+rowH > contentEnd {
			if err := d.check(); err != nil {
				return err
			}
			f.newPage()
			y = sectionTitle(f.cur, margin, f.y, contentW, d.continued(title))
			y = d.tableHead(f.cur, y, t.Columns, widths)
		}
		if i%2 == 1 {
			f.cur.rect(margin, y, contentW, rowH, 0, colZebra)
		}
		d.tableRow(f.cur, y, t.Columns, widths, row)
		y += rowH
	}
	f.cur.hline(margin, y, contentW, 0.3, colLine)
	f.y = y + blockGap
	return nil
}

// tableHead draws the header row; titles wrap to two lines.
func (d *doc) tableHead(s *sheet, y float64, cols []domain.Column, widths []float64) float64 {
	s.rect(margin, y, contentW, tableHdH, 0, hex("#f1f3f5"))
	fh := s.face(tablePt-0.5, true, colMuted)
	x := margin
	for i, c := range cols {
		lines := wrap(fh, c.Title, widths[i]-3, 2)
		ly := y + tableHdH/2 - float64(len(lines)-1)*1.7
		for _, l := range lines {
			if c.Numeric {
				s.textMid(x+widths[i]-1.5, ly, fh, l, alignRight, 0)
			} else {
				s.textMid(x+1.5, ly, fh, l, alignLeft, 0)
			}
			ly += 3.4
		}
		x += widths[i]
	}
	return y + tableHdH
}

// tableRow draws one row of cells.
func (d *doc) tableRow(s *sheet, y float64, cols []domain.Column, widths []float64, row []domain.TableCell) {
	x := margin
	mid := y + rowH/2
	f := s.face(tablePt, false, colInk)
	for i := range cols {
		if i >= len(row) {
			break
		}
		c := row[i]
		w := widths[i] - 3
		text := c.Text
		if c.Amount != nil {
			text = d.amount(*c.Amount)
		}
		tx := x + 1.5
		if c.Tone != "" {
			s.rect(tx, mid-1.4, 2.8, 2.8, 0.7, toneOf(c.Tone).fill)
			tx += 4.2
			w -= 4.2
		}
		if cols[i].Numeric {
			s.textMid(x+widths[i]-1.5, mid, f, text, alignRight, math.Max(w, 1))
		} else {
			s.textMid(tx, mid, f, text, alignLeft, math.Max(w, 1))
		}
		x += widths[i]
	}
}
