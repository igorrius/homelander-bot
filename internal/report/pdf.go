package report

import (
	"github.com/igorrius/homelander-bot/internal/domain"
)

// flow lays blocks down A4 pages.
type flow struct {
	d     *doc
	pages []*sheet
	cur   *sheet
	y     float64
	// gridPage is set while the current page holds grids, so a small grid
	// may follow on it.
	gridPage bool
}

// newPage starts a page with the small header (the first page has the full one).
func (f *flow) newPage() {
	s := newSheet(f.d.fam, pageW, pageH)
	if len(f.pages) == 0 {
		f.y = f.d.header(s, margin, 12, contentW, true)
	} else {
		f.y = f.d.smallHeader(s)
	}
	f.pages = append(f.pages, s)
	f.cur = s
	f.gridPage = false
}

// need starts a new page unless h more millimetres fit on this one.
func (f *flow) need(h float64) {
	if f.cur == nil || f.y+h > contentEnd {
		f.newPage()
	}
}

// pages lays the whole report out: the summary (KPIs, donut, ranking, notes),
// the bars, one or more pages per grid, then the table.
func (d *doc) pages() ([]*sheet, error) {
	f := &flow{d: d}
	f.newPage()
	r := d.rep
	empty := true
	if len(r.KPIs) > 0 {
		empty = false
		f.y = d.kpis(f.cur, margin, f.y, contentW, r.KPIs, 4, 17)
	}
	if r.Donut != nil {
		empty = false
		f.need(56)
		f.y = d.donut(f.cur, margin, f.y, 48, 84, 0)
	}
	if err := d.check(); err != nil {
		return nil, err
	}
	if fh := d.factsHeight(f.cur, contentW); fh > 0 {
		empty = false
		f.need(fh)
		f.y = d.facts(f.cur, margin, f.y, contentW) + blockGap
	}
	if r.Ranking != nil && len(r.Ranking.Rows) > 0 {
		empty = false
		f.need(8 + 7*3)
		f.y = sectionTitle(f.cur, margin, f.y, contentW, r.Ranking.Title)
		for _, row := range r.Ranking.Rows {
			h := 7.0
			if row.Note != "" {
				h = 11
			}
			if f.y+h > contentEnd {
				f.newPage()
				f.y = sectionTitle(f.cur, margin, f.y, contentW, d.continued(r.Ranking.Title))
			}
			f.y = d.rankRow(f.cur, margin, f.y, contentW, row, false)
		}
		f.y += blockGap
	}
	for _, b := range r.Bars {
		if len(b.Rows) == 0 {
			continue
		}
		empty = false
		total, largest := barTotals(b)
		f.need(8 + 13*float64(min(len(b.Rows), 2)))
		f.y = sectionTitle(f.cur, margin, f.y, contentW, b.Title)
		for _, row := range b.Rows {
			if f.y+13 > contentEnd {
				f.newPage()
				f.y = sectionTitle(f.cur, margin, f.y, contentW, d.continued(b.Title))
			}
			f.y = d.barRow(f.cur, margin, f.y, contentW, row, b.Unit, total, largest, 9, 4.2)
		}
		f.y += blockGap - 3
	}
	if len(r.Notes) > 0 {
		empty = false
		fn := f.cur.face(8.5, false, colMuted)
		for _, n := range r.Notes {
			lines := wrap(fn, n, contentW-4, 0)
			f.need(float64(len(lines)) * 4.6)
			for i, l := range lines {
				if i == 0 {
					f.cur.text(margin, f.y+3, fn, "•", alignLeft, 0)
				}
				f.cur.text(margin+4, f.y+3, fn, l, alignLeft, 0)
				f.y += 4.6
			}
			f.y += 1.2
		}
	}
	if empty && len(r.Grids) == 0 && (r.Table == nil || len(r.Table.Rows) == 0) {
		f.cur.text(margin, f.y+4, f.cur.face(10, false, colMuted), d.t("report.empty", nil), alignLeft, contentW)
	}
	for _, g := range r.Grids {
		if err := d.check(); err != nil {
			return nil, err
		}
		d.gridPages(f, g)
	}
	if r.Table != nil && len(r.Table.Rows) > 0 {
		if err := d.tablePages(f, *r.Table); err != nil {
			return nil, err
		}
	}
	for i, p := range f.pages {
		d.footer(p, margin, footerRule, contentW, i+1, len(f.pages))
	}
	return f.pages, d.check()
}

// continued is a title on the page a block goes on to.
func (d *doc) continued(title string) string {
	if title == "" {
		return ""
	}
	return d.t("report.continued", map[string]any{"Title": title})
}

func barTotals(b domain.Bars) (total, largest int64) {
	for _, r := range b.Rows {
		total += r.Value
		largest = max(largest, r.Value)
	}
	return total, largest
}
