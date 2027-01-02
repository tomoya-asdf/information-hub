package hub

import (
	"errors"
	"io"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

type localSchemas struct{}

func (localSchemas) Load(string) (any, error) {
	return nil, errors.New("external schema references are disabled")
}

func compile(d Definition) (*jsonschema.Schema, error) {
	if _, err := schemaPlan(d.Schema); err != nil {
		return nil, err
	}
	if d.Schema["type"] != "object" {
		return nil, Invalid("スキーマの type は object にしてください")
	}
	if draft, ok := d.Schema["$schema"]; ok && draft != "https://json-schema.org/draft/2020-12/schema" {
		return nil, Invalid("JSON Schema 2020-12 を指定してください")
	}
	properties, _ := d.Schema["properties"].(map[string]any)
	for key, v := range properties {
		field, _ := v.(Object)
		if kind, ok := field["x-attachment"]; ok && (field["type"] != "object" || (kind != "file" && kind != "image")) {
			return nil, Invalid("添付列 %s は object と image または file を指定してください", key)
		}
	}
	for _, fields := range d.Unique {
		if len(fields) == 0 {
			return nil, Invalid("一意キーにはフィールドが必要です")
		}
		seen := map[string]bool{}
		for _, field := range fields {
			if _, ok := properties[field]; !ok || seen[field] {
				return nil, Invalid("一意キーのフィールド %q を確認してください", field)
			}
			seen[field] = true
		}
	}
	relations := map[string]bool{}
	for _, rel := range d.Relations {
		property, ok := properties[rel.Field].(map[string]any)
		if !ok || relations[rel.Field] || !ValidSlug(rel.Collection) {
			return nil, Invalid("関連フィールド %q を確認してください", rel.Field)
		}
		if rel.Many && property["type"] != "array" || !rel.Many && property["type"] != "string" {
			return nil, Invalid("関連フィールド %q の型は string、複数参照では array にしてください", rel.Field)
		}
		if rel.One && rel.Many || rel.OnDelete != "" && rel.OnDelete != "restrict" && rel.OnDelete != "cascade" && rel.OnDelete != "unlink" || rel.Many && len(rel.OnUpdate) > 0 {
			return nil, Invalid("関連の種類と連鎖設定を確認してください")
		}
		for dest, src := range rel.OnUpdate {
			if dest == rel.Field || properties[dest] == nil || src == "" {
				return nil, Invalid("連鎖更新の項目を確認してください")
			}
		}
		relations[rel.Field] = true
	}
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.AssertFormat()
	c.UseLoader(localSchemas{})
	const location = "https://information-hub.invalid/schema.json"
	if err := c.AddResource(location, d.Schema); err != nil {
		return nil, Invalid("JSON Schema: %s", err)
	}
	schema, err := c.Compile(location)
	if err != nil {
		return nil, Invalid("JSON Schema: %s", err)
	}
	return schema, nil
}

func validateRecord(schema *jsonschema.Schema, data Object) error {
	if data == nil {
		return Invalid("data に JSON オブジェクトを指定してください")
	}
	if err := schema.Validate(data); err != nil {
		return Invalid("%s", err)
	}
	return nil
}

func relationIDs(rel Relation, data Object) ([]string, error) {
	value, exists := data[rel.Field]
	if !exists || value == nil {
		return nil, nil
	}
	values := []any{value}
	if rel.Many {
		var ok bool
		values, ok = value.([]any)
		if !ok {
			return nil, Invalid("%q にはレコード ID の配列を指定してください", rel.Field)
		}
	}
	ids := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		key, ok := value.(string)
		if !ok || !ValidSlug(key) {
			return nil, Invalid("%q のレコード ID が無効です", rel.Field)
		}
		if !seen[key] {
			ids = append(ids, key)
			seen[key] = true
		}
	}
	return ids, nil
}

func ReadBounded(reader io.Reader, max int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(reader, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, &Error{413, "上限サイズを超えています"}
	}
	return b, nil
}

func validateName(name string) bool { return strings.TrimSpace(name) != "" && len(name) <= 300 }
