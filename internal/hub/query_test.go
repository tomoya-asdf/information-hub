package hub

import (
	"encoding/json"
	"testing"
)

func TestQueryFiltersSortsAndAggregates(t *testing.T) {
	records := []Record{
		{ID: "a", Data: Object{"group": "A", "amount": json.Number("10.25"), "active": true}},
		{ID: "b", Data: Object{"group": "A", "amount": json.Number("2.75"), "active": true}},
		{ID: "c", Data: Object{"group": "B", "amount": json.Number("8"), "active": false}},
	}
	query := Query{Collection: "ledger", Filters: []Filter{{Field: "active", Op: "eq", Value: true}}, Sort: []Sort{{Field: "amount"}}, Limit: 1}
	if err := query.Validate(); err != nil {
		t.Fatal(err)
	}
	result := runQuery(query, records)
	if result.Total != 2 || len(result.Records) != 1 || result.Records[0].ID != "b" {
		t.Fatalf("unexpected records: %+v", result)
	}
	query.GroupBy = []string{"group"}
	query.Metrics = []Metric{{Op: "count", As: "count"}, {Op: "sum", Field: "amount", As: "sum"}, {Op: "avg", Field: "amount", As: "avg"}}
	result = runQuery(query, records)
	if len(result.Groups) != 1 || result.Groups[0]["sum"] != json.Number("13") || result.Groups[0]["avg"] != json.Number("6.5") || result.Groups[0]["count"] != 2 {
		t.Fatalf("unexpected groups: %+v", result.Groups)
	}
}

func TestStandardTemplatesDependenciesAndWorkflow(t *testing.T) {
	templates := StandardTemplates()
	if len(templates) != 7 {
		t.Fatalf("expected 7 templates, received %d", len(templates))
	}
	for _, template := range templates {
		t.Run(template.Slug, func(t *testing.T) {
			if err := validateTemplate(template.Bundle, template.Workflow); err != nil {
				t.Fatal(err)
			}
			if len(template.SetupSteps) == 0 {
				t.Fatal("missing template setup steps")
			}
			workflow, err := template.WorkflowJSON(WorkflowOptions{HubURL: "https://example.com"})
			if err != nil {
				t.Fatal(err)
			}
			if !json.Valid(workflow) {
				t.Fatal("invalid workflow JSON")
			}
		})
	}
}
