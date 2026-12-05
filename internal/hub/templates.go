package hub

import "fmt"

type templateSource struct {
	slug, name, description, instructions, titleField string
	fields                                            Object
	widget                                            Widget
	mapping                                           string
}

func textField(title string) Object { return Object{"type": "string", "title": title} }
func dateField(title string) Object {
	return Object{"type": "string", "title": title, "format": "date-time"}
}
func numberField(title string) Object { return Object{"type": "number", "title": title} }

var templateSources = []templateSource{
	{"iphone-events", "iPhone イベント", "ショートカットで共有したイベントを時系列で記録します。", "iOS ショートカットの許可されたトリガーから、id・title・timestamp（ISO 8601）・category を Webhook に POST します。日時の送信や個人用オートメーションの実行には端末側の許可が必要です。", "title", Object{"title": textField("イベント"), "category": textField("種類"), "timestamp": dateField("日時")}, Widget{Type: "timeline", Options: Object{"label": "title", "date": "timestamp"}}, `{ externalId: String($json.body.id), title: $json.body.title, timestamp: $json.body.timestamp, category: $json.body.category || 'shortcut' }`},
	{"owntracks", "OwnTracks 位置情報", "端末が送信した位置情報を地図で確認できます。", "OwnTracks の HTTP モードで認証付き Webhook に送信します。位置メッセージの lat・lon・tst・tid を取り込みます。端末側で位置情報の共有範囲を設定してください。", "device", Object{"device": textField("端末"), "lat": numberField("緯度"), "lon": numberField("経度"), "timestamp": dateField("計測日時")}, Widget{Type: "map", Options: Object{"latitude": "lat", "longitude": "lon", "label": "device"}}, `{ externalId: String($json.body.tid || 'device') + ':' + $json.body.tst, device: $json.body.tid || 'device', lat: Number($json.body.lat), lon: Number($json.body.lon), timestamp: new Date($json.body.tst * 1000).toISOString() }`},
	{"mail-events", "Gmail・iCloud", "メールの件名、差出人、受信日時をまとめます。", "n8n の Gmail Trigger または Email Trigger (IMAP) で取得し、id・subject・from・timestamp をテンプレートの Webhook に渡します。Gmail OAuth や iCloud のアプリ用パスワードは n8n の Credentials で設定します。", "subject", Object{"subject": textField("件名"), "from": textField("差出人"), "timestamp": dateField("受信日時")}, Widget{Type: "table"}, `{ externalId: String($json.body.id), subject: $json.body.subject, from: $json.body.from, timestamp: $json.body.timestamp }`},
	{"payments", "決済通知・明細", "決済の金額、通貨、加盟店を管理します。", "利用できる決済 API か、通知メール・CSV を n8n で変換し、id・merchant・amount・currency・timestamp を Webhook に送信します。カード番号や口座番号を取り込み先に含めないでください。", "merchant", Object{"merchant": textField("加盟店"), "amount": numberField("金額"), "currency": textField("通貨"), "timestamp": dateField("決済日時")}, Widget{Type: "chart", Options: Object{"label": "currency", "value": "count"}}, `{ externalId: String($json.body.id), merchant: $json.body.merchant, amount: Number($json.body.amount), currency: $json.body.currency, timestamp: $json.body.timestamp }`},
	{"http-monitor", "HTTP 監視", "外部 URL の応答コードを定期的に記録します。", "Check URL の監視対象 URL と実行間隔を変更し、ワークフローを有効化します。", "url", Object{"url": textField("対象 URL"), "status": numberField("HTTP ステータス"), "timestamp": dateField("確認日時")}, Widget{Type: "chart", Options: Object{"label": "status", "value": "count"}}, `{ externalId: $execution.id, url: $('Check URL').params.url, status: Number($json.statusCode), timestamp: $now.toISO() }`},
	{"rss-items", "RSS", "フィードの記事を取り込み、発行日時を一覧表示します。", "Read Feed の URL と実行間隔を変更し、ワークフローを有効化します。項目の GUID または記事 URL で重複を除外します。", "title", Object{"title": textField("記事名"), "url": textField("記事 URL"), "timestamp": dateField("発行日時")}, Widget{Type: "timeline", Options: Object{"label": "title", "date": "timestamp"}}, `{ externalId: String($json.guid || $json.link), title: $json.title, url: $json.link, timestamp: $json.isoDate || $now.toISO() }`},
	{"github-events", "GitHub イベント", "GitHub のリポジトリイベントを追跡します。", "GitHub Trigger または署名を検証する GitHub Webhook リレーでイベントを受信し、送信 ID とイベント種別を含めてテンプレートの Webhook に渡します。GitHub のシークレットは受信側で設定してください。", "repository", Object{"repository": textField("リポジトリ"), "event": textField("イベント"), "sender": textField("送信者"), "timestamp": dateField("受信日時")}, Widget{Type: "timeline", Options: Object{"label": "event", "date": "timestamp"}}, `{ externalId: String($json.body.id || $json.headers['x-github-delivery']), repository: $json.body.repository.full_name, event: $json.body.event || $json.headers['x-github-event'] || 'github', sender: $json.body.sender.login, timestamp: $now.toISO() }`},
}

func StandardTemplates() []Template {
	result := make([]Template, 0, len(templateSources))
	for _, src := range templateSources {
		fields := Object{"externalId": Object{"type": "string", "title": "外部 ID", "minLength": 1, "maxLength": 500, "not": Object{"enum": []any{"undefined", "null"}}}}
		for k, v := range src.fields {
			fields[k] = v
		}
		c := CollectionInput{Slug: src.slug, Name: src.name, Description: src.description, Definition: Definition{Schema: Object{"type": "object", "properties": fields, "required": []any{"externalId", src.titleField, "timestamp"}, "additionalProperties": false}, Unique: [][]string{{"externalId"}}}}
		q := SavedQuery{Slug: src.slug + "-latest", Name: "最新の" + src.name, Query: Query{Collection: src.slug, Limit: 100, Sort: []Sort{{Field: "timestamp", Desc: true}}}}
		w := src.widget
		w.ID = "overview"
		w.Title = src.name
		w.W = 12
		w.H = 5
		w.SavedQuery = q.Slug
		if w.Type == "chart" {
			w.SavedQuery = ""
			w.Query = &Query{Collection: src.slug, GroupBy: []string{w.Options["label"].(string)}, Metrics: []Metric{{Op: "count", As: "count"}}}
		}
		p := Page{Slug: src.slug, Name: src.name, Description: src.description, Widgets: []Widget{w, {ID: "records", Type: "table", Title: "最新のレコード", X: 0, Y: 5, W: 12, H: 5, SavedQuery: q.Slug}}}
		if w.Type == "table" {
			p.Widgets = p.Widgets[:1]
		}
		result = append(result, Template{Slug: src.slug, Name: src.name, Description: src.description, Instructions: src.instructions, Workflow: src.slug, Bundle: Bundle{Format: 1, Collections: []CollectionInput{c}, Queries: []SavedQuery{q}, Pages: []Page{p}}})
	}
	return result
}

func findTemplateSource(slug string) *templateSource {
	for i := range templateSources {
		if templateSources[i].slug == slug {
			return &templateSources[i]
		}
	}
	return nil
}

func workflow(slug, hubURL string) (Object, error) {
	src := findTemplateSource(slug)
	if src == nil {
		return nil, Missing("ワークフローがありません")
	}
	origin, err := parseURL(hubURL)
	if err != nil || origin.Path != "" || origin.RawQuery != "" {
		return nil, Invalid("information-hub のオリジン URL を入力してください")
	}
	node := func(id, name, kind string, version float64, x int, parameters Object) Object {
		return Object{"id": id, "name": name, "type": "n8n-nodes-base." + kind, "typeVersion": version, "position": []int{x, 0}, "parameters": parameters}
	}
	nodes := []Object{}
	connections := Object{}
	link := func(from, to string) {
		connections[from] = Object{"main": [][]Object{{{"node": to, "type": "main", "index": 0}}}}
	}
	previous := "Receive Event"
	switch slug {
	case "rss-items", "http-monitor":
		nodes = append(nodes, node("schedule", "Schedule", "scheduleTrigger", 1.2, 0, Object{"rule": Object{"interval": []Object{{"field": "minutes", "minutesInterval": 30}}}}))
		if slug == "rss-items" {
			previous = "Read Feed"
			nodes = append(nodes, node("feed", previous, "rssFeedRead", 1.2, 240, Object{"url": "https://example.com/feed.xml"}))
		} else {
			previous = "Check URL"
			nodes = append(nodes, node("check", previous, "httpRequest", 4.2, 240, Object{"url": "https://example.com/", "options": Object{"response": Object{"response": Object{"fullResponse": true, "neverError": true}}}}))
		}
		link("Schedule", previous)
	default:
		trigger := node("incoming", previous, "webhook", 2, 0, Object{"httpMethod": "POST", "path": "information-hub-" + slug, "authentication": "headerAuth", "responseMode": "lastNode", "options": Object{}})
		trigger["webhookId"] = "information-hub-" + slug
		nodes = append(nodes, trigger)
	}
	save := node("save", "Save to information-hub", "httpRequest", 4.2, 480, Object{
		"method": "POST", "url": origin.String() + "/api/v1/collections/" + slug + "/upsert", "authentication": "genericCredentialType", "genericAuthType": "httpHeaderAuth",
		"sendBody": true, "specifyBody": "json", "jsonBody": fmt.Sprintf(`={{ { match: ['externalId'], data: %s } }}`, src.mapping), "options": Object{},
	})
	nodes = append(nodes, save)
	link(previous, "Save to information-hub")
	return Object{"name": "information-hub · " + src.name, "nodes": nodes, "connections": connections, "settings": Object{"executionOrder": "v1"}}, nil
}
