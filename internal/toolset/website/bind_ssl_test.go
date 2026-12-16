package website

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/1Panel-dev/mcp-1panel/internal/toolset/internal/testutil"
	"github.com/1Panel-dev/mcp-1panel/internal/toolset/shared"
)

const bindSite = `{"id":42,"type":"static","status":"Running","protocol":"HTTP","webSiteSSLId":0,"parentWebsiteID":0,"privateKey":"SECRET"}`
const bindDomains = `[{"id":1,"websiteId":42,"domain":"www.example.test","port":80,"ssl":false}]`
const bindCertificate = `{"id":8,"status":"ready","primaryDomain":"*.example.test","domains":"*.example.test","startDate":"2020-01-01T00:00:00Z","expireDate":"2099-01-01T00:00:00Z","privateKey":"SECRET","pem":"SECRET"}`
const bindBefore = `{"enable":false,"SSL":{"id":0,"privateKey":"SECRET"},"hsts":false,"hstsIncludeSubDomains":false,"http3":false}`
const bindAfter = `{"enable":true,"SSL":{"id":8,"privateKey":"SECRET","pem":"SECRET"},"httpConfig":"HTTPToHTTPS","SSLProtocol":["TLSv1.2","TLSv1.3"],"hsts":false,"hstsIncludeSubDomains":false,"http3":false,"algorithm":"backend-cipher"}`

func TestBindSSLUsesOriginalHTTPSAndReadsBackWithoutSecrets(t *testing.T) {
	for _, already := range []bool{false, true} {
		t.Run(map[bool]string{false: "first-binding", true: "already-bound"}[already], func(t *testing.T) {
			spec, _ := testutil.Lookup(Tools(), "bind_ssl")
			if spec.Definition.ReadOnly || spec.Definition.Risk != "write" || len(spec.Definition.Operations) != 5 {
				t.Fatal("write boundary changed")
			}
			var calls []string
			result, err := spec.Invoke(context.Background(), testutil.TransportFunc(func(_ context.Context, method, path string, body any) (json.RawMessage, error) {
				testutil.AssertOperation(t, spec, method, path, body)
				calls = append(calls, method+" "+path)
				switch len(calls) {
				case 1:
					if already {
						return json.RawMessage(strings.Replace(strings.Replace(bindSite, `"HTTP"`, `"HTTPS"`, 1), `"webSiteSSLId":0`, `"webSiteSSLId":8`, 1)), nil
					}
					return json.RawMessage(bindSite), nil
				case 2:
					return json.RawMessage(bindDomains), nil
				case 3:
					if already {
						// An existing association does not need write capabilities on older panels.
						return json.RawMessage(`{"enable":true,"SSL":{"id":8},"hsts":false,"http3":false}`), nil
					}
					return json.RawMessage(bindBefore), nil
				case 4:
					return json.RawMessage(bindCertificate), nil
				case 5:
					want := map[string]any{"websiteId": 42, "enable": true, "type": "existed", "websiteSSLId": 8, "httpConfig": "HTTPToHTTPS", "SSLProtocol": []string{"TLSv1.3", "TLSv1.2"}, "algorithm": "", "hsts": false, "hstsIncludeSubDomains": false, "http3": false}
					if !reflect.DeepEqual(body, want) {
						t.Fatal("ordinary HTTPS DTO changed", body)
					}
					return json.RawMessage(bindAfter), nil
				case 6:
					return json.RawMessage(bindAfter), nil
				}
				t.Fatal("unexpected API call")
				return nil, nil
			}), json.RawMessage(`{"website_id":42,"ssl_id":8,"nodeId":"7"}`))
			if err != nil {
				t.Fatal(err)
			}
			wantCalls := []string{"GET /websites/42", "GET /websites/domains/42", "GET /websites/42/https", "GET /websites/ssl/8"}
			status := "already_bound"
			if !already {
				wantCalls = append(wantCalls, "POST /websites/42/https", "GET /websites/42/https")
				status = "applied"
			}
			if !reflect.DeepEqual(calls, wantCalls) {
				t.Fatal(calls)
			}
			testutil.AssertQueryJSON(t, result, `{"websiteId":42,"websiteSSLId":8,"status":"`+status+`"}`)
		})
	}
}

func TestBindSSLRejectsUnsafeInputsBeforeAnyAPI(t *testing.T) {
	spec, _ := testutil.Lookup(Tools(), "bind_ssl")
	arguments := []string{`{}`, `null`, `[]`, `{"website_id":42}`, `{"ssl_id":8}`, `{"website_id":42,"ssl_id":8,"enable":false}`, `{"website_id":42,"ssl_id":8,"force":true}`, `{"website_id":42,"ssl_id":8,"nodeId":"../local"}`, `{"website_id":42,"ssl_id":8,"privateKey":"secret"}`}
	for _, key := range []string{"website_id", "ssl_id"} {
		for _, value := range []string{"0", "-1", "2147483648", "1.1", "true", `"8"`, "null"} {
			args := map[string]json.RawMessage{"website_id": json.RawMessage(`42`), "ssl_id": json.RawMessage(`8`)}
			args[key] = json.RawMessage(value)
			data, _ := json.Marshal(args)
			arguments = append(arguments, string(data))
		}
	}
	for _, args := range arguments {
		_, err := spec.Invoke(context.Background(), testutil.TransportFunc(func(context.Context, string, string, any) (json.RawMessage, error) {
			t.Fatal("invalid binding input reached transport", args)
			return nil, nil
		}), json.RawMessage(args))
		testutil.AssertQueryErrorCode(t, err, "MCP_INVALID_ARGUMENTS")
	}
}

func TestBindSSLPreconditionsAndReadbackFailuresNeverRepeatWrite(t *testing.T) {
	for _, tt := range []struct {
		name    string
		at      int
		reply   string
		failure error
		code    string
		unknown bool
	}{
		{name: "website-denied", at: 1, failure: &shared.ExecutionError{Code: "MCP_FORBIDDEN", HTTPStatus: 403}, code: "MCP_FORBIDDEN"},
		{name: "wrong-site", at: 1, reply: strings.Replace(bindSite, `"id":42`, `"id":43`, 1), code: "MCP_SCHEMA_MISMATCH"},
		{name: "missing-parent", at: 1, reply: strings.Replace(bindSite, `"parentWebsiteID":0,`, ``, 1), code: "MCP_SCHEMA_MISMATCH"},
		{name: "missing-binding", at: 1, reply: strings.Replace(bindSite, `"webSiteSSLId":0,`, ``, 1), code: "MCP_SCHEMA_MISMATCH"},
		{name: "proxy-site", at: 1, reply: strings.Replace(bindSite, `"static"`, `"proxy"`, 1), code: "MCP_CONFLICT"},
		{name: "stopped-site", at: 1, reply: strings.Replace(bindSite, `"Running"`, `"Stopped"`, 1), code: "MCP_CONFLICT"},
		{name: "other-certificate", at: 1, reply: strings.Replace(bindSite, `"webSiteSSLId":0`, `"webSiteSSLId":9`, 1), code: "MCP_CONFLICT"},
		{name: "domains-denied", at: 2, failure: &shared.ExecutionError{Code: "MCP_FORBIDDEN", HTTPStatus: 403}, code: "MCP_FORBIDDEN"},
		{name: "other-site-domain", at: 2, reply: strings.Replace(bindDomains, `"websiteId":42`, `"websiteId":43`, 1), code: "MCP_SCHEMA_MISMATCH"},
		{name: "empty-domains", at: 2, reply: `[]`, code: "MCP_SCHEMA_MISMATCH"},
		{name: "wildcard-site-domain", at: 2, reply: strings.Replace(bindDomains, "www.example.test", "*.example.test", 1), code: "MCP_SCHEMA_MISMATCH"},
		{name: "missing-https-state", at: 3, reply: `{}`, code: "MCP_SCHEMA_MISMATCH"},
		{name: "missing-hsts", at: 3, reply: strings.Replace(bindBefore, `"hsts":false,`, "", 1), code: "MCP_SCHEMA_MISMATCH"},
		{name: "older-panel", at: 3, reply: strings.Replace(bindBefore, `"hstsIncludeSubDomains":false,`, "", 1), code: "MCP_SCHEMA_MISMATCH"},
		{name: "missing-http3", at: 3, reply: strings.Replace(bindBefore, `"http3":false`, `"http3":null`, 1), code: "MCP_SCHEMA_MISMATCH"},
		{name: "state-changed", at: 3, reply: bindAfter, code: "MCP_CONFLICT"},
		{name: "certificate-denied", at: 4, failure: &shared.ExecutionError{Code: "MCP_FORBIDDEN", HTTPStatus: 403}, code: "MCP_FORBIDDEN"},
		{name: "wrong-certificate", at: 4, reply: strings.Replace(bindCertificate, `"id":8`, `"id":9`, 1), code: "MCP_SCHEMA_MISMATCH"},
		{name: "applying", at: 4, reply: strings.Replace(bindCertificate, "ready", "applying", 1), code: "MCP_CONFLICT"},
		{name: "expired", at: 4, reply: strings.Replace(bindCertificate, "2099-01-01", "2021-01-01", 1), code: "MCP_CONFLICT"},
		{name: "not-yet-valid", at: 4, reply: strings.Replace(bindCertificate, "2020-01-01", "2098-01-01", 1), code: "MCP_CONFLICT"},
		{name: "missing-expiry", at: 4, reply: strings.Replace(bindCertificate, `"expireDate":"2099-01-01T00:00:00Z",`, ``, 1), code: "MCP_CONFLICT"},
		{name: "domain-not-covered", at: 4, reply: strings.ReplaceAll(bindCertificate, "*.example.test", "other.example.test"), code: "MCP_CONFLICT"},
		{name: "write-denied", at: 5, failure: &shared.ExecutionError{Code: "MCP_FORBIDDEN", HTTPStatus: 403}, code: "MCP_FORBIDDEN"},
		{name: "write-disconnected", at: 5, failure: errors.New("SECRET"), code: "MCP_EXECUTION_FAILED", unknown: true},
		{name: "write-cancelled", at: 5, failure: context.Canceled, code: "MCP_EXECUTION_FAILED", unknown: true},
		{name: "write-server-error", at: 5, failure: &shared.ExecutionError{Code: "MCP_EXECUTION_FAILED", HTTPStatus: 500}, code: "MCP_EXECUTION_FAILED", unknown: true},
		{name: "write-malformed", at: 5, reply: `{`, code: "MCP_EXECUTION_FAILED", unknown: true},
		{name: "readback-denied", at: 6, failure: &shared.ExecutionError{Code: "MCP_FORBIDDEN", HTTPStatus: 403}, code: "MCP_EXECUTION_FAILED", unknown: true},
		{name: "readback-disconnected", at: 6, failure: errors.New("SECRET"), code: "MCP_EXECUTION_FAILED", unknown: true},
		{name: "readback-empty", at: 6, reply: `{}`, code: "MCP_EXECUTION_FAILED", unknown: true},
		{name: "readback-wrong-certificate", at: 6, reply: strings.Replace(bindAfter, `"id":8`, `"id":9`, 1), code: "MCP_EXECUTION_FAILED", unknown: true},
		{name: "readback-wrong-policy", at: 6, reply: strings.Replace(bindAfter, "HTTPToHTTPS", "HTTPAlso", 1), code: "MCP_EXECUTION_FAILED", unknown: true},
		{name: "readback-missing-hsts", at: 6, reply: strings.Replace(bindAfter, `"hsts":false,`, ``, 1), code: "MCP_EXECUTION_FAILED", unknown: true},
		{name: "readback-missing-hsts-subdomains", at: 6, reply: strings.Replace(bindAfter, `"hstsIncludeSubDomains":false,`, "", 1), code: "MCP_EXECUTION_FAILED", unknown: true},
		{name: "readback-hsts-enabled", at: 6, reply: strings.Replace(bindAfter, `"hsts":false`, `"hsts":true`, 1), code: "MCP_EXECUTION_FAILED", unknown: true},
		{name: "readback-http3-enabled", at: 6, reply: strings.Replace(bindAfter, `"http3":false`, `"http3":true`, 1), code: "MCP_EXECUTION_FAILED", unknown: true},
		{name: "readback-incomplete-tls", at: 6, reply: strings.Replace(bindAfter, `["TLSv1.2","TLSv1.3"]`, `["TLSv1.2"]`, 1), code: "MCP_EXECUTION_FAILED", unknown: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			spec, _ := testutil.Lookup(Tools(), "bind_ssl")
			calls, writes := 0, 0
			result, err := spec.Invoke(context.Background(), testutil.TransportFunc(func(_ context.Context, method, path string, body any) (json.RawMessage, error) {
				testutil.AssertOperation(t, spec, method, path, body)
				calls++
				if method == "POST" {
					writes++
				}
				if calls == tt.at {
					return json.RawMessage(tt.reply), tt.failure
				}
				return json.RawMessage([]string{bindSite, bindDomains, bindBefore, bindCertificate, bindAfter, bindAfter}[calls-1]), nil
			}), json.RawMessage(`{"website_id":42,"ssl_id":8}`))
			testutil.AssertQueryErrorCode(t, err, tt.code)
			wantWrites := 0
			if tt.at >= 5 {
				wantWrites = 1
			}
			var failure *shared.ExecutionError
			if result != nil || calls != tt.at || writes != wantWrites || strings.Contains(err.Error(), "SECRET") || !errors.As(err, &failure) || shared.IsUnknownWriteMessage(failure.Message) != tt.unknown {
				t.Fatalf("failure escaped boundary: calls=%d writes=%d result=%s err=%v", calls, writes, result, err)
			}
		})
	}
}

func TestBindSSLCertificateMetadataUsesConcreteASCIIDomainsAndValidity(t *testing.T) {
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name, certificateDomain, websiteDomain string
		want                                   bool
	}{
		{"exact", "example.test", "example.test", true},
		{"case-and-trailing-dot", "EXAMPLE.TEST.", "Example.Test.", true},
		{"wildcard-one-label", "*.example.test", "www.example.test", true},
		{"wildcard-does-not-cover-root", "*.example.test", "example.test", false},
		{"wildcard-does-not-cover-deep", "*.example.test", "a.b.example.test", false},
		{"partial-wildcard", "w*.example.test", "www.example.test", false},
		{"wildcard-site", "*.example.test", "*.example.test", false},
		{"punycode", "xn--bcher-kva.example", "xn--bcher-kva.example", true},
		{"unicode", "bücher.example", "bücher.example", false},
		{"ip", "192.0.2.1", "192.0.2.1", false},
		{"uri", "https://example.test", "example.test", false},
		{"space", "example.test", "example.test ", false},
		{"empty-label", "example..test", "example..test", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := shared.SSLMetadata{Status: "ready", PrimaryDomain: tt.certificateDomain, StartDate: "2020-01-01T00:00:00Z", ExpireDate: "2040-01-01T00:00:00Z"}
			domains := []websiteDomainMetadata{{Domain: tt.websiteDomain}}
			got := bindingDNSName(tt.websiteDomain, false) && bindingCertificate(c, domains, now)
			if got != tt.want {
				t.Fatalf("metadata coverage=%t", got)
			}
		})
	}
}

func TestBindSSLCertificateWithIPAddresses(t *testing.T) {
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	domains := []websiteDomainMetadata{{Domain: "example.test"}, {Domain: "www.example.test"}}
	for _, tt := range []struct {
		name, primary, extra string
		want                 bool
	}{
		{"mixed-ipv4-ipv6", "example.test", "192.0.2.1, *.example.test, 2001:db8::1", true},
		{"ip-first", "192.0.2.1", "example.test,www.example.test", true},
		{"ip-only", "192.0.2.1", "2001:db8::1", false},
		{"partially-covered", "example.test", "192.0.2.1", false},
		{"malformed-name", "example.test", "www.example.test,not:a:valid:ip", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := shared.SSLMetadata{Status: "ready", PrimaryDomain: tt.primary, Domains: tt.extra, StartDate: "2020-01-01T00:00:00Z", ExpireDate: "2040-01-01T00:00:00Z"}
			if got := bindingCertificate(c, domains, now); got != tt.want {
				t.Fatalf("metadata coverage=%t, want %t", got, tt.want)
			}
		})
	}
}

func TestBindSSLManifestKeepsOriginalHTTPSWriteNarrow(t *testing.T) {
	spec, _ := testutil.Lookup(Tools(), "bind_ssl")
	write := spec.Definition.Operations[4]
	body := map[string]any{"websiteId": float64(42), "enable": true, "type": "existed", "websiteSSLId": float64(8), "httpConfig": "HTTPToHTTPS", "SSLProtocol": []any{"TLSv1.3", "TLSv1.2"}, "algorithm": "", "hsts": false, "hstsIncludeSubDomains": false, "http3": false}
	if !shared.ValidValue(write.BodySchema, body) {
		t.Fatal("ordinary HTTPS request rejected")
	}
	for _, field := range []string{"enable", "type", "httpConfig", "hsts", "http3", "privateKey", "action"} {
		changed := map[string]any{}
		for key, value := range body {
			changed[key] = value
		}
		switch field {
		case "enable":
			changed[field] = false
		case "type":
			changed[field] = "manual"
		case "httpConfig":
			changed[field] = "HTTPAlso"
		case "hsts", "http3":
			changed[field] = true
		default:
			changed[field] = "SECRET"
		}
		if shared.ValidValue(write.BodySchema, changed) {
			t.Fatal("write schema expanded", field)
		}
	}
	for _, op := range spec.Definition.Operations {
		for _, field := range op.ResponseFields {
			if strings.Contains(field, "privateKey") || strings.Contains(field, "pem") || strings.Contains(field, "safeBinding") {
				t.Fatal("unsafe response projection", field)
			}
		}
	}
}
