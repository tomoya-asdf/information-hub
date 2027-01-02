package hub

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/jackc/pgx/v5"
)

// Normalize pre-0.3 definitions once. The renderer only handles generic bindings.
func upgradeWidgets(p *Page) bool {
	changed := false
	for i := range p.Widgets {
		w := &p.Widgets[i]
		if lookup, ok := w.Options["bmiCollection"].(string); ok {
			field := func(k, defaultKey string) string {
				name, _ := w.Options[k].(string)
				if name == "" {
					name = defaultKey
				}
				return "[" + strconv.Quote(name) + "]"
			}
			h, kg := "lookup"+field("heightField", "height"), "row"+field("value", "kg")
			if w.Options["expression"] == nil {
				w.Options["lookup"] = lookup
				w.Options["expression"] = h + " > 0 && " + kg + " > 0 ? \"BMI \" + (" + kg + " / (" + h + " / 100) ** 2).toFixed(1) : \"BMI —\""
			}
			delete(w.Options, "bmiCollection")
			delete(w.Options, "heightField")
			changed = true
		}
		if w.Type == "counter" {
			day, _ := w.Options["dayField"].(string)
			if day == "" {
				day = "day"
			}
			count, _ := w.Options["countField"].(string)
			if count == "" {
				count = "times"
			}
			w.Type = "stat"
			w.Query = &Query{Collection: w.Collection, Where: "row[" + strconv.Quote(day) + "] === params.day", Metrics: []Metric{{Op: "sum", Field: count, As: "total"}}}
			w.Options = Object{"paramsExpression": `({day:hub.today("Asia/Tokyo")})`, "value": "total", "unit": "回"}
			changed = true
		}
	}
	return changed
}

func (s *Store) UpgradeWidgets(ctx context.Context) error {
	return s.Mutate(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT kind,slug,definition FROM resources WHERE kind IN ('pages','templates') AND (definition::text LIKE '%"bmiCollection"%' OR definition::text LIKE '%"type": "counter"%')`)
		if err != nil {
			return err
		}
		type item struct {
			Kind, Slug string
			Raw        []byte
		}
		list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[item])
		if err != nil {
			return err
		}
		for _, v := range list {
			var obj Object
			if err = jsonValue(v.Raw, &obj); err != nil {
				return err
			}
			pages := []any{obj}
			if v.Kind == "templates" {
				bundle, _ := obj["bundle"].(Object)
				pages, _ = bundle["pages"].([]any)
			}
			changed := false
			for _, page := range pages {
				m, _ := page.(Object)
				raw, err := json.Marshal(m["widgets"])
				if err != nil {
					return err
				}
				var p Page
				if err = jsonValue(raw, &p.Widgets); err != nil {
					return err
				}
				if upgradeWidgets(&p) {
					m["widgets"] = p.Widgets
					changed = true
				}
			}
			if changed {
				if _, err = tx.Exec(ctx, "UPDATE resources SET definition=$3 WHERE kind=$1 AND slug=$2", v.Kind, v.Slug, obj); err != nil {
					return err
				}
				if err = audit(ctx, tx, "upgrade-v0.3.1", v.Kind+".save", v.Slug); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
