# 要件

データソースに依存しないセルフホスト型のデータ管理・可視化基盤。単独で稼働し、n8n などの外部システムと連携できること。

- **データ管理**　ユーザー定義のコレクションとスキーマ履歴、CRUD、Upsert、一括操作、重複排除、関連付けと整合性、共通クエリによる横断検索・フィルター・ソート・集計。
- **画面と移行**　ユーザー定義ページとダッシュボード。テーブル、グラフ、地図、タイムライン、統計、Markdown の配置・サイズ変更と Registry による拡張。設定・画面・データの Import / Export と依存関係付きテンプレート。
- **API と運用**　REST API・SSE・Webhook と Transactional Outbox、認証・認可、API キー、監査ログ、バックアップ・復元。Compose で information-hub を起動し、別途稼働する n8n と連携。HTTPS、外部プロキシ、ビルド済みイメージの配布。
- **セットアップ**　対話式 `scripts/setup.sh`、秘密情報の自動生成、Web 初回設定、n8n 接続・テンプレート導入の GUI、`scripts/update.sh`・`scripts/backup.sh`・`scripts/restore.sh`。
- **n8n**　収集・変換・自動化・定期実行を外部に委譲し、n8n 本体は改修しない。既存の n8n にも接続可能。専用ノードで CRUD・検索・集計・Upsert・イベントトリガー、定義の動的取得、接続と認証に対応。機密情報は Export から除外。
- **標準テンプレート**　iPhone イベント、OwnTracks、Gmail・iCloud、決済通知・明細、HTTP 監視、RSS、GitHub イベント。スキーマ・クエリ・ページ・ウィジェット・ワークフローを含む。決済 API が使えなければメール・CSV、iPhone は OS が許可する方法を使用。

## 技術と開発方針

- Go / Chi / OpenAPI 3.1。PostgreSQL / JSONB / pgx / sqlc / Goose。モノレポのモジュラーモノリスとし、外部連携を疎結合に保つ。
- SvelteKit / TypeScript / Vite / Tailwind CSS / shadcn-svelte。JSON Schema / Ajv / Zod。TanStack Table / Apache ECharts / MapLibre GL JS / GridStack.js。
- TypeScript / n8n-node。Nginx / Docker Compose / GitHub Actions / GHCR。Go testing / Playwright。
- MVP から段階的に実装・検証し、README・設計・進捗に実装済みの範囲を記録する。既存ライブラリを活用し、セキュリティ・保守性・拡張性を優先する。個別サービスの処理はテンプレートに置き、重大な設計判断を除いて自律的に進める。
