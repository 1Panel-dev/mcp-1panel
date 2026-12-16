package legacy

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/1Panel-dev/mcp-1panel/internal/toolset/shared"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const legacyBindSite = `{"id":42,"type":"static","status":"Running","protocol":"HTTP","webSiteSSLId":0,"parentWebsiteID":0,"privateKey":"RAW_SECRET"}`
const legacyBindDomains = `[{"id":1,"websiteId":42,"domain":"www.example.test","port":80}]`
const legacyBindCertificate = `{"id":8,"status":"ready","primaryDomain":"*.example.test","domains":"*.example.test","startDate":"2020-01-01T00:00:00Z","expireDate":"2099-01-01T00:00:00Z","privateKey":"RAW_SECRET","pem":"RAW_SECRET"}`
const legacyBindBefore = `{"enable":false,"hsts":false,"hstsIncludeSubDomains":false,"http3":false,"SSL":{"id":0,"privateKey":"RAW_SECRET"}}`
const legacyBindAfter = `{"enable":true,"SSL":{"id":8,"privateKey":"RAW_SECRET","pem":"RAW_SECRET"},"httpConfig":"HTTPToHTTPS","SSLProtocol":["TLSv1.2","TLSv1.3"],"hsts":false,"hstsIncludeSubDomains":false,"http3":false}`

func TestIndependentBindSSLPreflightsAndClassifiesUncertainMutation(t *testing.T) {
	t.Setenv("MCP_LANGUAGE", "en")
	for _, tt := range []struct {
		name                string
		failAt, status      int
		reply, code         string
		disconnect, unknown bool
	}{
		{name: "applied"},
		{name: "website-404", failAt: 1, status: 404, reply: `404 page not found`, code: "MCP_EXECUTION_FAILED"},
		{name: "domains-denied", failAt: 2, status: 200, reply: `{"code":403,"message":"RAW_SECRET"}`, code: "MCP_FORBIDDEN"},
		{name: "unsupported-https-readback", failAt: 3, status: 200, reply: bindSuccess(`{"enable":false,"SSL":{"id":0},"hsts":false,"http3":false}`), code: "MCP_SCHEMA_MISMATCH"},
		{name: "certificate-denied", failAt: 4, status: 200, reply: `{"code":403,"message":"RAW_SECRET"}`, code: "MCP_FORBIDDEN"},
		{name: "write-denied", failAt: 5, status: 200, reply: `{"code":403,"message":"RAW_SECRET"}`, code: "MCP_FORBIDDEN"},
		{name: "write-invalid", failAt: 5, status: 200, reply: `{"code":400,"message":"RAW_SECRET"}`, code: "MCP_INVALID_ARGUMENTS"},
		{name: "write-lost", failAt: 5, disconnect: true, code: "MCP_EXECUTION_FAILED", unknown: true},
		{name: "gateway-failure", failAt: 5, status: 502, reply: `{"code":403,"message":"RAW_SECRET"}`, code: "MCP_EXECUTION_FAILED", unknown: true},
		{name: "body-failure", failAt: 5, status: 200, reply: `{"code":500,"message":"RAW_SECRET"}`, code: "MCP_EXECUTION_FAILED", unknown: true},
		{name: "readback-denied", failAt: 6, status: 200, reply: `{"code":403,"message":"RAW_SECRET"}`, code: "MCP_EXECUTION_FAILED", unknown: true},
		{name: "readback-lost", failAt: 6, disconnect: true, code: "MCP_EXECUTION_FAILED", unknown: true},
		{name: "readback-malformed", failAt: 6, status: 200, reply: `{"code":200,"data":{}}`, code: "MCP_EXECUTION_FAILED", unknown: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls, writes := 0, 0
			client := bindTestClient(t, func(r *http.Request) (*http.Response, error) {
				bindAssertNoIdentityHeaders(t, r)
				if r.URL.Path == "/api/v2/core/nodes/list" {
					return bindResponse(200, bindSuccess(`[{"id":7,"name":"child","status":"Healthy"}]`)), nil
				}
				calls++
				wantPaths := []string{"/api/v2/websites/42", "/api/v2/websites/domains/42", "/api/v2/websites/42/https", "/api/v2/websites/ssl/8", "/api/v2/websites/42/https", "/api/v2/websites/42/https"}
				if calls > len(wantPaths) || r.URL.Path != wantPaths[calls-1] || r.Header.Get("CurrentNode") != "child" || r.Header.Get("1Panel-Token") == "" {
					t.Fatal("wrong target", r.URL.Path)
				}
				if r.Method == "POST" {
					writes++
					var body map[string]any
					if calls != 5 || json.NewDecoder(r.Body).Decode(&body) != nil || len(body) != 10 || body["websiteId"] != float64(42) || body["websiteSSLId"] != float64(8) || body["type"] != "existed" || body["enable"] != true || body["action"] != nil {
						t.Fatal("invalid original HTTPS DTO", body)
					}
				} else if r.Method != "GET" {
					t.Fatal(r.Method)
				}
				if calls == tt.failAt {
					if tt.disconnect {
						return nil, errors.New("RAW_SECRET")
					}
					return bindResponse(tt.status, tt.reply), nil
				}
				fixture := []string{legacyBindSite, legacyBindDomains, legacyBindBefore, legacyBindCertificate, legacyBindAfter, legacyBindAfter}[calls-1]
				return bindResponse(200, bindSuccess(fixture)), nil
			})
			result := bindCallTool(t, bindSession(t, client, func(string) bool { return true }), "bind_ssl", map[string]any{"website_id": 42, "ssl_id": 8, "nodeId": "7"})
			text := bindResultText(t, result)
			if tt.name == "unsupported-https-readback" && !strings.Contains(text, shared.BindingHTTPSFieldsMissing) {
				t.Fatal("missing guidance for older panels", text)
			}
			wantCalls := tt.failAt
			if wantCalls == 0 {
				wantCalls = 6
			}
			wantWrites := 0
			if wantCalls >= 5 {
				wantWrites = 1
			}
			if calls != wantCalls || writes != wantWrites || strings.Contains(text, "RAW_SECRET") || strings.Contains(text, `"verified"`) || strings.Contains(text, `"fingerprint"`) {
				t.Fatal("retried or leaked", calls, writes, text)
			}
			if tt.code == "" {
				if result.IsError || !strings.Contains(text, `"status":"applied"`) {
					t.Fatal(text)
				}
			} else if !result.IsError || !strings.Contains(text, tt.code) || strings.Contains(text, shared.UnknownWriteMessage) != tt.unknown {
				t.Fatal("wrong certainty", text)
			}
		})
	}
}

func TestIndependentBindSSLReadonlyAndRevocationDenyDirectCalls(t *testing.T) {
	for _, initiallyAllowed := range []bool{false, true} {
		allowed := initiallyAllowed
		calls := 0
		client := bindTestClient(t, func(*http.Request) (*http.Response, error) { calls++; return nil, errors.New("must not call API") })
		cs := bindSession(t, client, func(id string) bool { return id != "bind_ssl" || allowed })
		list, err := cs.ListTools(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		seen := false
		for _, tool := range list.Tools {
			if tool.Name == "bind_ssl" {
				seen = true
			}
		}
		if seen != initiallyAllowed {
			t.Fatal("list did not follow access")
		}
		allowed = false
		result := bindCallTool(t, cs, "bind_ssl", map[string]any{"website_id": 42, "ssl_id": 8})
		if !result.IsError || !strings.Contains(bindResultText(t, result), "MCP_FORBIDDEN") || calls != 0 {
			t.Fatal("direct call bypassed access", result, calls)
		}
	}
}

type bindRoundTripFunc func(*http.Request) (*http.Response, error)

func (f bindRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func bindResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

func bindTestClient(t *testing.T, transport bindRoundTripFunc) *Client {
	t.Helper()
	client, err := NewClient(Config{Host: "https://panel.test", APIKey: "test-key", HTTPClient: &http.Client{Transport: transport}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	return client
}

func bindSuccess(data string) string { return `{"code":200,"data":` + data + `}` }

func bindAssertNoIdentityHeaders(t *testing.T, r *http.Request) {
	t.Helper()
	for _, header := range []string{"Authorization", "Cookie", "X-Panel-User", "X-MCP-Invocation-ID", "X-MCP-Node-ID", "X-MCP-Signature", "X-MCP-Contract-Version", "LOCAL_REQUEST"} {
		if r.Header.Get(header) != "" {
			t.Errorf("unexpected identity header %s", header)
		}
	}
	for header := range r.Header {
		if strings.HasPrefix(strings.ToLower(header), "x-mcp-") || strings.HasPrefix(strings.ToLower(header), "x-1panel-mcp-") {
			t.Errorf("unexpected MCP header %s", header)
		}
	}
}

func bindSession(t *testing.T, client *Client, allowed func(string) bool) *mcp.ClientSession {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	server := mcp.NewServer(&mcp.Implementation{Name: "legacy-test", Version: "1"}, nil)
	if err := RegisterTools(server, allowed, client); err != nil {
		t.Fatal(err)
	}
	ct, st := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "legacy-client", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func bindResultText(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	if result == nil || len(result.Content) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
	content, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("unexpected content: %+v", result.Content[0])
	}
	return content.Text
}

func bindCallTool(t *testing.T, cs *mcp.ClientSession, id string, args any) *mcp.CallToolResult {
	t.Helper()
	result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: id, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	return result
}
