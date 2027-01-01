package hub

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestCommonEngine(t *testing.T) {
	ctx := context.Background()
	var env Object
	if err := jsonValue([]byte(`{"row":{"kg":72,"price":42.5,"qty":2},"lookup":{"height":180},"list":[{"v":2},{"v":3}]}`), &env); err != nil {
		t.Fatal(err)
	}
	result, err := Evaluate(ctx, Evaluation{Context: env, Script: `const price = row.qty * row.price; let note = 'test'; if (price > 0) {note = note.toUpperCase();hub.set({name:"answer", value:price});hub.message(note);}`, Expressions: map[string]string{
		"bmi": `lookup.height > 0 ? (row.kg / (lookup.height / 100) ** 2).toFixed(1) : "—"`,
		"sum": `hub.sum(list, 'v')`, "choice": `row.missing ?? 42`, "time": `hub.date("2026-01-01T15:00:00Z","Asia/Tokyo")`,
	}})
	if err != nil || len(result.Commands) != 2 || result.Commands[1]["value"] != "TEST" || result.Values["bmi"] != "22.2" || result.Values["sum"] != json.Number("5") || result.Values["time"] != "2026-01-02" {
		t.Fatalf("%+v %v", result, err)
	}
	fixed, e := Evaluate(ctx, Evaluation{Script: "{const n=1;} const n=2.5;", Expressions: map[string]string{"v": "n.toFixed(0)"}})
	if e != nil || fixed.Values["v"] != "3" {
		t.Fatalf("scope and rounding: %+v %v", fixed, e)
	}
	for _, src := range []string{"while (true) {}", "fetch('x')", "eval('1')", "const x = 3; x = 4;", strings.Repeat(";", 8193)} {
		if _, e := Evaluate(ctx, Evaluation{Script: src}); e == nil {
			t.Fatalf("accepted invalid script %s", src)
		}
	}
	if _, e := plan([]Formula{{"a", "row.b"}, {"b", "row.a"}}); e == nil {
		t.Fatal("cycle")
	}
	var schema Object
	jsonValue([]byte(`{"properties":{"price":{},"qty":{},"total":{"x-calc":{"op":"multiply","left":"price","right":"qty","decimals":2}},"tax":{"x-formula":"row.total * 0.1"}}}`), &schema)
	row, e := Calculate(ctx, schema, env["row"].(Object), true)
	if e != nil || row["tax"] != json.Number("8.5") {
		t.Fatalf("computed: %v %v", row, e)
	}
}
