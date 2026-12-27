package httpapi_test

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// votedInCabinet is a voting with one electronic sheet that counts.
func votedInCabinet(t *testing.T) (*cabinetVoting, any) {
	t.Helper()
	v := cabinetEnv(t, true)
	doc := v.prepare(v.tok, "", "for", "against").json()["documentId"]
	if r := v.sign(v.tok, doc, "ok:123"); r.json()["status"] != "confirm" {
		t.Fatalf("sign = %d %s", r.Code, r.Body)
	}
	v.confirm(doc, true)
	return v, doc
}

func TestMeetingCountersign(t *testing.T) {
	v, doc := votedInCabinet(t)
	board, boardTok := v.holder("+380500000004", v.withRole("surveyor", domain.PermMeetingsManage, domain.PermMeetingsVotes))
	at := v.at + "/countersign"
	state := func() map[string]any { v.t.Helper(); return v.do("GET", at, nil, boardTok, "").json() }
	x := state()
	if x["sheets"] != 1.0 || x["signed"] != 0.0 || len(x["left"].([]any)) != 1 || x["certName"] != "" {
		t.Fatalf("state = %v", x)
	}
	if u := v.do("GET", v.at+"/results", nil, boardTok, "").json()["turnout"].(map[string]any)["unsigned"]; u != 1.0 {
		t.Errorf("unsigned = %v", u)
	}
	sheet := fmt.Sprintf("%s/%v", at, x["left"].([]any)[0].(map[string]any)["ballotId"])
	if r := v.do("GET", sheet+"/document", nil, boardTok, ""); r.Code != 200 || !bytes.HasPrefix(r.Body.Bytes(), []byte("%PDF")) {
		t.Fatalf("the sheet = %d", r.Code)
	}
	// Without the right to see votes there is nothing to sign.
	_, plain := v.holder("+380500000005", v.withRole("manager", domain.PermMeetingsManage))
	if r := v.do("GET", sheet+"/document", nil, plain, ""); r.Code != 403 {
		t.Errorf("a sheet without meetings.votes = %d", r.Code)
	}
	if r := v.upload(plain, sheet, "ok:456"); r.Code != 403 {
		t.Errorf("signing without meetings.votes = %d", r.Code)
	}
	// Another person's certificate, then their own: an admin confirms the first one.
	if r := v.upload(boardTok, sheet, "ok:123"); r.json()["status"] != "rejected" || r.json()["reason"] != "other_person" {
		t.Errorf("the voter's key = %d %s", r.Code, r.Body)
	}
	if x := state(); len(x["left"].([]any)) != 1 || x["left"].([]any)[0].(map[string]any)["reason"] != "other_person" {
		t.Errorf("after a refusal = %v", x)
	}
	if r := v.upload(boardTok, sheet, "ok:456"); r.json()["status"] != "confirm" {
		t.Fatalf("countersign = %d %s", r.Code, r.Body)
	}
	if x := state(); x["confirmDoc"] == 0.0 || x["waiting"] != 1.0 {
		t.Errorf("waiting = %v", x)
	}
	if r := v.upload(boardTok, sheet, "ok:456"); fieldOf(r, "file") != "wait_confirm" {
		t.Errorf("signing on = %d %s", r.Code, r.Body)
	}
	if docs := v.do("GET", "/api/v1/admin/signatures", nil, v.admin, ""); !strings.Contains(docs.Body.String(), `"confirm":1`) {
		t.Errorf("nobody is asked to confirm: %s", docs.Body)
	}
	v.confirm(doc, true)
	if x := state(); x["signed"] != 1.0 || len(x["left"].([]any)) != 0 || x["certName"] == "" {
		t.Errorf("signed = %v", x)
	}
	v.deliver()
	if m := v.msgr.last(); !strings.Contains(m, "/admin/meetings/") {
		t.Errorf("the surveyor got %q", m)
	}
	b := v.do("GET", v.at+"/ballots", nil, boardTok, "").json()["items"].([]any)[0].(map[string]any)
	if b["countersign"] != "valid" {
		t.Errorf("ballot = %v", b)
	}
	// The vote, the voter's page and what they may open stay as they were.
	if vote := firstVote(v.mine(v.tok)); vote["sheet"].(map[string]any)["state"] != "counted" {
		t.Errorf("the voter sees %v", vote)
	}
	mine := v.do("GET", fmt.Sprintf("/api/v1/me/signatures/%v", doc), nil, v.tok, "").json()
	if mine["signers"] != 1.0 || mine["signed"] != 1.0 || len(mine["signatures"].([]any)) != 1 {
		t.Errorf("the voter's document = %v", mine)
	}
	if r := v.do("GET", fmt.Sprintf("/api/v1/me/signatures/%v", doc), nil, boardTok, ""); r.Code != 404 {
		t.Errorf("the surveyor opens the sheet in the cabinet: %d (user %d)", r.Code, board.ID)
	}
}

// A person who runs the survey signs their own sheet twice: as a voter and as the surveyor.
func TestMeetingCountersignOwnSheet(t *testing.T) {
	v, _ := votedInCabinet(t)
	sheet := func(tok string) string {
		x := v.do("GET", v.at+"/countersign", nil, tok, "").json()
		return fmt.Sprintf("%s/countersign/%v", v.at, x["left"].([]any)[0].(map[string]any)["ballotId"])
	}
	role := v.withRole("board", domain.PermMeetingsManage, domain.PermMeetingsVotes)
	if err := v.r.Roles.Assign(ctx, v.owner.ID, role.ID, nil, nil); err != nil {
		t.Fatal(err)
	}
	at := sheet(v.tok)
	// A check that can't finish now is finished later, though the document is signed already.
	if r := v.upload(v.tok, at, "retry"); r.json()["status"] != "checking" {
		t.Fatalf("countersign = %d %s", r.Code, r.Body)
	}
	if r := v.upload(v.tok, at, "ok:123"); fieldOf(r, "file") != "already_checking" {
		t.Errorf("a second one = %d %s", r.Code, r.Body)
	}
	v.now = v.now.Add(domain.SignatureRetry)
	if n, err := v.api.Signatures.RecheckDue(ctx); n != 1 || err != nil {
		t.Fatalf("recheck = %d, %v", n, err)
	}
	if x := v.do("GET", v.at+"/countersign", nil, v.tok, "").json(); x["waiting"] != 1.0 {
		t.Errorf("the check was dropped: %v", x)
	}
}

func TestMeetingProtocol(t *testing.T) {
	v, _ := votedInCabinet(t)
	path := v.at + "/protocol"
	in := map[string]any{"number": "3", "date": "2026-12-05", "chair": "Приклад Олена", "secretary": "", "course": "Слухали **голову** правління."}
	if r := v.do("PUT", path, in, v.admin, ""); r.Code != 200 || r.json()["protocol"].(map[string]any)["chair"] != "Приклад Олена" {
		t.Fatalf("save = %d %s", r.Code, r.Body)
	}
	if r := v.do("PUT", path, map[string]any{"date": "x"}, v.admin, ""); fieldOf(r, "date") != "invalid" {
		t.Errorf("a wrong day = %d %s", r.Code, r.Body)
	}
	for _, p := range []string{path, path + "/votes"} {
		if r := v.do("GET", p, nil, v.admin, ""); r.Code != 200 || !bytes.HasPrefix(r.Body.Bytes(), []byte("%PDF")) {
			t.Errorf("%s = %d %s", p, r.Code, r.Body)
		}
	}
	_, plain := v.holder("+380500000005", v.withRole("manager", domain.PermMeetingsManage))
	if r := v.do("GET", path+"/votes", nil, plain, ""); r.Code != 403 {
		t.Errorf("the list of names without meetings.votes = %d", r.Code)
	}
	send := map[string]any{"userIds": []int64{v.owner.ID}}
	if r := v.do("POST", path+"/send", send, v.admin, ""); r.Code != 409 {
		t.Errorf("sent while people vote = %d", r.Code)
	}
	v.do("POST", v.at+"/close", nil, v.admin, "")
	if r := v.do("POST", path+"/send", send, plain, ""); r.Code != 403 {
		t.Errorf("sent without signatures.manage = %d", r.Code)
	}
	r := v.do("POST", path+"/send", send, v.admin, "")
	if r.Code != 200 || r.json()["protocol"].(map[string]any)["documentId"] == 0.0 {
		t.Fatalf("send = %d %s", r.Code, r.Body)
	}
	if d := v.do("GET", "/api/v1/me/signatures", nil, v.tok, ""); !strings.Contains(d.Body.String(), "протокол № 3") {
		t.Errorf("the signer's documents = %s", d.Body)
	}
	if r := v.do("POST", v.at+"/reopen", nil, v.admin, ""); r.json()["protocol"].(map[string]any)["documentId"] != 0.0 {
		t.Errorf("reopened = %s", r.Body)
	}
}
