package hub

import "fmt"

type templateSource struct {
	slug, name, description, instructions, titleField string
	fields                                            Object
	widget                                            Widget
	mapping                                           string
	setupSteps                                        []string
}

func textField(title string) Object { return Object{"type": "string", "title": title} }
func dateField(title string) Object {
	return Object{"type": "string", "title": title, "format": "date-time"}
}
func numberField(title string) Object { return Object{"type": "number", "title": title} }

var templateSources = []templateSource{
	{
		slug: "iphone-events", name: "iPhone イベント", titleField: "title",
		description:  "ショートカットで共有したイベントを時系列で記録します。",
		instructions: "iPhone から information-hub の API または n8n の Webhook に送信できます。",
		fields:       Object{"title": textField("イベント"), "category": textField("種類"), "timestamp": dateField("日時")},
		widget:       Widget{Type: "timeline", Options: Object{"label": "title", "date": "timestamp"}},
		mapping:      `{ externalId: String($json.body.id), title: $json.body.title, timestamp: $json.body.timestamp, category: $json.body.category || 'shortcut' }`,
		setupSteps: []string{
			"「テンプレートを導入」で保存先を作成します。",
			"直送する場合は「n8n なしで追加」からショートカットを開き、information-hub の URL と編集者 API キーを入力します。",
			"n8n 経由の場合はワークフローを作成し、保存用と受信用の資格情報を割り当てて有効化します。「n8n 用を追加」で、iPhone から到達できる Webhook の本番 URL と受信用の認証情報を入力します。",
			"iPhone で手動実行し、ダッシュボードに1件保存されたことを確認します。受信時に自動実行する場合は iPhone のオートメーションで受信条件を設定します。",
		},
	},
	{
		slug: "owntracks", name: "OwnTracks 位置情報", titleField: "device",
		description:  "端末が送信した位置情報を地図で確認できます。",
		instructions: "OwnTracks の HTTP モードから、認証付き Webhook に位置情報を送ります。",
		fields:       Object{"device": textField("端末"), "lat": numberField("緯度"), "lon": numberField("経度"), "timestamp": dateField("計測日時")},
		widget:       Widget{Type: "map", Options: Object{"latitude": "lat", "longitude": "lon", "label": "device"}},
		mapping:      `{ externalId: String($json.body.tid || 'device') + ':' + $json.body.tst, device: $json.body.tid || 'device', lat: Number($json.body.lat), lon: Number($json.body.lon), timestamp: new Date($json.body.tst * 1000).toISOString() }`,
		setupSteps: []string{
			"テンプレートとワークフローを導入します。n8n の Receive Event に Basic Auth、Save to information-hub に編集者 API キーを割り当てます。",
			"有効化した Webhook の HTTPS 本番 URL を、OwnTracks の HTTP モードの接続先に設定します。n8n の Basic Auth と同じユーザー名・パスワードと、端末を識別する Tracker ID を端末側に入力します。",
			"位置情報の権限を許可し、端末から現在地を送信します。ダッシュボードの地図に点が出ることを確認します。",
		},
	},
	{
		slug: "mail-events", name: "Gmail・iCloud", titleField: "subject",
		description:  "メールの件名、差出人、受信日時をまとめます。",
		instructions: "n8n でメールを取得し、件名・差出人・受信日時を記録します。",
		fields:       Object{"subject": textField("件名"), "from": textField("差出人"), "timestamp": dateField("受信日時")},
		widget:       Widget{Type: "table"},
		mapping:      `{ externalId: String($json.body.id), subject: $json.body.subject, from: $json.body.from, timestamp: $json.body.timestamp }`,
		setupSteps: []string{
			"メールの取り込み元を選び、テンプレートとワークフローを導入します。Gmail と iCloud メールは、受信トリガーと保存する項目が入力済みです。",
			"Gmail は Gmail Trigger に OAuth 資格情報を割り当てます。iCloud メールは Email Trigger (IMAP) にホスト imap.mail.me.com、ポート 993、SSL/TLS、iCloud メールのユーザー名とアプリ用パスワードを設定します。",
			"Save to information-hub に編集者 API キーを割り当てます。既存の受信フローから転送する場合は、Webhook を選び、受信用認証を設定して id、subject、from、timestamp を POST します。",
			"テストメールで件名と受信日時が保存されることを確認してから有効化します。",
		},
	},
	{
		slug: "payments", name: "決済通知・明細", titleField: "merchant",
		description:  "決済の金額、通貨、加盟店を管理します。",
		instructions: "決済サービスの API、通知メール、または CSV を取り込み元にできます。",
		fields:       Object{"merchant": textField("加盟店"), "amount": numberField("金額"), "currency": textField("通貨"), "timestamp": dateField("決済日時")},
		widget:       Widget{Type: "chart", Options: Object{"label": "currency", "value": "count"}},
		mapping:      `{ externalId: String($json.body.id), merchant: $json.body.merchant, amount: Number($json.body.amount), currency: $json.body.currency, timestamp: $json.body.timestamp }`,
		setupSteps: []string{
			"テンプレートとワークフローを導入し、n8n で受信用・保存用の資格情報を割り当てます。",
			"取り込み元を選び、取引 ID、加盟店、金額、通貨、決済日時を id、merchant、amount、currency、timestamp に変換します。金額は数値、日時は ISO 8601 にします。",
			"選んだ項目だけを Webhook に POST します。テストデータ1件で金額と通貨が正しく保存されることを確認してから有効化します。",
		},
	},
	{
		slug: "http-monitor", name: "HTTP 監視", titleField: "url",
		description:  "外部 URL の応答コードを定期的に記録します。",
		instructions: "n8n が指定した URL に定期アクセスし、応答コードと確認日時を保存します。",
		fields:       Object{"url": textField("対象 URL"), "status": numberField("HTTP ステータス"), "timestamp": dateField("確認日時")},
		widget:       Widget{Type: "chart", Options: Object{"label": "status", "value": "count"}},
		mapping:      `{ externalId: $execution.id, url: $('Check URL').params.url, status: Number($json.statusCode), timestamp: $now.toISO() }`,
		setupSteps: []string{
			"監視対象 URL と実行間隔を入力してワークフローを用意します。",
			"n8n の Save to information-hub に編集者 API キーを割り当てます。監視対象が認証を要求する場合は、Check URL にその資格情報を設定します。",
			"手動実行し、対象 URL と応答コードが保存されることを確認してからワークフローを有効化します。",
		},
	},
	{
		slug: "rss-items", name: "RSS", titleField: "title",
		description:  "フィードの記事を取り込み、発行日時を一覧表示します。",
		instructions: "同じ GUID や記事 URL の項目は更新し、記事一覧の重複を防ぎます。",
		fields:       Object{"title": textField("記事名"), "url": textField("記事 URL"), "timestamp": dateField("発行日時")},
		widget:       Widget{Type: "timeline", Options: Object{"label": "title", "date": "timestamp"}},
		mapping:      `{ externalId: String($json.guid || $json.link), title: $json.title, url: $json.link, timestamp: $json.isoDate || $now.toISO() }`,
		setupSteps: []string{
			"RSS または Atom のフィード URL と実行間隔を入力してワークフローを用意します。",
			"n8n の Save to information-hub に編集者 API キーを割り当てます。",
			"手動実行し、ダッシュボードに記事が表示されることを確認してからワークフローを有効化します。",
		},
	},
	{
		slug: "github-events", name: "GitHub イベント", titleField: "repository",
		description:  "GitHub のリポジトリイベントを追跡します。",
		instructions: "署名を検証する受信側から、必要なイベントだけを information-hub に転送します。",
		fields:       Object{"repository": textField("リポジトリ"), "event": textField("イベント"), "sender": textField("送信者"), "timestamp": dateField("受信日時")},
		widget:       Widget{Type: "timeline", Options: Object{"label": "event", "date": "timestamp"}},
		mapping:      `{ externalId: String($json.body.id || $json.headers['x-github-delivery']), repository: $json.body.repository.full_name, event: $json.body.event || $json.headers['x-github-event'] || 'github', sender: $json.body.sender.login, timestamp: $now.toISO() }`,
		setupSteps: []string{
			"テンプレートとワークフローを導入し、n8n で受信用・保存用の資格情報を割り当てます。",
			"GitHub のリポジトリ設定で、署名を検証する HTTPS 受信先、Webhook シークレット、購読するイベントを設定します。",
			"受信側で X-Hub-Signature-256 を検証した後、JSON 本文と X-GitHub-Delivery・X-GitHub-Event を n8n の本番 Webhook に転送します。",
			"対象イベントを1件発生させ、リポジトリ名とイベント種別がダッシュボードに表示されることを確認します。",
		},
	},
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
		result = append(result, Template{Slug: src.slug, Name: src.name, Description: src.description, Instructions: src.instructions, SetupSteps: src.setupSteps, Workflow: src.slug, Bundle: Bundle{Format: 1, Collections: []CollectionInput{c}, Queries: []SavedQuery{q}, Pages: []Page{p}}})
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

type WorkflowOptions struct {
	HubURL          string `json:"hubUrl,omitempty"`
	SourceURL       string `json:"sourceUrl,omitempty"`
	IntervalMinutes *int   `json:"intervalMinutes,omitempty"`
	MailSource      string `json:"mailSource,omitempty"`
}

func workflow(slug string, options WorkflowOptions) (Object, error) {
	src := findTemplateSource(slug)
	if src == nil {
		return nil, Missing("ワークフローがありません")
	}
	origin, err := parseURL(options.HubURL)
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
	mapping := src.mapping
	switch {
	case slug == "rss-items" || slug == "http-monitor":
		minutes := 30
		if options.IntervalMinutes != nil {
			minutes = *options.IntervalMinutes
			if minutes < 1 || minutes > 59 {
				return nil, Invalid("実行間隔は 1〜59 分で指定してください")
			}
		}
		sourceURL := options.SourceURL
		if sourceURL != "" {
			destination, err := parseURL(sourceURL)
			if err != nil {
				return nil, Invalid("取り込み元には HTTP または HTTPS の URL を指定してください")
			}
			sourceURL = destination.String()
		}
		nodes = append(nodes, node("schedule", "Schedule", "scheduleTrigger", 1.2, 0, Object{"rule": Object{"interval": []Object{{"field": "minutes", "minutesInterval": minutes}}}}))
		if slug == "rss-items" {
			previous = "Read Feed"
			if sourceURL == "" {
				sourceURL = "https://example.com/feed.xml"
			}
			nodes = append(nodes, node("feed", previous, "rssFeedRead", 1.2, 240, Object{"url": sourceURL}))
		} else {
			previous = "Check URL"
			if sourceURL == "" {
				sourceURL = "https://example.com/"
			}
			nodes = append(nodes, node("check", previous, "httpRequest", 4.2, 240, Object{"url": sourceURL, "options": Object{"response": Object{"response": Object{"fullResponse": true, "neverError": true}}}}))
		}
		link("Schedule", previous)
	case slug == "mail-events" && options.MailSource == "gmail":
		previous = "Gmail Trigger"
		nodes = append(nodes, node("gmail", previous, "gmailTrigger", 1.2, 240, Object{
			"event": "messageReceived", "simple": true,
			"pollTimes": Object{"item": []Object{{"mode": "everyMinute"}}},
		}))
		mapping = `{ externalId: String($json.id), subject: String($json.Subject ?? $json.subject ?? ''), from: String($json.From ?? $json.from ?? ''), timestamp: $json.internalDate ? new Date(Number($json.internalDate)).toISOString() : $now.toISO() }`
	case slug == "mail-events" && options.MailSource == "imap":
		previous = "Email Trigger (IMAP)"
		nodes = append(nodes, node("imap", previous, "emailReadImap", 2.1, 240, Object{
			"mailbox": "INBOX", "postProcessAction": "nothing", "format": "resolved",
		}))
		mapping = `{ externalId: String($json.messageId ?? $json.attributes?.uid), subject: String($json.subject ?? ''), from: String($json.from?.text ?? $json.from ?? ''), timestamp: Number.isFinite(Date.parse($json.date)) ? new Date($json.date).toISOString() : $now.toISO() }`
	default:
		if slug == "mail-events" && options.MailSource != "" && options.MailSource != "webhook" {
			return nil, Invalid("メールの取り込み元を選択してください")
		}
		params := Object{"httpMethod": "POST", "path": "information-hub-" + slug, "authentication": "headerAuth", "responseMode": "lastNode", "options": Object{}}
		if slug == "owntracks" {
			params["authentication"] = "basicAuth"
			params["responseData"] = "noData"
		}
		trigger := node("incoming", previous, "webhook", 2, 0, params)
		trigger["webhookId"] = "information-hub-" + slug
		nodes = append(nodes, trigger)
	}
	save := node("save", "Save to information-hub", "httpRequest", 4.2, 480, Object{
		"method": "POST", "url": origin.String() + "/api/v1/collections/" + slug + "/upsert", "authentication": "genericCredentialType", "genericAuthType": "httpHeaderAuth",
		"sendBody": true, "specifyBody": "json", "jsonBody": fmt.Sprintf(`={{ { match: ['externalId'], data: %s } }}`, mapping), "options": Object{},
	})
	nodes = append(nodes, save)
	link(previous, "Save to information-hub")
	return Object{"name": "information-hub · " + src.name, "nodes": nodes, "connections": connections, "settings": Object{"executionOrder": "v1"}}, nil
}
