package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func layoutManifest() ModuleManifest {
	en := func(s string) map[string]string { return map[string]string{"en": s} }
	return ModuleManifest{Code: "board", Pages: []ModulePage{
		{Name: "journal", Title: en("Journal")},
		{Name: "question", Title: en("Question"), Parent: "journal"},
	}}
}

func TestPageLayoutAccepted(t *testing.T) {
	t.Parallel()
	raw := `{"title":"Question 12","subtitle":"Roof repair","badge":{"text":"open","tone":"success"},
	 "crumbs":[{"label":"Board","page":"journal"},{"label":"Question 12"}],
	 "actions":[{"label":"Edit","form":"","page":"question","arg":"12","style":"primary"}],
	 "blocks":[
	  {"type":"split","children":[
	    {"type":"section","title":"Votes","icon":"users","collapsible":true,"children":[
	      {"type":"table","search":"Find","columns":[{"key":"who","label":"Who","main":true},{"key":"v","label":"Vote","width":"sm"}],
	       "select":{"actions":[{"label":"Remind","call":"remind"}]},
	       "rows":[{"id":"7","open":{"page":"question","arg":"7"},"cells":{"who":{"text":"Member","sub":"flat 3","avatar":{"asset":5}},"v":{"text":"yes","badge":true,"tone":"success","icon":"check"}}},
	               {"id":"8","cells":{"who":"Chair","v":1}}]}]}],
	   "aside":[{"type":"card","title":"Details","icon":"info","children":[{"type":"fields","cols":1,"items":[{"label":"Due","value":"12.01"}]}]}]},
	  {"type":"tabs","items":[{"label":"Text","icon":"list-check","children":[{"type":"document","text":"# Minutes\n\nAgreed."}]},{"label":"Files","count":2,"children":[{"type":"empty","text":"No files"}]}]},
	  {"type":"gallery","items":[{"image":{"asset":5}},{"image":{"asset":6}}]}
	 ]}`
	got, err := checkPageContent(json.RawMessage(raw), layoutManifest())
	if err != nil {
		t.Fatal(err)
	}
	c := got.content
	if c.Crumbs[0].Page != "journal" || len(c.Blocks) != 3 || len(c.Blocks[0].Aside) != 1 {
		t.Fatalf("content = %+v", c)
	}
	for _, n := range []string{"users", "info", "check", "list-check"} {
		if len(c.Icons[n]) == 0 {
			t.Errorf("icon %s not sent (have %d)", n, len(c.Icons))
		}
	}
	if imgs := PageImages(&c); len(imgs) != 3 {
		t.Errorf("pictures = %d", len(imgs))
	}
	row := c.Blocks[0].Children[0].Children[0].Rows[1]
	if row.Cells["who"].Text != "Chair" || row.Cells["v"].Text != "1" {
		t.Errorf("plain cells = %+v", row.Cells)
	}
	out, _ := json.Marshal(row.Cells["who"])
	if string(out) != `"Chair"` {
		t.Errorf("a plain cell goes out as text: %s", out)
	}
}

func TestPageLayoutRefused(t *testing.T) {
	t.Parallel()
	deep := `{"type":"text","text":"x"}`
	for range 7 {
		deep = `{"type":"section","children":[` + deep + `]}`
	}
	many := make([]string, 0, 60)
	for range 60 {
		many = append(many, `{"type":"row","children":[{"type":"text","text":"a"},{"type":"text","text":"b"},{"type":"text","text":"c"},{"type":"text","text":"d"},{"type":"text","text":"e"},{"type":"text","text":"f"},{"type":"text","text":"g"}]}`)
	}
	for name, tc := range map[string]struct{ raw, want string }{
		"too deep":        {`[` + deep + `]`, "deep"},
		"too many nodes":  {`[` + strings.Join(many, ",") + `]`, "400"},
		"unknown icon":    {`[{"type":"card","title":"x","icon":"no-such-icon"}]`, "icon"},
		"picture src":     {`[{"type":"image","image":{"src":"https://evil.example/x.png"}}]`, "image"},
		"crumb page":      {`{"crumbs":[{"label":"x","page":"nope"}],"blocks":[]}`, "crumbs.0.page"},
		"crumb arg alone": {`{"crumbs":[{"label":"x","arg":"1"}],"blocks":[]}`, "crumbs.0.arg"},
		"select no id":    {`[{"type":"table","columns":[{"key":"a","label":"A"}],"select":{"actions":[{"label":"Go","call":"go"}]},"rows":[{"cells":{"a":"1"}}]}]`, ".id"},
		"select page btn": {`[{"type":"table","columns":[{"key":"a","label":"A"}],"select":{"actions":[{"label":"Go","page":"journal"}]},"rows":[{"id":"1","cells":{"a":"1"}}]}]`, "select"},
		"bad cell field":  {`[{"type":"table","columns":[{"key":"a","label":"A"}],"rows":[{"cells":{"a":{"html":"<b>"}}}]}]`, "html"},
		"token elsewhere": {`[{"type":"card","title":"x","size":"lg"}]`, "size"},
		"bad tone":        {`[{"type":"section","title":"x","tone":"pink","children":[{"type":"text","text":"a"}]}]`, "tone"},
		"empty section":   {`[{"type":"section","title":"x"}]`, "children"},
		"bad link":        {`[{"type":"card","title":"x","open":{"url":"javascript:alert(1)"}}]`, "url"},
		"mixed tabs":      {`[{"type":"tabs","items":[{"label":"a","arg":"1"},{"label":"b","children":[{"type":"text","text":"x"}]}]}]`, "tabs"},
	} {
		_, err := checkPageContent(json.RawMessage(tc.raw), layoutManifest())
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want it to mention %q", name, err, tc.want)
		}
	}
}
