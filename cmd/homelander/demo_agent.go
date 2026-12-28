package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/samples"
)

// The demo's AI agent: it connects over MCP the way Claude does (OAuth with the admin's consent) and builds
// the sample weather module up to a proposal, so the docs can show the consent screen and the proposal an admin
// reviews. Nothing is installed: the proposal waits for an admin.

const (
	demoAgentName     = "Claude"
	demoAgentRedirect = "https://claude.ai/api/mcp/auth_callback"
	demoAgentVerifier = "demo-verifier-0123456789-0123456789-0123456789"
)

// demoAgentRequest is the query an agent sends the admin to /oauth/authorize with.
func demoAgentRequest(clientID, scope string) url.Values {
	sum := sha256.Sum256([]byte(demoAgentVerifier))
	return url.Values{"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {demoAgentRedirect},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
		"scope": {scope}, "state": {"demo"}}
}

// registerAgent registers an MCP client as Claude does and returns its id.
func (s *seeder) registerAgent() string {
	var c struct {
		ClientID string `json:"client_id"`
	}
	s.call("POST", "/oauth/register", "", map[string]any{"client_name": demoAgentName, "redirect_uris": []string{demoAgentRedirect},
		"token_endpoint_auth_method": "none"}, &c)
	return c.ClientID
}

// agent connects the demo's agent with the Modules permission, has it build the weather module and propose it.
// It returns the proposal's id and the address of a fresh consent screen (for its picture).
func (s *seeder) agent(cookie, dest string) (int64, string) {
	const scope = "read data pages modules"
	id := s.registerAgent()
	q := demoAgentRequest(id, scope)
	var auth struct {
		Redirect string `json:"redirect"`
	}
	s.call("POST", "/api/v1/oauth/authorize", cookie, map[string]any{"clientId": id, "redirectUri": demoAgentRedirect,
		"codeChallenge": q.Get("code_challenge"), "codeChallengeMethod": "S256", "state": "demo", "scope": scope, "approve": true}, &auth)
	if s.err != nil {
		return 0, ""
	}
	back, err := url.Parse(auth.Redirect)
	if err != nil {
		s.err = err
		return 0, ""
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {back.Query().Get("code")}, "client_id": {id},
		"redirect_uri": {demoAgentRedirect}, "code_verifier": {demoAgentVerifier}}
	r, err := http.PostForm(s.base+"/oauth/token", form)
	if err != nil {
		s.err = err
		return 0, ""
	}
	var tk struct {
		AccessToken string `json:"access_token"`
	}
	err = json.NewDecoder(r.Body).Decode(&tk)
	_ = r.Body.Close()
	if err != nil {
		s.err = fmt.Errorf("demo agent: token: %w", err)
		return 0, ""
	}
	if tk.AccessToken == "" {
		s.err = fmt.Errorf("demo agent: no token (%d)", r.StatusCode)
		return 0, ""
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: demoAgentName, Version: "1"}, nil)
	sess, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: s.base + "/mcp",
		HTTPClient: &http.Client{Transport: demoBearer{tk.AccessToken}}}, nil)
	if err != nil {
		s.err = fmt.Errorf("demo agent: %w", err)
		return 0, ""
	}
	defer func() { _ = sess.Close() }()
	tool := func(name string, args map[string]any) map[string]any {
		if s.err != nil {
			return nil
		}
		res, err := sess.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			s.err = fmt.Errorf("demo agent %s: %w", name, err)
			return nil
		}
		var out map[string]any
		for _, c := range res.Content {
			if t, ok := c.(*mcp.TextContent); ok {
				_ = json.Unmarshal([]byte(t.Text), &out)
				if res.IsError {
					s.err = fmt.Errorf("demo agent %s: %s", name, t.Text)
				}
			}
		}
		return out
	}

	var manifest, answer any
	_ = json.Unmarshal(samples.WeatherManifest, &manifest)
	_ = json.Unmarshal(samples.WeatherForecast, &answer)
	settings := map[string]any{"to": dest, "latitude": 50.45, "longitude": 30.52, "daily_at": "07:30", "lang": s.t.lang}
	tool("module_draft_save", map[string]any{"manifest": manifest, "source": samples.WeatherSource})
	res := tool("module_test", map[string]any{"code": "weather", "settings": settings,
		"events": []any{map[string]any{"type": "settings.changed"}, map[string]any{"type": "schedule:$daily_at", "after": "20h"}},
		"http":   []any{map[string]any{"url": "https://api.open-meteo.com/", "body": answer}}})
	if s.err == nil && res["passed"] != true {
		s.err = fmt.Errorf("demo agent: the module's test failed: %v", res)
	}
	p := tool("module_propose", map[string]any{"code": "weather", "note": s.t.moduleNote})
	// The barrier module is proposed too; demoGateModule applies it.
	var gate any
	_ = json.Unmarshal(samples.GateManifest, &gate)
	tool("module_draft_save", map[string]any{"manifest": gate, "source": samples.GateSource})
	res = tool("module_test", map[string]any{"code": "gate", "events": []any{map[string]any{"type": "action:open", "data": map[string]any{"user": 1}}},
		"http": []any{map[string]any{"url": "https://controller.example.org/open", "body": map[string]any{}}}})
	if s.err == nil && res["passed"] != true {
		s.err = fmt.Errorf("demo agent: the barrier module's test failed: %v", res)
	}
	g := tool("module_propose", map[string]any{"code": "gate"})
	if s.err != nil {
		return 0, ""
	}
	pid, _ := p["id"].(float64)
	gid, _ := g["id"].(float64)
	s.gateModule(cookie, int64(gid))

	// A second connection waiting on the consent screen, for its picture.
	consent := "/oauth/authorize?" + demoAgentRequest(s.registerAgent(), "read data pages settings modules").Encode()
	return int64(pid), consent
}

type demoBearer struct{ token string }

func (b demoBearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}
