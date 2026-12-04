package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
)

// Summarizer writes a promtop.summary/v1 document; *Telemetry is one.
type Summarizer interface {
	Summary(ctx context.Context, w io.Writer, o RenderOptions) error
}

// ModuleSummary is the summary of one installed module's series: the core's
// homelander_module_* labelled with it and its own module_<code>_* metrics.
func ModuleSummary(ctx context.Context, s Summarizer, code string) (map[string]any, error) {
	var b bytes.Buffer
	globs := []string{"homelander_module_*", "module_" + code + "_*"}
	if err := s.Summary(ctx, &b, RenderOptions{Metrics: globs, All: true}); err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := json.Unmarshal(b.Bytes(), &doc); err != nil {
		return nil, err
	}
	return moduleOnly(doc, code), nil
}

// moduleOnly keeps the parts of a promtop.summary/v1 document about one
// module: its own metrics (module_<code>_*) and the core's series labelled
// module="<code>".
func moduleOnly(doc map[string]any, code string) map[string]any {
	own := "module_" + code + "_"
	mine := func(name string, labels any) bool {
		if strings.HasPrefix(name, own) {
			return true
		}
		l, _ := labels.(map[string]any)
		return l["module"] == code
	}
	if notes, ok := doc["notable"].([]any); ok {
		kept := []any{}
		for _, n := range notes {
			nm, _ := n.(map[string]any)
			name, _ := nm["metric"].(string)
			if mine(name, nm["labels"]) {
				kept = append(kept, n)
			}
		}
		doc["notable"] = kept
		delete(doc, "notable_omitted")
	}
	metrics, _ := doc["metrics"].([]any)
	kept := []any{}
	for _, m := range metrics {
		mm, _ := m.(map[string]any)
		name, _ := mm["name"].(string)
		if mine(name, mm["labels"]) {
			kept = append(kept, m)
			continue
		}
		if !strings.HasPrefix(name, "homelander_module_") {
			continue
		}
		series, _ := mm["series"].([]any)
		var ours []any
		for _, s := range series {
			sm, _ := s.(map[string]any)
			if mine("", sm["labels"]) {
				ours = append(ours, s)
			}
		}
		if len(ours) > 0 {
			mm["series"], mm["series_count"] = ours, len(ours)
			delete(mm, "sum")
			delete(mm, "series_omitted")
			kept = append(kept, mm)
		}
	}
	doc["metrics"] = kept
	delete(doc, "totals")
	return doc
}
