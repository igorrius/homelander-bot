package mcpserver

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

const (
	defaultRowLimit = 100
	maxRowLimit     = 200
)

// itemOut is a data item as tools show it. Value is the decoded JSON value.
type itemOut struct {
	Key         string              `json:"key"`
	Kind        string              `json:"kind" jsonschema:"value or table"`
	Description string              `json:"description"`
	Visibility  string              `json:"visibility" jsonschema:"public: anyone, through /api/v1/public/data; residents: signed-in residents and admins, posted to site pages; admins: only admins"`
	ValueType   string              `json:"value_type,omitempty"`
	Value       any                 `json:"value,omitempty"`
	Columns     []domain.DataColumn `json:"columns,omitempty"`
	RowCount    *int                `json:"row_count,omitempty"`
	Owner       string              `json:"owner,omitempty" jsonschema:"module:<code> when a module writes the item: read-only except its visibility"`
	Readers     string              `json:"readers,omitempty" jsonschema:"an admins item: the module permission whose holders also read it on the site (homelander:data)"`
	UpdatedAt   time.Time           `json:"updated_at"`
	// Proposal is set when part of the change waits for an admin.
	Proposal *proposalRef `json:"proposal,omitempty" jsonschema:"set when the change waits for an admin: tell them to open admin_url"`
}

// MaskPhone hides a phone number from an agent: every digit but the last two
// becomes "•", so the agent can still tell numbers apart and see their shape.
func MaskPhone(s string) string {
	digits := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			digits++
		}
	}
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			digits--
			if digits >= 2 {
				r = '•'
			}
		}
		b.WriteRune(r)
	}
	return b.String()
}

type scopesKey struct{}

// masked reports whether personal data is masked for the agent behind ctx:
// always, unless its grant has the personal scope.
func masked(ctx context.Context) bool {
	scopes, _ := ctx.Value(scopesKey{}).([]string)
	return !slices.Contains(scopes, domain.ScopePersonal)
}

// maskedPhone reports whether v is a phone value as an agent sees it masked;
// writing it back would replace the real number.
func maskedPhone(v any) bool {
	s, ok := v.(string)
	return ok && strings.ContainsRune(s, '•')
}

// errMaskedPhone refuses writing a masked phone back.
var errMaskedPhone = plainError("phone numbers are masked for this agent (\"•\"); leave masked phones out so they stay as they are, or give the full number")

// maskValue masks a decoded phone value (a string); other values stay.
func maskValue(v any) any {
	if s, ok := v.(string); ok {
		return MaskPhone(s)
	}
	return v
}

func toItem(it domain.DataItem, withValue bool) itemOut {
	return toItemMasked(it, withValue, false)
}

// toItemMasked is toItem that masks a phone value when mask is set.
func toItemMasked(it domain.DataItem, withValue, mask bool) itemOut {
	o := itemOut{Key: it.Key, Kind: string(it.Kind), Description: it.Description, Visibility: string(it.Visibility),
		Owner: it.Owner, Readers: string(it.Readers), UpdatedAt: it.UpdatedAt}
	switch it.Kind {
	case domain.DataValue:
		o.ValueType = string(it.ValueType)
		if withValue && len(it.Value) > 0 {
			_ = json.Unmarshal(it.Value, &o.Value)
			if mask && it.ValueType == domain.DataPhone {
				o.Value = maskValue(o.Value)
			}
		}
	case domain.DataTable:
		o.Columns = it.Columns
		n := it.RowCount
		o.RowCount = &n
	}
	return o
}

type rowOut struct {
	ID       int64          `json:"id"`
	Position int            `json:"position"`
	Cells    map[string]any `json:"cells"`
}

// toRows decodes rows; with mask, the cells of phone columns are masked.
func toRows(rows []domain.DataRow, cols []domain.DataColumn, mask bool) []rowOut {
	phones := map[string]bool{}
	for _, c := range cols {
		phones[c.Name] = mask && c.Type == domain.DataPhone
	}
	out := make([]rowOut, 0, len(rows))
	for _, r := range rows {
		cells := make(map[string]any, len(r.Cells))
		for k, v := range r.Cells {
			var x any
			_ = json.Unmarshal(v, &x)
			if phones[k] {
				x = maskValue(x)
			}
			cells[k] = x
		}
		out = append(out, rowOut{r.ID, r.Position, cells})
	}
	return out
}

func rawJSON(v any) (json.RawMessage, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, inputError("value is not JSON")
	}
	return b, nil
}

type (
	noArgs     struct{}
	catalogOut struct {
		Items []itemOut `json:"items"`
	}
	getIn struct {
		Key    string `json:"key"`
		Offset int    `json:"offset,omitempty" jsonschema:"first row to return (tables)"`
		Limit  int    `json:"limit,omitempty" jsonschema:"rows to return, 1..200, default 100 (tables)"`
	}
	getOut struct {
		Item  itemOut  `json:"item"`
		Rows  []rowOut `json:"rows,omitempty"`
		Total *int     `json:"total,omitempty" jsonschema:"number of rows in the table"`
	}
	setValueIn struct {
		Key         string  `json:"key" jsonschema:"lower-case path such as house.address: segments of a-z, 0-9 and _, joined by dots"`
		ValueType   *string `json:"value_type,omitempty" jsonschema:"text, localized_text, number, bool, image, url, phone or json; required when the value is new"`
		Value       any     `json:"value" jsonschema:"the value: a string for text, {\"uk\":...,\"en\":...} for localized_text, a number, a bool, an asset id for image, any JSON for json"`
		Description *string `json:"description,omitempty"`
		Visibility  *string `json:"visibility,omitempty" jsonschema:"public, residents or admins; a new item is admins unless set; widening an existing item's visibility becomes a proposal an admin applies"`
		Note        string  `json:"note,omitempty" jsonschema:"why, for the admin, when the change becomes a proposal (up to 500 characters)"`
	}
	createTableIn struct {
		Key         string              `json:"key"`
		Columns     []domain.DataColumn `json:"columns" jsonschema:"ordered columns; type is text, localized_text, number, bool, image, url or phone"`
		Description *string             `json:"description,omitempty"`
		Visibility  *string             `json:"visibility,omitempty" jsonschema:"public, residents or admins; default admins"`
	}
	columnsIn struct {
		Key     string              `json:"key"`
		Columns []domain.DataColumn `json:"columns" jsonschema:"the full new column list; removed columns lose their cells; a type changes only on an empty table"`
	}
	rowIn struct {
		ID       *int64         `json:"id,omitempty" jsonschema:"an existing row to change; omit to add a row"`
		Position *int           `json:"position,omitempty" jsonschema:"sort position; omit to keep (existing) or append (new)"`
		Cells    map[string]any `json:"cells" jsonschema:"column name to value; for an existing row only the given columns change"`
	}
	rowsIn struct {
		Key  string  `json:"key"`
		Rows []rowIn `json:"rows"`
	}
	rowsOut struct {
		Rows []rowOut `json:"rows"`
	}
	rowsDeleteIn struct {
		Key string  `json:"key"`
		IDs []int64 `json:"ids"`
	}
	visibilityIn struct {
		Key        string  `json:"key"`
		Visibility string  `json:"visibility" jsonschema:"public: anyone; residents: signed-in residents and admins; admins: only admins"`
		Readers    *string `json:"readers,omitempty" jsonschema:"only with visibility admins: a module permission (module:<code>.<key>) whose holders also read the item on the site; empty string removes it"`
		Note       string  `json:"note,omitempty" jsonschema:"why, for the admin who decides on widening (up to 500 characters)"`
	}
	deleteIn struct {
		Key  string `json:"key"`
		Note string `json:"note,omitempty" jsonschema:"why, for the admin who decides (up to 500 characters)"`
	}
	doneOut struct {
		OK bool `json:"ok"`
	}
	proposedOut struct {
		Proposal proposalRef `json:"proposal"`
	}
	assetIn struct {
		Filename string `json:"filename" jsonschema:"for your reference only; the type is detected from the bytes"`
		Base64   string `json:"base64" jsonschema:"the file, standard base64"`
	}
	assetOut struct {
		ID  int64  `json:"id" jsonschema:"use as the value of an image value or cell"`
		URL string `json:"url" jsonschema:"served publicly once a public item refers to the asset"`
	}
)

// visibility converts an optional tool argument; the domain validates it.
func visibility(s *string) *domain.Visibility {
	if s == nil {
		return nil
	}
	v := domain.Visibility(*s)
	return &v
}

// handler adapts a tool body that needs the actor; domain errors become
// readable tool errors.
func handler[In, Out any](t tools, fn func(context.Context, domain.Actor, In) (Out, error)) mcp.ToolHandlerFor[In, Out] {
	return func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		var zero Out
		a, err := actor(req)
		if err != nil {
			return nil, zero, err
		}
		if p, ok := principalOf(req.Extra.TokenInfo); ok {
			ctx = context.WithValue(ctx, scopesKey{}, p.Grant.Scopes)
		}
		out, err := fn(ctx, a, in)
		if err != nil {
			return nil, zero, t.toolError(err)
		}
		return nil, out, nil
	}
}

func (t tools) addData(s *mcp.Server) {
	d := t.d
	mcp.AddTool(s, &mcp.Tool{Name: "data_catalog", Description: "List every data item (values and tables) with its key, kind, type or columns, visibility, description and row count. Start here to see what data exists."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ noArgs) (catalogOut, error) {
			items, err := d.Data.List(ctx)
			out := catalogOut{Items: make([]itemOut, 0, len(items))}
			for _, it := range items {
				out.Items = append(out.Items, toItem(it, false))
			}
			return out, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "data_get", Description: "Read one data item: a value with its content, or a table with a page of rows (offset, limit up to 200)."},
		handler(t, func(ctx context.Context, _ domain.Actor, in getIn) (getOut, error) {
			if in.Limit == 0 {
				in.Limit = defaultRowLimit
			}
			if in.Limit < 1 || in.Limit > maxRowLimit || in.Offset < 0 {
				return getOut{}, inputError("limit must be 1..200 and offset at least 0")
			}
			v, err := d.Data.Get(ctx, in.Key)
			if err != nil {
				return getOut{}, err
			}
			out := getOut{Item: toItemMasked(v.Item, true, masked(ctx))}
			if v.Item.Kind == domain.DataTable {
				total := len(v.Rows)
				rows := v.Rows[min(in.Offset, total):min(in.Offset+in.Limit, total)]
				out.Rows, out.Total = toRows(rows, v.Item.Columns, masked(ctx)), &total
				out.Item.RowCount = &total
			}
			return out, nil
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "data_set_value", Description: "Create a value item, or change an existing one (value, type, description, visibility). value_type is required when the key is new; a new item is visible to admins only unless visibility says otherwise."},
		handler(t, func(ctx context.Context, a domain.Actor, in setValueIn) (itemOut, error) {
			if maskedPhone(in.Value) && masked(ctx) {
				return itemOut{}, errMaskedPhone
			}
			raw, err := rawJSON(in.Value)
			if err != nil {
				return itemOut{}, err
			}
			di := domain.DataInput{Key: in.Key, Kind: domain.DataValue, Value: raw, Description: in.Description, Visibility: visibility(in.Visibility)}
			if in.ValueType != nil {
				vt := domain.DataType(*in.ValueType)
				di.ValueType = &vt
			}
			cur, err := d.Data.Get(ctx, in.Key)
			var it domain.DataItem
			switch {
			case errors.Is(err, domain.ErrNotFound):
				if di.ValueType == nil {
					return itemOut{}, inputError("value_type is required for a new value")
				}
				it, err = d.Data.Create(ctx, di, a)
			case err != nil:
				return itemOut{}, err
			case cur.Item.Kind != domain.DataValue:
				return itemOut{}, inputError("%s is a table; use the data_rows_* tools", in.Key)
			default:
				var prop *proposalRef
				if di.Visibility != nil && domain.VisibilityWidens(cur.Item.Visibility, *di.Visibility) {
					p, err := t.proposeVisibility(ctx, in.Key, *di.Visibility, nil, in.Note, a)
					if err != nil {
						return itemOut{}, err
					}
					prop, di.Visibility = &p, nil
				}
				it, err = d.Data.Patch(ctx, in.Key, di, a)
				out := toItemMasked(it, true, masked(ctx))
				out.Proposal = prop
				return out, err
			}
			return toItemMasked(it, true, masked(ctx)), err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "data_create_table", Description: "Create a table item with ordered columns. Fill it with data_rows_upsert."},
		handler(t, func(ctx context.Context, a domain.Actor, in createTableIn) (itemOut, error) {
			cols := in.Columns
			if cols == nil {
				cols = []domain.DataColumn{}
			}
			it, err := d.Data.Create(ctx, domain.DataInput{Key: in.Key, Kind: domain.DataTable, Columns: &cols,
				Description: in.Description, Visibility: visibility(in.Visibility)}, a)
			return toItem(it, false), err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "data_update_table_columns", Description: "Replace the column list of a table. Removed columns lose their cells; a column type can change only while the table is empty."},
		handler(t, func(ctx context.Context, a domain.Actor, in columnsIn) (itemOut, error) {
			cols := in.Columns
			if cols == nil {
				cols = []domain.DataColumn{}
			}
			it, err := d.Data.Patch(ctx, in.Key, domain.DataInput{Columns: &cols}, a)
			return toItem(it, false), err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "data_rows_upsert", Description: "Add rows (no id) and change rows (with id) of a table in one step; returns all rows. Up to 1000 rows per table."},
		handler(t, func(ctx context.Context, a domain.Actor, in rowsIn) (rowsOut, error) {
			cur, err := d.Data.Get(ctx, in.Key)
			if err != nil {
				return rowsOut{}, err
			}
			phones := map[string]bool{}
			for _, c := range cur.Item.Columns {
				phones[c.Name] = c.Type == domain.DataPhone
			}
			mask := masked(ctx)
			patches := make([]domain.RowPatch, 0, len(in.Rows))
			for _, r := range in.Rows {
				for k, c := range r.Cells {
					if mask && phones[k] && maskedPhone(c) {
						return rowsOut{}, errMaskedPhone
					}
				}
				p := domain.RowPatch{ID: r.ID, Position: r.Position, Cells: make(map[string]json.RawMessage, len(r.Cells))}
				for k, c := range r.Cells {
					raw, err := rawJSON(c)
					if err != nil {
						return rowsOut{}, err
					}
					p.Cells[k] = raw
				}
				patches = append(patches, p)
			}
			out, err := d.Data.PatchRows(ctx, in.Key, patches, a)
			return rowsOut{Rows: toRows(out, cur.Item.Columns, mask)}, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "data_rows_delete", Description: "Delete rows of a table by id."},
		handler(t, func(ctx context.Context, a domain.Actor, in rowsDeleteIn) (doneOut, error) {
			return doneOut{true}, d.Data.DeleteRows(ctx, in.Key, in.IDs, a)
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "data_set_visibility", Description: "Set who can read an item: public (anyone, through /api/v1/public/data), residents (signed-in residents and admins; site pages get it in a homelander:data message) or admins (only admins, in the panel and here). An admins item may also name readers, a module permission whose holders get it on the site too (e.g. a board's journal only the chair sees). Narrowing applies at once; widening (admins → residents → public) becomes a proposal an admin applies in the panel: the answer then has a proposal with its admin_url."},
		handler(t, func(ctx context.Context, a domain.Actor, in visibilityIn) (itemOut, error) {
			v := domain.Visibility(in.Visibility)
			cur, err := d.Data.Get(ctx, in.Key)
			if err != nil {
				return itemOut{}, err
			}
			var readers *domain.Permission
			if in.Readers != nil {
				r := domain.Permission(*in.Readers)
				readers = &r
			}
			// Wider visibility, or readers added or changed, shows the item to more people: an admin decides.
			if v.Valid() && (domain.VisibilityWidens(cur.Item.Visibility, v) || (readers != nil && *readers != "" && *readers != cur.Item.Readers)) {
				p, err := t.proposeVisibility(ctx, in.Key, v, readers, in.Note, a)
				out := toItem(cur.Item, false)
				out.Proposal = &p
				return out, err
			}
			it, err := d.Data.Patch(ctx, in.Key, domain.DataInput{Visibility: &v, Readers: readers}, a)
			return toItem(it, false), err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "data_delete", Description: "Ask to delete a data item and its rows. Nothing is deleted yet: this makes a proposal an admin applies or rejects in the panel. Tell the admin the admin_url; proposal_get says what they decided."},
		handler(t, func(ctx context.Context, a domain.Actor, in deleteIn) (proposedOut, error) {
			p, err := t.propose(ctx, domain.ProposalDataDelete, "data:"+in.Key, domain.DataDeletePayload{Key: in.Key}, in.Note, a)
			return proposedOut{Proposal: p}, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "asset_upload", Description: "Upload an image (PNG, JPEG, WebP or GIF, up to 5 MB) for image values and cells; returns its asset id."},
		handler(t, func(ctx context.Context, a domain.Actor, in assetIn) (assetOut, error) {
			data, err := base64.StdEncoding.DecodeString(in.Base64)
			if err != nil {
				return assetOut{}, inputError("base64 is not valid standard base64")
			}
			as, err := d.Catalog.UploadImage(ctx, data, a)
			return assetOut{ID: as.ID, URL: "/api/v1/assets/" + strconv.FormatInt(as.ID, 10)}, err
		}))
}
