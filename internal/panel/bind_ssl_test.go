package panel

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/1Panel-dev/mcp-1panel/internal/toolset/shared"
)

const managedBindSite = `{"id":42,"type":"static","status":"Running","protocol":"HTTP","webSiteSSLId":0,"parentWebsiteID":0,"privateKey":"SECRET"}`
const managedBindDomains = `[{"id":1,"websiteId":42,"domain":"www.example.test","port":80}]`
const managedBindCertificate = `{"id":8,"status":"ready","primaryDomain":"*.example.test","domains":"*.example.test","startDate":"2020-01-01T00:00:00Z","expireDate":"2099-01-01T00:00:00Z","privateKey":"SECRET","pem":"SECRET"}`
const managedBindBefore = `{"enable":false,"hsts":false,"hstsIncludeSubDomains":false,"http3":false,"SSL":{"id":0,"privateKey":"SECRET"}}`
const managedBindAfter = `{"enable":true,"SSL":{"id":8,"privateKey":"SECRET","pem":"SECRET"},"httpConfig":"HTTPToHTTPS","SSLProtocol":["TLSv1.2","TLSv1.3"],"hsts":false,"hstsIncludeSubDomains":false,"http3":false}`

func TestManagedBindSSLIsBoundToGrantNodeAndDeclaredOperations(t *testing.T) {
	for _, target := range []string{"local", "7"} {
		for _, outcome := range []string{"applied", "already_bound", "missing-state", "missing-hsts-subdomains", "certificate-denied", "write-denied", "malformed-readback", "readback-denied"} {
			t.Run(target+"/"+outcome, func(t *testing.T) {
				operations, writes, completions := 0, 0, 0
				h := bindTestHandler(t, func(r *http.Request) (*http.Response, error) {
					if r.Header.Get("Authorization") != "Bearer mcp_bind_owner" {
						t.Fatal("lost request credential")
					}
					if r.URL.Path == runtimePrefix+"/tools" {
						return bindResponse(200, bindCatalogBody("bind_ssl")), nil
					}
					if r.URL.Path == runtimePrefix+"/complete" {
						completions++
						return bindCompletionReply(r), nil
					}
					if r.URL.Path == runtimePrefix+"/admit" {
						return bindAdmissionReply("bind-test"), nil
					}
					var inv Invocation
					if json.NewDecoder(r.Body).Decode(&inv) != nil || inv.NodeID != target || inv.ToolID != "bind_ssl" || inv.RequestID != "bind-call" {
						t.Fatal("scope changed", inv)
					}
					local, _ := lookupTool("bind_ssl")
					if inv.PolicyHash != PolicyHash(local.definition) {
						t.Fatal("policy not bound")
					}
					expected := []string{"website", "website_domains", "website_https_bind_state", "certificate", "website_https_bind", "website_https_bind_state"}
					if operations >= len(expected) || inv.OperationID != expected[operations] {
						t.Fatal("unexpected operation", inv)
					}
					if operations == 1 {
						if inv.PathParams["websiteId"] != "42" {
							t.Fatal(inv)
						}
					} else if operations == 3 {
						if inv.PathParams["id"] != "8" {
							t.Fatal(inv)
						}
					} else if inv.PathParams["id"] != "42" {
						t.Fatal(inv)
					}
					operations++
					result := []string{managedBindSite, managedBindDomains, managedBindBefore, managedBindCertificate, managedBindAfter, managedBindAfter}[operations-1]
					if outcome == "already_bound" {
						if operations == 1 {
							result = strings.Replace(strings.Replace(managedBindSite, `"HTTP"`, `"HTTPS"`, 1), `"webSiteSSLId":0`, `"webSiteSSLId":8`, 1)
						}
						if operations == 3 {
							result = managedBindAfter
						}
					}
					if outcome == "missing-state" && operations == 3 {
						result = `{}`
					}
					if outcome == "missing-hsts-subdomains" && operations == 3 {
						result = `{"enable":false,"SSL":{"id":0},"hsts":false,"http3":false}`
					}
					if outcome == "certificate-denied" && operations == 4 {
						return bindResponse(403, `{"code":"MCP_FORBIDDEN","message":"Permission changed","invocationId":"denied"}`), nil
					}
					if operations == 5 {
						writes++
						var body map[string]any
						if json.Unmarshal(inv.Arguments, &body) != nil || len(body) != 10 || body["websiteId"] != float64(42) || body["websiteSSLId"] != float64(8) || body["type"] != "existed" || body["enable"] != true || body["action"] != nil {
							t.Fatal("invalid original HTTPS DTO", body)
						}
						if outcome == "write-denied" {
							return bindResponse(403, `{"code":"MCP_FORBIDDEN","message":"Permission changed","invocationId":"denied"}`), nil
						}
					}
					if operations == 6 {
						if outcome == "malformed-readback" {
							result = `{}`
						}
						if outcome == "readback-denied" {
							return bindResponse(403, `{"code":"MCP_FORBIDDEN","message":"Permission changed","invocationId":"denied"}`), nil
						}
					}
					return bindResponse(200, fmt.Sprintf(`{"invocationId":%q,"nodeId":%q,"result":%s}`, inv.OperationID, target, result)), nil
				})
				w := bindRequest(h, "mcp_bind_owner", fmt.Sprintf(`{"jsonrpc":"2.0","id":"bind-call","method":"tools/call","params":{"name":"bind_ssl","arguments":{"website_id":42,"ssl_id":8,"nodeId":%q}}}`, target))
				body := w.Body.String()
				wantOps, wantWrites := 6, 1
				switch outcome {
				case "already_bound":
					wantOps, wantWrites = 4, 0
				case "missing-state", "missing-hsts-subdomains":
					wantOps, wantWrites = 3, 0
				case "certificate-denied":
					wantOps, wantWrites = 4, 0
				case "write-denied":
					wantOps = 5
				}
				if w.Code != 200 || operations != wantOps || writes != wantWrites || completions != 1 || strings.Contains(body, "SECRET") || strings.Contains(body, `"verified"`) || strings.Contains(body, `"fingerprint"`) {
					t.Fatal("flow repeated or leaked", body, operations, writes, completions)
				}
				switch outcome {
				case "applied", "already_bound":
					if strings.Contains(body, `"isError":true`) || !strings.Contains(body, `"status":"`+outcome+`"`) {
						t.Fatal(body)
					}
				case "certificate-denied", "write-denied":
					if !strings.Contains(body, "MCP_FORBIDDEN") {
						t.Fatal(body)
					}
				case "missing-state", "missing-hsts-subdomains":
					if !strings.Contains(body, "MCP_SCHEMA_MISMATCH") {
						t.Fatal(body)
					}
				default:
					if !strings.Contains(body, "MCP_EXECUTION_FAILED") || !strings.Contains(body, shared.UnknownWriteMessage) {
						t.Fatal(body)
					}
				}
			})
		}
	}
}

func TestManagedBindSSLNeedsExplicitGrantAndAuthorizedNode(t *testing.T) {
	for _, noGrant := range []bool{true, false} {
		admissions, operations := 0, 0
		h := bindTestHandler(t, func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == runtimePrefix+"/tools" {
				if noGrant {
					return bindResponse(200, bindCatalogBody("get_system_info")), nil
				}
				return bindResponse(200, bindCatalogBody("bind_ssl")), nil
			}
			if r.URL.Path == runtimePrefix+"/admit" {
				admissions++
				return bindResponse(403, `{"code":"MCP_FORBIDDEN","message":"Node not authorized","invocationId":"denied"}`), nil
			}
			operations++
			t.Error("forbidden binding reached API")
			return bindResponse(500, `{}`), nil
		})
		listed := bindRequest(h, "mcp_reader", `{"jsonrpc":"2.0","id":0,"method":"tools/list"}`)
		if strings.Contains(listed.Body.String(), `"name":"bind_ssl"`) == noGrant {
			t.Fatal("tool listing did not follow grant", listed.Body.String())
		}
		w := bindRequest(h, "mcp_reader", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"bind_ssl","arguments":{"website_id":42,"ssl_id":8,"nodeId":"7"}}}`)
		if !strings.Contains(w.Body.String(), "MCP_FORBIDDEN") || operations != 0 || admissions != 1 {
			t.Fatal("grant or node check bypassed", w.Body.String(), admissions, operations)
		}
	}
}

type bindRoundTripFunc func(*http.Request) (*http.Response, error)

func (f bindRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func bindResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

func bindTestHandler(t *testing.T, f bindRoundTripFunc) http.Handler {
	t.Helper()
	return newHandler(&Client{http: &http.Client{Transport: f}}, "v0.1.0-test")
}

func bindRequest(h http.Handler, token, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:18081/mcp", strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func bindCatalogBody(tool string) string {
	definition, ok := lookupTool(tool)
	if !ok {
		panic("invalid test tool: " + tool)
	}
	definition.definition.PolicyHash = PolicyHash(definition.definition)
	encoded, _ := json.Marshal(Catalog{ContractVersion: ContractVersion, Tools: []ToolDefinition{definition.definition}})
	return string(encoded)
}

func bindCompletionReply(r *http.Request) *http.Response {
	var completion struct {
		ErrorCode string `json:"errorCode"`
	}
	if json.NewDecoder(r.Body).Decode(&completion) != nil {
		return bindResponse(http.StatusBadRequest, `{}`)
	}
	if completion.ErrorCode != "" {
		return bindResponse(http.StatusOK, `{"invocationId":"fixture-tool-result"}`)
	}
	return bindResponse(http.StatusNoContent, "")
}

func bindAdmissionReply(id string) *http.Response {
	encoded, _ := json.Marshal(AdmissionResult{AdmissionID: id, ExpiresAt: time.Now().Add(350 * time.Second)})
	return bindResponse(http.StatusOK, string(encoded))
}
