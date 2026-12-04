# 運用と連携

## Compose

- 停止は `docker compose stop`。停止後の起動や再ビルドは Windows の起動コマンドを再実行します。
- DB を引き継ぐときは、同じ `.env` を使います。
- リポジトリ直下からの更新・バックアップ・復元は `bash scripts/update.sh`、`bash scripts/backup.sh hub.dump`、`bash scripts/restore.sh hub.dump`。DB ダンプには認証情報のハッシュと Webhook 署名鍵が含まれます。
- 公開済みイメージを使うには `.env` の `HUB_IMAGE_PREFIX` に GHCR の接頭辞、`HUB_IMAGE_TAG` に公開済みタグを指定します。
- 外部 HTTPS プロキシでは `HUB_PUBLIC_ORIGIN` と `HUB_SECURE_COOKIES=true` を設定します。元の Host を転送し、SSE のバッファリングを無効化します。
- Nginx で HTTPS を終端するには証明書を `HUB_TLS_CERT`、鍵を `HUB_TLS_KEY` に指定して `docker compose -f compose.yaml -f infra/compose/https.yaml up -d --wait` を実行します。ローカルでビルドする場合は `-f compose.yaml` の直後に `-f infra/compose/build.yaml` を追加し、`up` に `--build` を指定します。既定ポートは 8443 です。
- 画面の Export は認証情報・API キー・Webhook 署名鍵を除外します。レコードを含めると、そのフィールド値も出力されます。

## n8n

- Windows の起動コマンドに `-WithN8n` を追加します。Bash セットアップでは同梱を選びます。[同梱 n8n](http://localhost:5678/)
- n8n のノード資格情報には Base URL `http://gateway` と information-hub の API キーを入力します。ワークフローを送るには information-hub の **設定 → n8n** に `http://n8n:5678` を保存し、n8n API キーで接続をテストします。
- 外部 n8n 用のノードは `npm ci`、`npm run api:types`、`npm run build -w n8n-nodes-information-hub` でビルドします。ノードの `dist` を `N8N_CUSTOM_EXTENSIONS` に配置して再起動します。
- テンプレートを有効化する前に n8n で資格情報を割り当てます。同梱 n8n の復旧には `n8n_data` と暗号鍵を保管します。

## 開発

Go 1.25、Node.js 24、PostgreSQL を使用します。`DATABASE_URL` と `HUB_BOOTSTRAP_TOKEN` を設定し、`go run ./cmd/information-hub` と `npm run dev -w web` を起動します。依存関係と API 型は `npm ci` と `npm run api:types` で用意します。

SQL のクエリやマイグレーションを変更したら、`go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0 generate -f internal/db/sqlc.yaml` で Go コードを再生成します。

`go test ./...` は `TEST_DATABASE_URL` を指定すると DB 統合テストも実行します。Playwright は検証用の `HUB_TEST_URL` と `HUB_TEST_BOOTSTRAP` を設定して `npm run test:e2e` を実行します。
