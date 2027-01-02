package hub

import (
	"context"
	"encoding/json"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/dop251/goja/ast"
	"github.com/dop251/goja/parser"
)

// Programs are interpreted as data. No compilation to native code, reflection,
// imports, host calls, loops, user functions or access to ambient state.
type machine struct {
	zones    map[string]*time.Location
	ctx      context.Context
	env      Object
	nodes    int
	bytes    int
	cache    map[string]ast.Expression
	mutable  map[string]bool
	commands []Object
}
type Evaluation struct {
	Context     Object            `json:"context"`
	Expressions map[string]string `json:"expressions"`
	Script      string            `json:"script"`
}
type Evaluated struct {
	Values   Object   `json:"values"`
	Commands []Object `json:"commands,omitempty"`
}

func newMachine(ctx context.Context, env Object) *machine {
	if env == nil {
		env = Object{}
	}
	return &machine{zones: map[string]*time.Location{}, mutable: map[string]bool{}, ctx: ctx, env: env, nodes: 1000000, bytes: 8 << 20, cache: map[string]ast.Expression{}}
}

func (m *machine) charge(n int) {
	m.nodes--
	m.bytes -= n
	if m.nodes < 0 || m.bytes < 0 || m.ctx.Err() != nil {
		panic("評価の上限を超えました")
	}
}

func parseFormula(src string) (ast.Expression, error) {
	if len(src) > 2048 {
		return nil, Invalid("式は2048バイト以内にしてください")
	}
	p, err := parseJS("(" + src + "\n)")
	if err != nil || len(p.Body) != 1 {
		return nil, Invalid("JavaScript式の構文を確認してください")
	}
	e, ok := p.Body[0].(*ast.ExpressionStatement)
	if !ok {
		return nil, Invalid("式を指定してください")
	}
	return e.Expression, nil
}

func recoverFormula(err *error) {
	if reason := recover(); reason != nil {
		if msg, ok := reason.(string); ok {
			*err = Invalid("式: %s", msg)
		} else {
			*err = Invalid("式の引数または型を確認してください")
		}
	}
}

func (m *machine) eval(src string) (value any, err error) {
	defer recoverFormula(&err)
	expr := m.cache[src]
	if expr == nil {
		expr, err = parseFormula(src)
		if err != nil {
			return nil, err
		}
		m.cache[src] = expr
	}
	return m.read(expr), nil
}

func number(v any) float64 {
	switch n := v.(type) {
	case json.Number:
		f, err := n.Float64()
		if err == nil {
			return f
		}
	case int:
		return float64(n)
	case float64:
		return n
	}
	panic("数値を指定してください")
}

func decimal(f float64) json.Number {
	if math.IsInf(f, 0) || math.IsNaN(f) {
		panic("計算結果が範囲外です")
	}
	return json.Number(strconv.FormatFloat(f, 'f', -1, 64))
}

func textValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case json.Number:
		return string(x)
	case int:
		return strconv.Itoa(x)
	default:
		panic("文字列に変換できません")
	}
}

func get(v, key any) any {
	switch x := v.(type) {
	case Object:
		return x[textValue(key)]
	case string:
		if key == "length" {
			return len(utf16.Encode([]rune(x)))
		}
	case []any:
		if key == "length" {
			return len(x)
		}
		i := int(number(key))
		if i >= 0 && i < len(x) {
			return x[i]
		}
	}
	return nil
}

func truth(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case int, json.Number, float64:
		return number(x) != 0
	}
	return true
}

func (m *machine) read(x ast.Expression) any {
	m.charge(0)
	switch e := x.(type) {
	case *ast.StringLiteral:
		return e.Value.String()
	case *ast.NumberLiteral:
		switch n := e.Value.(type) {
		case int64:
			return decimal(float64(n))
		case float64:
			return decimal(n)
		}
	case *ast.BooleanLiteral:
		return e.Value
	case *ast.NullLiteral:
		return nil
	case *ast.Identifier:
		key := e.Name.String()
		if key == "undefined" {
			return nil
		}
		if v, ok := m.env[key]; ok {
			return v
		}
		panic("不明な変数 " + key)
	case *ast.OptionalChain:
		return m.read(e.Expression)
	case *ast.Optional:
		return m.read(e.Expression)
	case *ast.DotExpression:
		return get(m.read(e.Left), e.Identifier.Name.String())
	case *ast.BracketExpression:
		return get(m.read(e.Left), m.read(e.Member))
	case *ast.ConditionalExpression:
		if truth(m.read(e.Test)) {
			return m.read(e.Consequent)
		}
		return m.read(e.Alternate)
	case *ast.ObjectLiteral:
		out := Object{}
		for _, prop := range e.Value {
			switch p := prop.(type) {
			case *ast.PropertyKeyed:
				if p.Kind != ast.PropertyKindValue {
					panic("プロパティの種類が無効です")
				}
				key := textValue(m.read(p.Key))
				out[key] = m.read(p.Value)
			case *ast.PropertyShort:
				out[p.Name.Name.String()] = m.read(&p.Name)
			default:
				panic("プロパティの種類が無効です")
			}
		}
		m.measure(out, 0)
		return out
	case *ast.ArrayLiteral:
		items := []any{}
		for _, arg := range e.Value {
			items = append(items, m.read(arg))
		}
		m.measure(items, 0)
		return items
	case *ast.UnaryExpression:
		a := m.read(e.Operand)
		switch e.Operator.String() {
		case "!":
			return !truth(a)
		case "-":
			return decimal(-number(a))
		case "+":
			return decimal(number(a))
		}
	case *ast.BinaryExpression:
		a := m.read(e.Left)
		op := e.Operator.String()
		switch op {
		case "&&":
			if !truth(a) {
				return a
			}
			return m.read(e.Right)
		case "||":
			if truth(a) {
				return a
			}
			return m.read(e.Right)
		case "??":
			if a != nil {
				return a
			}
			return m.read(e.Right)
		}
		b := m.read(e.Right)
		switch op {
		case "==", "===", "!=", "!==", "<", ">", "<=", ">=":
			for _, v := range []any{a, b} {
				switch v.(type) {
				case []any, Object:
					if a != nil && b != nil {
						panic("単一の値を比較してください")
					}
				case string:
					m.charge(len(v.(string)))
				}
			}
			c := compare(a, b)
			if a == nil || b == nil {
				switch op {
				case "<", ">", "<=", ">=":
					return false
				}
			}
			switch op {
			case "==", "===":
				return c == 0
			case "!=", "!==":
				return c != 0
			case "<":
				return c < 0
			case ">":
				return c > 0
			case "<=":
				return c <= 0
			case ">=":
				return c >= 0
			}
		case "+":
			_, sa := a.(string)
			_, sb := b.(string)
			if sa || sb {
				s, t := textValue(a), textValue(b)
				m.charge(len(s) + len(t))
				return s + t
			}
			return decimal(number(a) + number(b))
		case "-":
			return decimal(number(a) - number(b))
		case "*":
			return decimal(number(a) * number(b))
		case "**":
			return decimal(math.Pow(number(a), number(b)))
		case "/":
			return decimal(number(a) / number(b))
		case "%":
			return decimal(math.Mod(number(a), number(b)))
		}
	case *ast.CallExpression:
		args := []any{}
		name := ""
		switch fn := e.Callee.(type) {
		case *ast.Identifier:
			name = fn.Name.String()
		case *ast.DotExpression:
			method := fn.Identifier.Name.String()
			if base, ok := fn.Left.(*ast.Identifier); ok && (base.Name.String() == "Math" || base.Name.String() == "Date" || base.Name.String() == "hub") {
				name = base.Name.String() + "." + method
			} else {
				name = "." + method
				args = append(args, m.read(fn.Left))
			}
		default:
			panic("関数を直接指定してください")
		}
		for _, arg := range e.ArgumentList {
			args = append(args, m.read(arg))
		}
		return m.call(name, args)
	}
	panic("未対応のJavaScript構文です")
}

func (m *machine) call(name string, a []any) any {
	for _, v := range a {
		if s, ok := v.(string); ok {
			m.charge(len(s) * 3)
		}
	}
	switch name {
	case "Math.round":
		return decimal(math.Floor(number(a[0]) + 0.5))
	case "Math.floor":
		return decimal(math.Floor(number(a[0])))
	case "Math.ceil":
		return decimal(math.Ceil(number(a[0])))
	case "Math.abs":
		return decimal(math.Abs(number(a[0])))
	case "Math.sqrt":
		return decimal(math.Sqrt(number(a[0])))
	case "Math.pow":
		return decimal(math.Pow(number(a[0]), number(a[1])))
	case "Math.min", "Math.max":
		n := number(a[0])
		for _, v := range a[1:] {
			if name == "Math.min" {
				n = math.Min(n, number(v))
			} else {
				n = math.Max(n, number(v))
			}
		}
		return decimal(n)
	case "String":
		return textValue(a[0])
	case "Number":
		f, err := strconv.ParseFloat(textValue(a[0]), 64)
		if err != nil {
			panic("数値に変換できません")
		}
		return decimal(f)
	case ".toUpperCase":
		return strings.ToUpper(a[0].(string))
	case ".toLowerCase":
		return strings.ToLower(a[0].(string))
	case ".slice":
		units := utf16.Encode([]rune(a[0].(string)))
		bound := func(i, d int) int {
			if i >= len(a) {
				return d
			}
			n := int(number(a[i]))
			if n < 0 {
				return max(0, len(units)+n)
			}
			return min(n, len(units))
		}
		start, end := bound(1, 0), bound(2, len(units))
		return string(utf16.Decode(units[start:max(start, end)]))
	case ".trim":
		return strings.TrimSpace(a[0].(string))
	case ".includes":
		return strings.Contains(a[0].(string), a[1].(string))
	case ".toFixed":
		digits := int(number(a[1]))
		if digits < 0 || digits > 12 {
			panic("小数点以下は0〜12桁です")
		}
		// JavaScript rounds exact ties away from zero, including for negative inputs.
		f := number(a[0])
		if math.Abs(f) >= 1e21 {
			return strconv.FormatFloat(f, 'g', -1, 64)
		}
		return new(big.Rat).SetFloat64(f).FloatString(digits)
	case "Date.now":
		return decimal(float64(time.Now().UnixMilli()))
	case "Date.parse":
		t, err := time.Parse(time.RFC3339Nano, a[0].(string))
		if err != nil {
			t, err = time.Parse(time.DateOnly, a[0].(string))
			if err != nil {
				panic("日付を指定してください")
			}
		}
		return decimal(float64(t.UnixMilli()))
	case "hub.today", "hub.date", "hub.addDays", "hub.hour", "hub.weekday":
		name = strings.TrimPrefix(name, "hub.")
		loc := time.UTC
		if name == "today" && len(a) > 0 || (name == "date" || name == "hour" || name == "weekday") && len(a) > 1 {
			zone := a[len(a)-1].(string)
			var err error
			loc = m.zones[zone]
			if loc == nil {
				loc, err = time.LoadLocation(zone)
				if err != nil {
					panic("不明なタイムゾーンです")
				}
				if len(m.zones) >= 32 {
					panic("タイムゾーンの数が上限を超えています")
				}
				m.zones[zone] = loc
			}
		}
		t := time.Now()
		if name != "today" {
			var err error
			t, err = time.Parse(time.DateOnly, a[0].(string))
			if err != nil {
				t, err = time.Parse(time.RFC3339Nano, a[0].(string))
				if err != nil {
					panic("日付の書式を確認してください")
				}
			}
		}
		if name == "addDays" {
			t = t.AddDate(0, 0, int(number(a[1])))
		}
		if name == "hour" {
			return t.In(loc).Hour()
		}
		if name == "weekday" {
			return int(t.In(loc).Weekday())
		}
		return t.In(loc).Format(time.DateOnly)
	case "hub.sum", "hub.avg", "hub.count", "hub.min", "hub.max":
		name = strings.TrimPrefix(name, "hub.")
		rows := a[0].([]any)
		n := 0
		total := 0.0
		for _, v := range rows {
			m.charge(0)
			if len(a) > 1 {
				v = get(v, a[1])
			}
			if v == nil {
				continue
			}
			if name != "count" {
				f := number(v)
				switch name {
				case "min":
					if n == 0 || f < total {
						total = f
					}
				case "max":
					if n == 0 || f > total {
						total = f
					}
				default:
					total += f
				}
			}
			n++
		}
		if name == "count" {
			return n
		}
		if n == 0 && name != "sum" {
			return nil
		}
		if name == "avg" {
			total /= float64(n)
		}
		return decimal(total)

	}
	panic("不明な関数 " + name)
}

// Count nested values before serialization, including repeated references.
func (m *machine) measure(value any, depth int) {
	if depth > 32 {
		panic("入れ子が深すぎます")
	}
	m.charge(16)
	switch v := value.(type) {
	case string:
		m.charge(len(v))
	case json.Number:
		m.charge(len(v))
	case []any:
		for _, item := range v {
			m.measure(item, depth+1)
		}
	case Object:
		for k, item := range v {
			m.charge(len(k))
			m.measure(item, depth+1)
		}
	}
}

func parseJS(src string) (*ast.Program, error) {
	return parser.ParseFile(nil, "", src, 0, parser.WithDisableSourceMaps)
}

func (m *machine) statement(stmt ast.Statement) {
	m.charge(0)
	switch s := stmt.(type) {
	case *ast.BlockStatement:
		for _, item := range s.List {
			m.statement(item)
		}
		for _, item := range s.List {
			if decl, ok := item.(*ast.LexicalDeclaration); ok {
				for _, b := range decl.List {
					name := b.Target.(*ast.Identifier).Name.String()
					delete(m.env, name)
					delete(m.mutable, name)
				}
			}
		}
	case *ast.EmptyStatement:
	case *ast.IfStatement:
		if truth(m.read(s.Test)) {
			m.statement(s.Consequent)
		} else if s.Alternate != nil {
			m.statement(s.Alternate)
		}
	case *ast.LexicalDeclaration:
		for _, b := range s.List {
			name := b.Target.(*ast.Identifier).Name.String()
			if _, exists := m.env[name]; exists {
				panic("変数名の重複 " + name)
			}
			var v any
			if b.Initializer != nil {
				v = m.read(b.Initializer)
			}
			m.env[name] = v
			if s.Token.String() == "let" {
				m.mutable[name] = true
			}
		}
	case *ast.ExpressionStatement:
		if assign, ok := s.Expression.(*ast.AssignExpression); ok {
			name := assign.Left.(*ast.Identifier).Name.String()
			if !m.mutable[name] || assign.Operator.String() != "=" {
				panic("let 変数にのみ代入できます")
			}
			m.env[name] = m.read(assign.Right)
			return
		}
		call := s.Expression.(*ast.CallExpression)
		callee := call.Callee.(*ast.DotExpression)
		if callee.Left.(*ast.Identifier).Name.String() != "hub" || len(m.commands) >= 32 {
			panic("hub API を指定してください（最大32件）")
		}
		cmd := Object{}
		if len(call.ArgumentList) == 1 {
			arg := m.read(call.ArgumentList[0])
			if obj, ok := arg.(Object); ok {
				for k, v := range obj {
					cmd[k] = v
				}
			} else {
				cmd["value"] = arg
			}
		} else if len(call.ArgumentList) != 0 {
			panic("引数は1個までです")
		}
		cmd["type"] = callee.Identifier.Name.String()
		m.measure(cmd, 0)
		m.commands = append(m.commands, cmd)
	default:
		panic("使用できないJavaScript文です")
	}
}

func Evaluate(ctx context.Context, in Evaluation) (out Evaluated, err error) {
	defer recoverFormula(&err)
	if len(in.Script) > 8192 || len(in.Expressions) > 64 {
		return out, Invalid("スクリプトまたは式が上限を超えています")
	}
	ctx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	m := newMachine(ctx, in.Context)
	m.nodes = 30000
	m.bytes = 1 << 20
	if in.Script != "" {
		p, e := parseJS(in.Script)
		if e != nil {
			return out, Invalid("JavaScriptの構文を確認してください: %s", e)
		}
		for _, s := range p.Body {
			m.statement(s)
		}
	}
	out.Values = Object{}
	for k, src := range in.Expressions {
		value, e := m.eval(src)
		if e != nil {
			return out, e
		}
		m.measure(value, 0)
		out.Values[k] = value
	}
	out.Commands = m.commands
	return out, nil
}
