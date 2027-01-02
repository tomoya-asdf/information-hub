package hub

import (
	"regexp"
	"slices"
)

var widgetReference = regexp.MustCompile(`(?:widgets|results)(?:\.([a-zA-Z0-9_]+)|\[['"]([^'"]+)['"]\])`)

func validatePage(page Page) error {
	edges := map[string][]string{}
	owners := map[string]string{}
	ids := map[string]bool{}
	for _, w := range page.Widgets {
		ids[w.ID] = true
	}
	for _, w := range page.Widgets {
		if slices.Contains([]string{"tabs", "group", "split", "modal", "accordion", "wizard", "responsive"}, w.Type) {
			children, _ := w.Options["children"].([]any)
			for _, raw := range children {
				child, _ := raw.(string)
				if !ids[child] || owners[child] != "" {
					return Invalid("コンテナの参照先が存在しないか、重複しています")
				}
				owners[child] = w.ID
			}
		}
		if rules, ok := w.Options["conditions"].([]any); ok {
			for _, item := range rules {
				rule, _ := item.(Object)
				for _, k := range []string{"widget", "endWidget"} {
					id, _ := rule[k].(string)
					if id != "" {
						if !ids[id] {
							return Invalid("絞り込み元が見つかりません")
						}
						edges[w.ID] = append(edges[w.ID], id)
					}
				}
			}
		}
		if name, ok := w.Options["filterWidget"].(string); ok && name != "" {
			edges[w.ID] = append(edges[w.ID], name)
		}
		if w.Type == "subform" && w.Options["page"] == page.Slug {
			return Invalid("同じページを埋め込むことはできません")
		}
		for _, key := range []string{"expression", "visibleIf", "readOnlyIf", "highlightIf", "filterExpression", "validate", "paramsExpression"} {
			if src, _ := w.Options[key].(string); src != "" {
				if _, err := parseFormula(src); err != nil {
					return Invalid("%s: %s", w.Title, err)
				}
				if key == "expression" || key == "filterExpression" || key == "paramsExpression" {
					for _, parts := range widgetReference.FindAllStringSubmatch(src, -1) {
						edges[w.ID] = append(edges[w.ID], parts[1]+parts[2])
					}
				}
			}
		}
	}
	for child := range owners {
		depth := 0
		for id := child; id != ""; id = owners[id] {
			depth++
			if depth > 8 {
				return Invalid("コンテナの循環または階層の上限を確認してください")
			}
		}
	}
	visited := map[string]int{}
	var walk func(string) error
	walk = func(id string) error {
		if visited[id] == 1 {
			return Invalid("ウィジェットの参照が循環しています: %s", id)
		}
		if visited[id] == 2 {
			return nil
		}
		visited[id] = 1
		for _, other := range edges[id] {
			if err := walk(other); err != nil {
				return err
			}
		}
		visited[id] = 2
		return nil
	}
	for key := range edges {
		if err := walk(key); err != nil {
			return err
		}
	}
	actions, _ := page.Designer["actions"].(Object)
	if len(actions) > 64 {
		return Invalid("アクションは64件までです")
	}
	for name, raw := range actions {
		a, ok := raw.(Object)
		if !ok || !ValidSlug(name) {
			return Invalid("アクション識別子を確認してください")
		}
		if script, _ := a["script"].(string); script != "" {
			if len(script) > 8192 {
				return Invalid("スクリプトが長すぎます")
			}
			if _, err := parseJS(script); err != nil {
				return Invalid("%s: %s", name, err)
			}
		}
	}
	return nil
}
