# Information Hub

コレクションのデータを検索・集計し、ダッシュボードで可視化するセルフホストアプリです。

フォームの配置、JavaScript による計算やボタン操作、結合・集計とリレーションの例は [ページ・クエリデザイナー](docs/designer.md) にまとめています。

[添付ファイル・外部データ・新しい表示形式の使い方](docs/files-and-views.md) と [読書管理サンプル](docs/examples/reading.json) も利用できます。

AI クライアントからの接続は [MCP Server の設定・ツール一覧](docs/mcp.md) を参照してください。

## Windows で起動

Docker Desktop を起動し、このリポジトリで PowerShell を開きます。

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\setup.ps1
powershell -ExecutionPolicy Bypass -File .\scripts\setup.ps1 -ShowSetupToken
```

1 行目で起動し、2 行目で初回設定トークンを表示します。ブラウザーでトークン、メールアドレス、パスワードを入力して管理者を作成します。[初回設定を開く](http://localhost:8080/)

Windows の起動コマンドは再実行できます。

## Linux・macOS で起動

Linux では Docker Engine を起動して Compose を使える状態にします。macOS では Docker Desktop を起動します。Bash と OpenSSL が使える端末で、リポジトリ直下から実行します。

```bash
bash scripts/setup.sh
```

ローカルでビルドする場合は、すべての質問で Enter を押します。x86_64 の VPS では公開 HTTPS URL と転送先ポートを入力し、配布元に `v0.1.2` などの GitHub Release タグを指定すると、`curl` でビルド済みイメージを取得して起動できます。ターミナルに表示された初回設定トークンを使って管理者を作成します。[ローカルの初回設定を開く](http://localhost:8080/)

セットアップの再実行では既存の `.env` を使用します。Bash で初回設定トークンを確認するには `bash scripts/setup.sh --show-token` を実行します。

## Docker Compose で直接起動

`.env` に `HUB_DB_PASSWORD` を設定して `docker compose -f compose.yaml -f infra/compose/build.yaml up -d --build --wait` を実行します。ビルド済みイメージの設定を済ませている場合は `docker compose up -d --no-build --wait` で起動できます。

未設定のデータベースで `HUB_BOOTSTRAP_TOKEN` を省略すると、API が初回設定トークンを生成します。起動後は `docker compose exec -T api sh -c 'cat "$HUB_BOOTSTRAP_TOKEN_FILE"'` で取得できます。管理者を作成するとファイルが削除されます。

[運用・n8n 連携](docs/operations.md) · [要件](docs/requirements.md) · [設計](docs/design.md) · [検証状況](docs/progress.md) · [OpenAPI](api/openapi.yaml)

## ライセンス

information-hub のコードとこのリポジトリのカスタム n8n ノードには [MIT ライセンス](LICENSE) が適用されます。n8n 本体には [n8n のライセンス](https://github.com/n8n-io/n8n/blob/master/LICENSE.md) が適用されます。
