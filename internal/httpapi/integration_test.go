package httpapi_test

import (
	"bytes"
	"context"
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
	"information-hub/internal/db"
	"information-hub/internal/httpapi"
	"information-hub/internal/hub"
)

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
}
