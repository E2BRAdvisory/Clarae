//go:build !js

package mcpserver

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const initializeBody = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`

func post(t *testing.T, url string, mutate func(*http.Request)) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(initializeBody))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if mutate != nil {
		mutate(req)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	_, _ = io.Copy(io.Discard, res.Body)
	return res
}

func TestHTTPEndToEnd(t *testing.T) {
	core := newFake(vaultA)
	core.put("aaaa", "hello.md", "hi")
	ts := httptest.NewServer(newTestServer(t, core, false).Handler())
	defer ts.Close()
	cl := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "1"}, nil)
	cs, err := cl.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: ts.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	if _, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "open_vault", Arguments: map[string]any{"vault": "Alpha"}}); err != nil {
		t.Fatal(err)
	}
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "read_file", Arguments: map[string]any{"path": "hello.md"}})
	if err != nil || res.IsError {
		t.Fatalf("read_file over HTTP: %v %v", err, res)
	}
	if tc, _ := res.Content[0].(*mcp.TextContent); !strings.Contains(tc.Text, "hi") {
		t.Fatalf("read_file = %v", res.Content)
	}
	if o := core.ownersOf("aaaa"); len(o) != 1 {
		t.Fatalf("owners = %v", o)
	}
	// DELETE ends the session: its vault is released.
	_ = cs.Close()
	eventually(t, "the vault of the closed HTTP session to be released", func() bool { return len(core.ownersOf("aaaa")) == 0 })
}

func TestHTTPRefusesWhatAWebPageSends(t *testing.T) {
	ts := httptest.NewServer(newTestServer(t, newFake(vaultA), false).Handler())
	defer ts.Close()
	url := ts.URL + "/mcp"

	if res := post(t, url, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("a plain request got %d", res.StatusCode)
	}
	for _, origin := range []string{"https://evil.example", "http://localhost:3000", "http://127.0.0.1:2309", "null"} {
		if res := post(t, url, func(r *http.Request) { r.Header.Set("Origin", origin) }); res.StatusCode != http.StatusForbidden {
			t.Errorf("Origin %q got %d, want 403", origin, res.StatusCode)
		}
	}
	for _, host := range []string{"evil.example", "evil.example:2309", "127.0.0.1.evil.example", "10.0.0.5:2309", "[2001:db8::1]:2309"} {
		if res := post(t, url, func(r *http.Request) { r.Host = host }); res.StatusCode != http.StatusForbidden {
			t.Errorf("Host %q got %d, want 403", host, res.StatusCode)
		}
	}
	for _, host := range []string{"localhost:2309", "127.0.0.1:2309", "[::1]:2309", "localhost"} {
		if res := post(t, url, func(r *http.Request) { r.Host = host }); res.StatusCode != http.StatusOK {
			t.Errorf("Host %q got %d, want 200", host, res.StatusCode)
		}
	}
	// A preflight and a GET from a page are refused too; other paths do not exist.
	for _, method := range []string{http.MethodOptions, http.MethodGet, http.MethodDelete} {
		req, _ := http.NewRequest(method, url, nil)
		req.Header.Set("Origin", "https://evil.example")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusForbidden {
			t.Errorf("%s with an Origin got %d, want 403", method, res.StatusCode)
		}
	}
	if res := post(t, ts.URL+"/other", nil); res.StatusCode != http.StatusNotFound {
		t.Errorf("/other got %d, want 404", res.StatusCode)
	}
}

func TestLoopbackHost(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost": true, "localhost:1": true, "LOCALHOST": false, "127.0.0.1": true, "127.0.0.1:2309": true, "127.1.2.3": true,
		"[::1]": true, "[::1]:2309": true, "::1": true, "0.0.0.0": false, "0.0.0.0:2309": false, "": false, "evil.com": false,
		"localhost.evil.com": false, "192.168.1.2": false, "[::]:80": false,
	} {
		if got := loopbackHost(host); got != want {
			t.Errorf("loopbackHost(%q) = %v, want %v", host, got, want)
		}
	}
}
