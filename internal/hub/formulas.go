package hub

import (
	"context"
	"slices"
	"strconv"

	"github.com/dop251/goja/ast"
)

type Formula struct {
	As   string `json:"as"`
	Expr string `json:"expr"`
}
type program []Formula

func plan(fields []Formula) (program, error) {
	byKey := map[string]Formula{}
	deps := map[string][]string{}
	for _, f := range fields {
		if f.As == "" || byKey[f.As].As != "" || len(fields) > 64 {
			return nil, Invalid("計算列の名前または個数が無効です")
		}
		byKey[f.As] = f
		expr, err := parseFormula(f.Expr)
		if err != nil {
			return nil, err
		}
		var walk func(ast.Expression)
		walk = func(x ast.Expression) {
			switch s := x.(type) {
			case *ast.DotExpression:
				if id, ok := s.Left.(*ast.Identifier); ok && id.Name.String() == "row" {
					deps[f.As] = append(deps[f.As], s.Identifier.Name.String())
				}
				walk(s.Left)
			case *ast.BracketExpression:
				if id, ok := s.Left.(*ast.Identifier); ok && id.Name.String() == "row" {
					if k, ok := s.Member.(*ast.StringLiteral); ok {
						deps[f.As] = append(deps[f.As], k.Value.String())
					}
				}
				walk(s.Left)
				walk(s.Member)
			case *ast.BinaryExpression:
				walk(s.Left)
				walk(s.Right)
			case *ast.UnaryExpression:
				walk(s.Operand)
			case *ast.ConditionalExpression:
				walk(s.Test)
				walk(s.Consequent)
				walk(s.Alternate)
			case *ast.CallExpression:
				walk(s.Callee)
				for _, a := range s.ArgumentList {
					walk(a)
				}
			case *ast.OptionalChain:
				walk(s.Expression)
			case *ast.Optional:
				walk(s.Expression)
			}
		}
		walk(expr)
	}
	order := program{}
	status := map[string]int{}
	var visit func(string) error
	visit = func(key string) error {
		if status[key] == 1 {
			return Invalid("計算列が循環しています: %s", key)
		}
		f, ok := byKey[key]
		if !ok || status[key] == 2 {
			return nil
		}
		status[key] = 1
		for _, d := range deps[key] {
			if err := visit(d); err != nil {
				return err
			}
		}
		order = append(order, f)
		status[key] = 2
		return nil
	}
	for _, f := range fields {
		if err := visit(f.As); err != nil {
			return nil, err
		}
	}
	return order, nil
}

func (p program) apply(m *machine, row Object) error {
	m.env["row"] = row
	for _, f := range p {
		delete(row, f.As)
	}
	for _, f := range p {
		v, err := m.eval(f.Expr)
		if err != nil {
			return Invalid("%s: %s", f.As, err)
		}
		if v != nil {
			switch v.(type) {
			case Object, []any:
				return Invalid("計算列には単一の値を返してください")
			}
			row[f.As] = v
		}
	}
	return nil
}

func schemaPlan(schema Object) (program, error) {
	props, _ := schema["properties"].(Object)
	fields := []Formula{}
	for k, raw := range props {
		field, _ := raw.(Object)
		src, _ := field["x-formula"].(string)
		if rule, ok := field["x-calc"].(Object); ok && src == "" {
			a, _ := rule["left"].(string)
			b, _ := rule["right"].(string)
			method, _ := rule["op"].(string)
			op := map[string]string{"multiply": "*", "add": "+", "subtract": "-", "divide": "/"}[method]
			if op == "" || props[a] == nil || props[b] == nil {
				return nil, Invalid("計算方法を確認してください: %s", k)
			}
			digits := "6"
			if d := rule["decimals"]; d != nil {
				digits = canonical(d)
			}
			a = "row[" + strconv.Quote(a) + "]"
			b = "row[" + strconv.Quote(b) + "]"
			src = a + " != null && " + b + " != null ? Number((" + a + op + b + ").toFixed(" + digits + ")) : null"
		}
		if src != "" {
			fields = append(fields, Formula{k, src})
		}
		if check, ok := field["x-validate"].(string); ok {
			if _, err := parseFormula(check); err != nil {
				return nil, err
			}
		}
	}
	slices.SortFunc(fields, func(a, b Formula) int {
		if a.As < b.As {
			return -1
		}
		if a.As == b.As {
			return 0
		}
		return 1
	})
	return plan(fields)
}

func Calculate(ctx context.Context, schema, row Object, validate bool) (Object, error) {
	if row == nil {
		return nil, Invalid("レコードデータが必要です")
	}
	fields, err := schemaPlan(schema)
	if err != nil {
		return nil, err
	}
	m := newMachine(ctx, Object{"row": row})
	if err = fields.apply(m, row); err != nil {
		return nil, err
	}
	if validate {
		props, _ := schema["properties"].(Object)
		for k, raw := range props {
			f, _ := raw.(Object)
			if expr, ok := f["x-validate"].(string); ok {
				v, e := m.eval(expr)
				if e != nil {
					return nil, e
				}
				if v != true {
					return nil, Invalid("入力条件を確認してください: %s", k)
				}
			}
		}
	}
	return row, nil
}
