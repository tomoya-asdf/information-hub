package httpapi_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"information-hub/internal/db"
	"information-hub/internal/httpapi"
	"information-hub/internal/hub"
)

type mcpTestBearer struct{ token string }

func (a mcpTestBearer) RoundTrip(r *http.Request) (*http.Response, error) {
	request := r.Clone(r.Context())
	request.Header.Set("Authorization", "Bearer "+a.token)
	return http.DefaultTransport.RoundTrip(request)
}

func TestWorkspaceIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is required for PostgreSQL integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(context.Background())
	schema := "hub_test_" + hub.Token()[:16]
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(context.Background(), "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE")
	separator := "?"
	if strings.Contains(dsn, "?") {
		separator = "&"
	}
	pool, err := db.Open(ctx, dsn+separator+"search_path="+schema)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store := &hub.Store{Pool: pool}
	outbound := hub.NewOutbound("127.0.0.1")
	bootstrap := strings.Repeat("t", 64)
	shortcuts := httpapi.IPhoneShortcutLinks{
		Direct: "https://www.icloud.com/shortcuts/11111111111111111111111111111111",
		N8N:    "https://www.icloud.com/shortcuts/22222222222222222222222222222222",
	}
	server := httptest.NewServer(httpapi.New(store, outbound, httpapi.Config{BootstrapToken: bootstrap, IPhoneShortcuts: shortcuts}))
	defer server.Close()
	workerContext, stopWorker := context.WithCancel(ctx)
	workerDone := make(chan struct{})
	go func() { defer close(workerDone); store.Dispatch(workerContext, outbound) }()
	defer func() { stopWorker(); <-workerDone }()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar, Timeout: 8 * time.Second}

	request := func(method, path string, input any, expected int, output any, key string) {
		t.Helper()
		var body io.Reader
		if input != nil {
			data, err := json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
			body = bytes.NewReader(data)
		}
		req, err := http.NewRequestWithContext(ctx, method, server.URL+"/api/v1"+path, body)
		if err != nil {
			t.Fatal(err)
		}
		if input != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		response, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != expected {
			data, _ := io.ReadAll(response.Body)
			t.Fatalf("%s %s returned %d, expected %d: %s", method, path, response.StatusCode, expected, data)
		}
		if output != nil {
			if err := json.NewDecoder(response.Body).Decode(output); err != nil {
				t.Fatal(err)
			}
		}
	}
	must := func(method, path string, input any, expected int, output any) {
		t.Helper()
		request(method, path, input, expected, output, "")
	}
	must("GET", "/collections", nil, 401, nil)
	must("POST", "/setup", hub.Object{"email": "owner@example.com", "password": "integration-password", "token": "wrong"}, 403, nil)
	must("POST", "/setup", hub.Object{"email": "owner@example.com", "password": "integration-password", "token": bootstrap}, 201, nil)
	must("POST", "/setup", hub.Object{"email": "extra@example.com", "password": "integration-password", "token": bootstrap}, 409, nil)
	must("GET", "/collections", nil, 200, nil)
	var templates []struct {
		Slug          string
		ShortcutLinks *httpapi.IPhoneShortcutLinks
	}
	must("GET", "/templates", nil, 200, &templates)
	foundIPhone := false
	for _, template := range templates {
		if template.Slug == "iphone-events" {
			foundIPhone = template.ShortcutLinks != nil && *template.ShortcutLinks == shortcuts
		} else if template.ShortcutLinks != nil {
			t.Fatalf("unexpected iPhone shortcut links for %q", template.Slug)
		}
	}
	if !foundIPhone {
		t.Fatal("missing configured shortcuts on the iPhone events template")
	}
	var viewer hub.APIKey
	must("POST", "/api-keys", hub.APIKey{Name: "reader", Role: "viewer"}, 201, &viewer)
	request("POST", "/collections", hub.Object{}, 403, nil, viewer.Token)
	request("GET", "/api-keys", nil, 403, nil, viewer.Token)
	request("GET", "/export", nil, 403, nil, viewer.Token)
	recordSchema := hub.Object{"type": "object", "properties": hub.Object{"title": hub.Object{"type": "string"}, "ext": hub.Object{"type": "string"}}, "required": []string{"title", "ext"}}
	projects := hub.CollectionInput{Slug: "projects", Name: "Projects", Definition: hub.Definition{Schema: recordSchema, Unique: [][]string{{"ext"}}}}
	must("POST", "/collections", projects, 201, nil)
	projectRecord := func(title, ext string) hub.RecordInput {
		return hub.RecordInput{Data: hub.Object{"title": title, "ext": ext}}
	}

	events := make(chan hub.Event, 10)
	webhook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var event hub.Event
		if r.Header.Get("X-Information-Hub-Signature") == "" || json.NewDecoder(r.Body).Decode(&event) != nil {
			w.WriteHeader(400)
			return
		}
		events <- event
		w.WriteHeader(204)
	}))
	defer webhook.Close()
	must("POST", "/webhooks", hub.Webhook{Name: "test", URL: webhook.URL, Collection: "projects"}, 201, nil)
	var first, second hub.Record
	must("POST", "/collections/projects/records", projectRecord("Movie", "ext-1"), 201, &first)
	must("POST", "/collections/projects/records", projectRecord("Duplicate", "ext-1"), 409, nil)
	upsert := projectRecord("New Movie", "ext-1")
	upsert.Match = []string{"ext"}
	must("POST", "/collections/projects/upsert", upsert, 200, &second)
	if first.ID != second.ID || second.Revision != first.Revision+1 {
		t.Fatalf("unexpected upsert: %+v", second)
	}
	stale := projectRecord("Old title", "ext-1")
	stale.Revision = first.Revision
	must("PUT", "/collections/projects/records/"+first.ID, stale, 409, nil)
	must("POST", "/collections/projects/batch", hub.Object{"operations": []hub.Operation{
		{Action: "create", RecordInput: projectRecord("Should roll back", "ext-2")},
		{Action: "create", RecordInput: projectRecord("Conflict", "ext-1")},
	}}, 409, nil)
	var query hub.QueryResult
	must("GET", "/search?q=movie", nil, 200, &query)
	if query.Total != 1 || len(query.Records) != 1 || query.Records[0].Data["title"] != "New Movie" {
		t.Fatalf("unexpected search: %+v", query)
	}
	must("GET", "/collections/projects/records", nil, 200, &query)
	if query.Total != 1 {
		t.Fatalf("batch failed to roll back: %+v", query)
	}
	projects.Unique = [][]string{{"ext"}, {"title"}}
	var updated hub.Collection
	must("PUT", "/collections/projects", projects, 200, &updated)
	if updated.Version != 2 {
		t.Fatalf("schema version: %d", updated.Version)
	}
	var versions []hub.Version
	must("GET", "/collections/projects/versions", nil, 200, &versions)
	if len(versions) != 2 {
		t.Fatalf("expected version history: %+v", versions)
	}

	tasks := hub.CollectionInput{Slug: "tasks", Name: "Tasks", Definition: hub.Definition{Schema: hub.Object{"type": "object", "properties": hub.Object{"project": hub.Object{"type": "string"}}}, Relations: []hub.Relation{{Field: "project", Collection: "projects"}}}}
	must("POST", "/collections", tasks, 201, nil)
	must("POST", "/collections/tasks/records", hub.RecordInput{Data: hub.Object{"project": "missing"}}, 409, nil)
	must("POST", "/collections/tasks/records", hub.RecordInput{Data: hub.Object{"project": first.ID}}, 201, nil)
	must("DELETE", "/collections/projects/records/"+first.ID, nil, 409, nil)
	must("POST", "/templates/owntracks/install", nil, 204, nil)
	must("POST", "/templates/owntracks/install", nil, 204, nil)
	var workflow json.RawMessage
	must("GET", "/templates/owntracks/workflow", nil, 200, &workflow)
	if !bytes.Contains(workflow, []byte(server.URL+"/api/v1/collections/owntracks/upsert")) {
		t.Fatalf("workflow does not use the information-hub URL: %s", workflow)
	}
	if !bytes.Contains(workflow, []byte(`"authentication":"basicAuth"`)) {
		t.Fatalf("OwnTracks requires an HTTP Basic Auth webhook: %s", workflow)
	}
	must("GET", "/templates/rss-items/workflow?sourceUrl=https%3A%2F%2Ffeeds.example.com%2Fnews.xml&intervalMinutes=12", nil, 200, &workflow)
	if !bytes.Contains(workflow, []byte(`"url":"https://feeds.example.com/news.xml"`)) ||
		!bytes.Contains(workflow, []byte(`"minutesInterval":12`)) {
		t.Fatalf("RSS workflow does not use the requested settings: %s", workflow)
	}
	must("GET", "/templates/http-monitor/workflow?intervalMinutes=60", nil, 400, nil)
	for source, trigger := range map[string]string{"gmail": "gmailTrigger", "imap": "emailReadImap"} {
		must("GET", "/templates/mail-events/workflow?mailSource="+source, nil, 200, &workflow)
		if !bytes.Contains(workflow, []byte(`"type":"n8n-nodes-base.`+trigger+`"`)) {
			t.Fatalf("missing %s trigger in the mail workflow: %s", trigger, workflow)
		}
	}
	must("GET", "/templates/mail-events/workflow?mailSource=unknown", nil, 400, nil)
	n8n := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/workflows" || r.Header.Get("X-N8N-API-KEY") != "one-time-test-key" {
			w.WriteHeader(401)
			return
		}
		if r.Method == "POST" {
			var workflow struct {
				Name        string
				Nodes       json.RawMessage
				Connections json.RawMessage
			}
			if json.NewDecoder(r.Body).Decode(&workflow) != nil || workflow.Nodes == nil || workflow.Connections == nil {
				w.WriteHeader(400)
				return
			}
			if strings.HasSuffix(workflow.Name, "HTTP 監視") &&
				(!bytes.Contains(workflow.Nodes, []byte(`"url":"https://status.example.com/health"`)) ||
					!bytes.Contains(workflow.Nodes, []byte(`"minutesInterval":15`))) {
				w.WriteHeader(400)
				return
			}
			w.WriteHeader(201)
			io.WriteString(w, `{"id":"workflow-test"}`)
			return
		}
		io.WriteString(w, `{"data":[]}`)
	}))
	defer n8n.Close()
	must("PUT", "/integrations/n8n", hub.Settings{N8NURL: n8n.URL}, 204, nil)
	must("POST", "/integrations/n8n/test", hub.Object{"apiKey": "one-time-test-key"}, 200, nil)
	must("POST", "/integrations/n8n/workflows/owntracks", hub.Object{"apiKey": "one-time-test-key", "hubUrl": "https://hub.example.com"}, 201, nil)
	must("POST", "/integrations/n8n/workflows/http-monitor", hub.Object{
		"apiKey": "one-time-test-key", "hubUrl": "https://hub.example.com",
		"sourceUrl": "https://status.example.com/health", "intervalMinutes": 15,
	}, 201, nil)
	var history struct {
		Cursor int64
		Events []hub.Event
	}
	must("GET", "/events/history?after=0", nil, 200, &history)
	if len(history.Events) != 3 || history.Events[0].RecordID != first.ID {
		t.Fatalf("unexpected history: %+v", history)
	}
	select {
	case event := <-events:
		if event.RecordID != first.ID {
			t.Fatalf("webhook: %+v", event)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("webhook was not delivered")
	}
	var partial hub.Bundle
	must("GET", "/export?section=collections", nil, 200, &partial)
	if len(partial.Collections) == 0 || len(partial.Pages)+len(partial.Queries)+len(partial.Data) != 0 || partial.Settings != nil {
		t.Fatalf("unexpected partial export: %+v", partial)
	}
	must("GET", "/export?section=bad", nil, 400, nil)
	must("PUT", "/order/collections", hub.Object{"slugs": []string{"missing"}}, 409, nil)
	slugs := []string{}
	for i := len(partial.Collections) - 1; i >= 0; i-- {
		slugs = append(slugs, partial.Collections[i].Slug)
	}
	must("PUT", "/order/collections", hub.Object{"slugs": slugs}, 204, nil)
	var ordered []hub.Collection
	must("GET", "/collections", nil, 200, &ordered)
	for i, c := range ordered {
		if c.Slug != slugs[i] {
			t.Fatal("display order not saved")
		}
	}
	var bundle json.RawMessage
	must("GET", "/export?data=true", nil, 200, &bundle)
	if bytes.Contains(bundle, []byte(viewer.Token)) || bytes.Contains(bundle, []byte(webhook.URL)) || bytes.Contains(bundle, []byte("one-time-test-key")) || !bytes.Contains(bundle, []byte("New Movie")) {
		t.Fatalf("unexpected export: %s", bundle)
	}
	must("POST", "/import?replace=true", bundle, 204, nil)
	duplicates := hub.CollectionInput{Slug: "duplicates", Name: "Duplicates", Definition: hub.Definition{Schema: recordSchema}}
	must("POST", "/collections", duplicates, 201, nil)
	must("POST", "/collections/duplicates/records", projectRecord("First", "same"), 201, nil)
	must("POST", "/collections/duplicates/records", projectRecord("Second", "same"), 201, nil)
	var report hub.DeduplicationResult
	must("POST", "/collections/duplicates/deduplicate", hub.Deduplication{Fields: []string{"ext"}}, 200, &report)
	if report.Matches != 1 || report.Deleted != 0 {
		t.Fatalf("unexpected deduplication preview: %+v", report)
	}
	must("POST", "/collections/duplicates/deduplicate", hub.Deduplication{Fields: []string{"ext"}, Apply: true}, 200, &report)
	if report.Matches != 1 || report.Deleted != 1 {
		t.Fatalf("unexpected deduplication result: %+v", report)
	}
	stream, err := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/v1/events?after=0", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(stream)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	reader := make([]byte, 29)
	if _, err := io.ReadFull(response.Body, reader); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != 200 || !bytes.Contains(reader, []byte("event: ready")) {
		t.Fatal(fmt.Sprintf("unexpected SSE headers or payload: %s", reader))
	}
	t.Run("MCP access and protocol", func(t *testing.T) {
		collection := func(slug string) hub.CollectionInput {
			return hub.CollectionInput{Slug: slug, Name: slug, Definition: hub.Definition{
				Schema: hub.Object{"type": "object", "properties": hub.Object{"text": hub.Object{"type": "string"}}},
			}}
		}
		for _, slug := range []string{"mcp-allowed", "mcp-hidden"} {
			if _, err := store.SaveCollection(ctx, "test", "", collection(slug)); err != nil {
				t.Fatal(err)
			}
			_, err := store.Batch(ctx, "test", slug, []hub.Operation{{
				Action: "create", RecordInput: hub.RecordInput{ID: "fixture", Data: hub.Object{"text": "mcp-scope-fixture"}},
			}})
			if err != nil {
				t.Fatal(err)
			}
		}
		// Keep the general REST fixture's collection and event expectations independent.
		defer func() {
			for _, slug := range []string{"mcp-allowed", "mcp-hidden"} {
				if err := store.DeleteCollection(ctx, "test", slug); err != nil {
					t.Error(err)
				}
			}
		}()
		mcpPost := func(origin, token string, expected int) {
			t.Helper()
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/mcp", strings.NewReader(
				`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Accept", "application/json, text/event-stream")
			req.Header.Set("Content-Type", "application/json")
			if origin != "" {
				req.Header.Set("Origin", origin)
			}
			if token != "" {
				req.Header.Set("Authorization", "Bearer "+token)
			}
			response, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.StatusCode != expected {
				t.Fatalf("MCP HTTP response = %d, expected %d", response.StatusCode, expected)
			}
		}
		mcpPost("", "", 404)
		must("PUT", "/mcp", hub.Object{"enabled": true, "maxItems": 1, "disabledTools": []string{"hub_delete_record"}}, 204, nil)
		mcpPost("", "", 401)
		var issued struct{ ID, Token string }
		must("POST", "/mcp/tokens", hub.Object{"label": "read fixture", "tools": []string{"hub_search_records", "hub_query_records", "hub_delete_record"},
			"collections": []string{"mcp-allowed"}}, 201, &issued)
		mcpPost("https://untrusted.example", issued.Token, 403)
		mcpPost("", issued.Token, 200)
		httpClient := &http.Client{Transport: mcpTestBearer{issued.Token}}
		rpc := mcp.NewClient(&mcp.Implementation{Name: "information-hub-test", Version: "1"}, nil)
		session, err := rpc.Connect(ctx, &mcp.StreamableClientTransport{HTTPClient: httpClient, Endpoint: server.URL + "/mcp"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer session.Close()
		tools, err := session.ListTools(ctx, &mcp.ListToolsParams{})
		if err != nil || len(tools.Tools) != 2 {
			t.Fatalf("unexpected tools: %v, %v", tools, err)
		}
		search, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "hub_search_records", Arguments: hub.Object{"text": "mcp-scope-fixture"}})
		if err != nil || search.IsError {
			t.Fatalf("search failed: %v, %v", search, err)
		}
		raw, err := json.Marshal(search.StructuredContent)
		if err != nil || !bytes.Contains(raw, []byte("mcp-allowed")) || bytes.Contains(raw, []byte("mcp-hidden")) || !bytes.Contains(raw, []byte(`"total":1`)) {
			t.Fatalf("unexpected scoped response: %s, %v", raw, err)
		}
		for _, args := range []hub.Object{{"collection": "mcp-allowed", "joins": []hub.Join{{Collection: "mcp-hidden", Foreign: "$id", Local: "ref", As: "secret"}}}, {"collection": "mcp-hidden"}, {"collection": "mcp-allowed", "limit": 2}} {
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "hub_query_records", Arguments: args})
			if err != nil || !result.IsError {
				t.Fatalf("expected tool error: %v, %v", result, err)
			}
		}
		change := hub.Object{"label": "changed", "tools": []string{"hub_search_records"}, "collections": []string{"missing-collection"}}
		must("PUT", "/mcp/tokens/"+issued.ID, change, 400, nil)
		change["collections"] = []string{"mcp-hidden"}
		must("PUT", "/mcp/tokens/"+issued.ID, change, 204, nil)
		tools, err = session.ListTools(ctx, &mcp.ListToolsParams{})
		if err != nil || len(tools.Tools) != 1 || tools.Tools[0].Name != "hub_search_records" {
			t.Fatalf("updated tools: %+v %v", tools, err)
		}
		search, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "hub_search_records", Arguments: hub.Object{"text": "mcp-scope-fixture"}})
		if err != nil {
			t.Fatal(err)
		}
		raw, err = json.Marshal(search)
		if err != nil || !bytes.Contains(raw, []byte("mcp-hidden")) || bytes.Contains(raw, []byte("mcp-allowed")) {
			t.Fatal("updated scope not applied")
		}
		must("DELETE", "/mcp/tokens/"+issued.ID, nil, 204, nil)
		mcpPost("", issued.Token, 401)
	})
	t.Run("designer", func(t *testing.T) {
		obj := func(s string) hub.Object {
			var v hub.Object
			if err := json.Unmarshal([]byte(s), &v); err != nil {
				t.Fatal(err)
			}
			return v
		}
		must("POST", "/collections", obj(`{"slug":"parent","name":"Parent","schema":{"type":"object","properties":{"name":{"type":"string"}}}}`), 201, nil)
		must("POST", "/collections", obj(`{"slug":"child","name":"Child","relations":[{"field":"ref","collection":"parent","one":true,"onUpdate":{"copy":"name"},"onDelete":"cascade"}],"schema":{"type":"object","properties":{"ref":{"type":"string"},"copy":{"type":"string"},"amount":{"type":"number","x-validate":"row.amount > 0"},"total":{"type":"number","x-formula":"row.amount * 2"}}}}`), 201, nil)
		batch := obj(`{"changes":[{"collection":"parent","id":"p","action":"create","data":{"name":"Tokyo"}},{"collection":"child","id":"c","action":"create","data":{"ref":"p","amount":3,"at":"2027-01-01T16:00:00Z"}}]}`)
		request("POST", "/transaction", batch, 403, nil, viewer.Token)
		must("POST", "/transaction", batch, 200, nil)
		must("POST", "/collections/child/records", obj(`{"id":"dup","data":{"ref":"p","amount":1}}`), 409, nil)
		must("POST", "/transaction", obj(`{"changes":[{"collection":"parent","id":"rollback","action":"create","data":{}},{"collection":"child","action":"create","data":{"amount":0}}]}`), 400, nil)
		must("GET", "/collections/parent/records/rollback", nil, 404, nil)
		must("PUT", "/collections/parent/records/p", obj(`{"data":{"name":"New"}}`), 200, nil)
		var qr hub.QueryResult
		must("POST", "/query", obj(`{"collection":"child","joins":[{"collection":"parent","local":"ref","foreign":"$id","as":"customer"}],"columns":[{"as":"city","expr":"row.customer.name.toUpperCase()"}],"params":{"min":4},"where":"row.total > params.min && row.city === 'NEW'","filters":[{"field":"at","op":"dateRange","value":{"preset":"day","day":"2027-01-02","timezone":"Asia/Tokyo"}}]}`), 200, &qr)
		if len(qr.Records) != 1 || qr.Records[0].Data["copy"] != "New" {
			t.Fatalf("join: %+v", qr)
		}
		must("POST", "/query", obj(`{"collection":"child","groupBy":["ref"],"pivot":"copy","metrics":[{"field":"total","op":"sum","as":"v"}]}`), 200, &qr)
		if len(qr.Groups) != 1 || len(qr.Groups[0]) != 2 {
			t.Fatalf("pivot: %+v", qr)
		}
		must("PUT", "/queries/bump", obj(`{"name":"Bump","slug":"bump","query":{"collection":"child","mutation":{"action":"update","values":[{"as":"amount","expr":"row.amount + params.increase"}]}}}`), 204, nil)
		request("POST", "/queries/bump/apply", obj(`{"action":"update"}`), 403, nil, viewer.Token)
		must("POST", "/queries/bump/apply", obj(`{"action":"update","params":{"increase":1},"preview":{"query":{"collection":"child","mutation":{"action":"update","values":[{"as":"amount","expr":"row.amount + params.increase"}]}},"revisions":{"c":1}}}`), 409, nil)
		must("POST", "/queries/bump/apply", obj(`{"action":"update","params":{"increase":1}}`), 200, nil)
		var child hub.Record
		must("GET", "/collections/child/records/c", nil, 200, &child)
		if child.Data["total"] != float64(8) {
			t.Fatalf("formula: %v", child)
		}
		must("DELETE", "/collections/parent/records/p", nil, 204, nil)
		must("GET", "/collections/child/records/c", nil, 404, nil)
	})
	t.Run("attachment, range, sources and layouts", func(t *testing.T) {
		id := "test-attachment-0123456789"
		path := "/uploads/" + id
		start := hub.Object{"name": "document.bin", "size": hub.PartSize + 3}
		request("POST", path, start, 403, nil, viewer.Token)
		must("POST", path, start, 200, nil)
		send := func(index int, data []byte, status int) {
			sum := sha256.Sum256(data)
			req, e := http.NewRequest("PUT", fmt.Sprintf("%s/api/v1%s/%d?sha256=%x", server.URL, path, index, sum), bytes.NewReader(data))
			if e != nil {
				t.Fatal(e)
			}
			res, e := client.Do(req)
			if e != nil {
				t.Fatal(e)
			}
			defer res.Body.Close()
			if res.StatusCode != status {
				t.Fatalf("part %d: %d", index, res.StatusCode)
			}
		}
		send(1, []byte("xyz"), 204)
		send(1, []byte("xyz"), 204)
		send(1, []byte("bad"), 409)
		send(2, []byte("bad"), 400)
		must("POST", path+"/complete", nil, 409, nil)
		var upload hub.Upload
		must("POST", path, start, 200, &upload)
		if len(upload.Parts) != 1 || upload.Parts[1] == "" {
			t.Fatalf("resume: %+v", upload)
		}
		send(0, bytes.Repeat([]byte("a"), hub.PartSize), 204)
		var file hub.File
		must("POST", path+"/complete", nil, 200, &file)
		must("POST", path+"/complete", nil, 200, nil)
		req, _ := http.NewRequest("GET", server.URL+"/api/v1/files/"+id, nil)
		req.Header.Set("Range", "bytes=1048575-1048577")
		res, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		content, _ := io.ReadAll(res.Body)
		if res.StatusCode != 206 || string(content) != "axy" {
			t.Fatalf("range %d, %d", res.StatusCode, len(content))
		}
		must("POST", "/collections", hub.Object{"slug": "media", "name": "media", "schema": hub.Object{"type": "object", "properties": hub.Object{"doc": hub.Object{"type": "object", "x-attachment": "file"}, "cover": hub.Object{"type": "object", "x-attachment": "image"}}}}, 201, nil)
		must("POST", "/collections/media/records", hub.Object{"data": hub.Object{"doc": file}}, 201, nil)
		must("POST", "/collections/media/records", hub.Object{"data": hub.Object{"cover": file}}, 400, nil)
		id = "source-attachment-987654321"
		path = "/uploads/" + id
		csv := []byte("title,price\nbook,200\nother,100")
		must("POST", path, hub.Object{"name": "prices.csv", "size": len(csv)}, 200, nil)
		send(0, csv, 204)
		must("POST", path+"/complete", nil, 200, nil)
		must("PUT", "/sources/prices", hub.Object{"fileId": id, "format": "csv"}, 204, nil)
		must("PUT", "/sources/unsafe", hub.Object{"url": "http://localhost", "format": "json"}, 400, nil)
		var result hub.QueryResult
		must("POST", "/query", hub.Object{"collection": "@prices", "where": "Number(row.price) >= 200"}, 200, &result)
		if result.Total != 1 || result.Records[0].Data["title"] != "book" {
			t.Fatal("csv filter")
		}
		must("POST", "/query", hub.Object{"collection": "@prices", "mutation": hub.Object{"action": "delete"}}, 400, nil)
		config, _ := json.Marshal(hub.Object{"live": hub.Object{"format": "postgres", "dsn": dsn, "table": "collections", "schema": schema}})
		t.Setenv("HUB_DATA_SOURCES", string(config))
		must("POST", "/query", hub.Object{"collection": "@live", "where": "row.slug === 'media'"}, 200, &result)
		if result.Total != 1 {
			t.Fatal("postgres source")
		}
		must("PUT", "/pages/cycle", hub.Object{"name": "cycle", "widgets": []any{hub.Object{"type": "tabs", "id": "loop", "w": 2, "h": 2, "options": hub.Object{"children": []string{"loop"}}}}}, 400, nil)
		must("DELETE", "/sources/prices", nil, 204, nil)
	})
}
