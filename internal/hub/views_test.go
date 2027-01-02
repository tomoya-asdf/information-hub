package hub

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestIntervalAndViews(t *testing.T) {
	opts := Object{"preset": "range", "day": "2024-01-01", "end": "2024-01-02", "timezone": "Asia/Tokyo"}
	b, ok := relativeDateBounds(opts, time.Now())
	if !ok || b.matches("2023-12-31T14:59:59Z") || !b.matches("2023-12-31T15:00:00Z") || !b.matches("2024-01-02T14:59:59Z") || b.matches("2024-01-02T15:00:00Z") {
		t.Fatal("inclusive local calendar interval")
	}
	opts["end"] = "2023-12-31"
	if _, ok = relativeDateBounds(opts, time.Now()); ok {
		t.Fatal("reversed interval")
	}
	out, err := Evaluate(context.Background(), Evaluation{Expressions: map[string]string{
		"day":   `hub.weekday("2023-12-31T15:00:00Z","Asia/Tokyo")`,
		"hour":  `hub.hour("2023-12-31T15:00:00Z","Asia/Tokyo")`,
		"month": `"2024-01-01".slice(0,7)`,
	}})
	if err != nil || out.Values["day"] != 1 || out.Values["hour"] != 0 || out.Values["month"] != "2024-01" {
		t.Fatalf("date fields %+v %v", out, err)
	}
	page := Page{Widgets: []Widget{{ID: "measure", Type: "stat", Options: Object{"bmiCollection": "profile", "value": "weight", "heightField": "cm"}}, {Type: "counter", Collection: "activity"}}}
	if !upgradeWidgets(&page) || upgradeWidgets(&page) || page.Widgets[1].Type != "stat" {
		t.Fatal("non-idempotent upgrade")
	}
	w := page.Widgets[0]
	out, err = Evaluate(context.Background(), Evaluation{Context: Object{"lookup": Object{"cm": 180}, "row": Object{"weight": 72}}, Expressions: map[string]string{"display": w.Options["expression"].(string)}})
	if err != nil || out.Values["display"] != "BMI 22.2" || w.Options["bmiCollection"] != nil {
		t.Fatalf("legacy display %+v %v", out, err)
	}
}
func TestExternalFormats(t *testing.T) {
	rows, e := decodeSource(Source{Format: "json", Path: "data.list"}, []byte(`{"data":{"list":[{"x":123}]}}`))
	if e != nil || len(rows) != 1 || rows[0]["x"] != json.Number("123") {
		t.Fatalf("json %v %v", rows, e)
	}
	if _, e = decodeSource(Source{Format: "csv"}, []byte("x,x\na,b")); e == nil {
		t.Fatal("duplicate header")
	}
	if _, e = decodeSource(Source{Format: "json"}, []byte("[]invalid")); e == nil {
		t.Fatal("invalid json")
	}
}
