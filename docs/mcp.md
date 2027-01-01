# MCP Server

Information Hub は Streamable HTTP の `/mcp` を提供します。公式 Go SDK v1.8.0 を使用し、`2026-07-28` の stateless discovery と従来の MCP 初期化に対応する構成です。REST で使っているコレクション、レコード、クエリ、ダッシュボードの Store を共有します。 [Go SDK の互換性](https://github.com/modelcontextprotocol/go-sdk#version-compatibility)

## 設定と接続

1. 管理者でログインし、**設定 → MCP Server** で接続を有効にします。上限は初期50件、1〜100件の範囲で設定できます。
2. 一覧でコレクションと許可ツールを選択し、MCP 専用 Bearer トークンを発行します。初期の選択は読み取りツールです。必要に応じて、ツールとコレクションを用途ごとに絞ります。
3. 直接接続は管理画面の URL をコピーします。既存の Web コンテナ経由で `/mcp` にアクセスできます。HTTP はローカル、SSH 転送、または内部ネットワークで使い、公開時は HTTPS を使います。
4. MCPHub からは Compose オーバーレイで接続し、接続先 URL に `http://information-hub-mcp:8080/mcp`、接続先ヘッダーに `Authorization: Bearer <Information Hub の MCP トークン>` を設定します。Gateway のクライアント認証用キーは別に発行します。

管理者は「発行済みトークン」の「編集」で名前と許可範囲を変更できます。保存後、同じトークンを使うすべての接続で次のリクエストから反映されます。サーバー全体で無効なツールは利用できません。「すべて」は今後追加するコレクションも含みます。トークン文字列は再表示されません。漏えいの可能性がある場合は失効して新たに発行してください。

Linux で GitHub Release または GHCR のイメージを使う場合は、`.env` に次の行を追加します。`bash scripts/setup.sh` で更新するときも API が MCPHub のネットワークに接続されます。

```dotenv
COMPOSE_FILE=compose.yaml:infra/compose/mcp.yaml
```

起動前に、MCPHub が外部ネットワーク `mcp-backend` に接続されていることと、`infra/compose/mcp.yaml` の固定 IP がそのネットワーク内で未使用であることを確認してください。`docker compose` で `-f` を明示する場合は、`COMPOSE_FILE` が無視されるため `-f infra/compose/mcp.yaml` も指定します。

## クライアントの設定例

```toml
[mcp_servers.information_hub]
url = "http://127.0.0.1:8080/mcp"
bearer_token_env_var = "INFORMATION_HUB_MCP_TOKEN"
```

ブラウザーの管理セッションや既存の REST API キーは MCP 認証に使用できません。MCP トークンはハッシュで保存し、管理画面で失効できます。直接接続は Bearer 方式です。OAuth が必要なクライアントは認証済み Gateway を利用します。

## Tools

| ツール | 権限 | 入出力 |
| --- | --- | --- |
| `hub_list_collections` | read | `limit`、`offset`。許可されたコレクションとスキーマ |
| `hub_get_collection` | read | `slug`。現行のスキーマ、関連、一意キー、件数 |
| `hub_create_collection` | create | 既存 REST のコレクション定義。新規 slug を指定 |
| `hub_update_collection` | update | `observed` に取得済み定義、`definition` に新定義。元定義と一致した場合に保存 |
| `hub_query_records` | read | `collection`、`filters`、`sort`、`groupBy`、`metrics`、`limit`、`offset` |
| `hub_search_records` | read | `text`、`limit`、`offset`。許可範囲内のレコード、件数 |
| `hub_get_record` | read | `collection`、`id`。本文と `revision` |
| `hub_create_record` | create | `collection`、重複防止用の固定 `id`、`data` |
| `hub_update_record` | update | `collection`、`id`、`revision`、置換後の `data` |
| `hub_delete_record` | delete | `collection`、`id`、`revision`。初期設定で無効 |
| `hub_list_saved_queries` | read | 許可範囲内の保存済み定義 |
| `hub_run_saved_query` | read | `slug`、`params`、`limit`、`offset`。結合先・追加先を含む権限を確認 |
| `hub_apply_create_query` / `hub_apply_update_query` / `hub_apply_delete_query` | create / update / delete | `slug` と任意の `params`。該当する操作クエリの実行件数を返す |
| `hub_list_dashboards` / `hub_get_dashboard` | read | ダッシュボード一覧、または `slug` を指定して既存 JSON 定義 |
| `hub_get_dashboard_widget_data` | read | `slug`、`widgetId`、`limit`、`offset`。単一ウィジェットのクエリ結果 |
| `hub_create_dashboard` | create | 既存形式のページ JSON。新規 slug を指定 |
| `hub_update_dashboard` | update | `observed` に取得済み JSON、`definition` に新定義。元定義と一致した場合に保存 |

操作クエリは対応するツールを個別に許可した場合に実行できます。保存された取得上限が MCP の上限を超える場合や、連鎖による別レコードへの書き込みが必要な場合は拒否します。実行前に定義と対象行を確認してください。

レスポンスの `structuredContent.data` に結果が入ります。一覧の `nextOffset` を次の `offset` に指定し、`null` で完了です。集計の `total` は元の一致レコード数です。グループ数がページサイズと同じなら終端確認の空ページが返る場合があります。クエリ形式は [OpenAPI](../api/openapi.yaml) を参照してください。

ダッシュボードには複数のコレクションと保存済みクエリを含められるため、ダッシュボード系ツールには明示的な全コレクション権限 `*` が必要です。ユーザー管理、Import/Export、任意 URL への HTTP リクエストの管理機能は MCP ツールに含めていません。本文やスキーマの説明欄は信頼できないデータとして扱い、機密コレクションをトークンの許可対象から外します。

アプリ内で1分60リクエスト、同時4リクエスト、15秒の処理期限、要求1 MiB、結果 JSON 512 KiBを目安に制限します。ログは呼び出したツール名、発行識別子、結果、時刻を保存し、管理画面には直近50件を表示します。MCP セッション ID を維持しない構成です。実装の詳細と既存 DB のバックアップは [運用手順](operations.md) を参照してください。

## 検証

`TEST_DATABASE_URL` をテスト専用 PostgreSQL に向けて `go test ./...` を実行します。既存の REST テストに加え、MCP の認証、コレクション制限、結果、失効を確認します。ストリームのプロキシ経由の動作確認は、MCP Inspector または Gateway の検証スクリプトを使います。
