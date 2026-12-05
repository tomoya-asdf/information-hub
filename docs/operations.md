# 運用と連携

## Compose

- 停止は `docker compose stop`。起動は各 OS のセットアップコマンドを再実行します。
- DB を引き継ぐときは、同じ `.env` を使います。
- リポジトリ直下からの更新・バックアップ・復元は `bash scripts/update.sh`、`bash scripts/backup.sh hub.dump`、`bash scripts/restore.sh hub.dump`。DB ダンプには認証情報のハッシュと Webhook 署名鍵が含まれます。
- GitHub Release の Linux x86_64 用イメージを使うには、`.env` の `HUB_IMAGE_PREFIX=information-hub` と `HUB_IMAGE_TAG` に公開済みバージョンを指定してセットアップを実行します。必要なイメージをダウンロードし SHA-256 を照合します。更新時はタグを変更してセットアップを再実行します。
- GHCR を使う場合は `.env` の `HUB_IMAGE_PREFIX` に GHCR の接頭辞、`HUB_IMAGE_TAG` に公開済みタグを指定します。
- 外部 HTTPS プロキシでは `HUB_PUBLIC_ORIGIN` と `HUB_SECURE_COOKIES=true` を設定します。元の Host を転送し、SSE のバッファリングを無効化します。
- Nginx で HTTPS を終端するには証明書を `HUB_TLS_CERT`、鍵を `HUB_TLS_KEY` に指定して `docker compose -f compose.yaml -f infra/compose/https.yaml up -d --wait` を実行します。ローカルでビルドする場合は `-f compose.yaml` の直後に `-f infra/compose/build.yaml` を追加し、`up` に `--build` を指定します。既定ポートは 8443 です。
- 画面の Export は認証情報・API キー・Webhook 署名鍵を除外します。レコードを含めると、そのフィールド値も出力されます。

## n8n

- n8n は PC や別のサーバーで起動します。HTTP Request ノードから information-hub の公開 HTTPS URL に接続し、`Authorization: Bearer <API キー>` を設定します。読み取り専用のワークフローには閲覧者キーを使います。
- n8n 用テンプレートは、n8n から接続できる information-hub の URL を入力して JSON をダウンロードし、n8n で読み込みます。有効化の前に n8n 側で資格情報を割り当てます。information-hub から到達できる n8n に直接送る場合は、**設定 → n8n** にその HTTPS オリジンを保存し、n8n API キーで接続をテストします。
- 専用ノードは `npm ci`、`npm run api:types`、`npm run build -w n8n-nodes-information-hub` でビルドします。ノードの `dist` を外部 n8n の `N8N_CUSTOM_EXTENSIONS` に配置して再起動し、ノード資格情報に Base URL と information-hub の API キーを設定します。

## 開発

Go 1.25、Node.js 24、PostgreSQL を使用します。`DATABASE_URL` と `HUB_BOOTSTRAP_TOKEN` を設定し、`go run ./cmd/information-hub` と `npm run dev -w web` を起動します。依存関係と API 型は `npm ci` と `npm run api:types` で用意します。

SQL のクエリやマイグレーションを変更したら、`go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0 generate -f internal/db/sqlc.yaml` で Go コードを再生成します。

`go test ./...` は `TEST_DATABASE_URL` を指定すると DB 統合テストも実行します。Playwright は検証用の `HUB_TEST_URL` と `HUB_TEST_BOOTSTRAP` を設定して `npm run test:e2e` を実行します。
