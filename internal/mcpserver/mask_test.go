package mcpserver_test

import (
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/mcpserver"
)

func TestMaskPhone(t *testing.T) {
	for in, want := range map[string]string{"+380 50 123 45 67": "+••• •• ••• •• 67", "112": "•12", "7": "7", "": ""} {
		if got := mcpserver.MaskPhone(in); got != want {
			t.Errorf("MaskPhone(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMCPPhonesMasked(t *testing.T) {
	e := newEnv(t)
	s := e.session(e.access)
	ok(t, s, "data_set_value", map[string]any{"key": "contacts.guard", "value_type": "phone", "value": "+380501234567"})
	ok(t, s, "data_create_table", map[string]any{"key": "contacts.list", "columns": []map[string]any{
		{"name": "role", "label": "Role", "type": "text"}, {"name": "phone", "label": "Phone", "type": "phone"}}})
	rows := ok(t, s, "data_rows_upsert", map[string]any{"key": "contacts.list", "rows": []map[string]any{
		{"cells": map[string]any{"role": "Plumber", "phone": "+380671112233"}}}})["rows"].([]any)
	if cell := rows[0].(map[string]any)["cells"].(map[string]any)["phone"]; cell != "+••••••••••33" {
		t.Errorf("upserted phone = %v", cell)
	}
	body := text(call(t, s, "data_get", map[string]any{"key": "contacts.list"}))
	if strings.Contains(body, "+380671112233") || !strings.Contains(body, "Plumber") {
		t.Errorf("table = %s", body)
	}
	if v := ok(t, s, "data_get", map[string]any{"key": "contacts.guard"})["item"].(map[string]any)["value"]; v != "+••••••••••67" {
		t.Errorf("value = %v", v)
	}
	// Writing a masked number back is refused, so the real one is never lost.
	id := rows[0].(map[string]any)["id"]
	if res := call(t, s, "data_rows_upsert", map[string]any{"key": "contacts.list", "rows": []map[string]any{
		{"id": id, "cells": map[string]any{"role": "Plumber", "phone": "+••••••••••33"}}}}); !res.IsError || !strings.Contains(text(res), "masked") {
		t.Errorf("masked write = %q", text(res))
	}
	// An agent the admin allowed personal data sees the numbers.
	full := e.session(e.tokenWith(e.admin, "read data personal", nil))
	if body := text(call(t, full, "data_get", map[string]any{"key": "contacts.list"})); !strings.Contains(body, "+380671112233") {
		t.Errorf("unmasked table = %s", body)
	}
}
