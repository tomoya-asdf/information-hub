# information-hub

コレクションのデータを検索・集計し、ダッシュボードで可視化するセルフホストアプリです。n8n 連携は任意です。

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

ローカルで単独起動する場合は、すべての質問で Enter を押します。同梱 n8n も起動する場合は最後の質問に `y` と答えます。ターミナルに表示された初回設定トークンを使って管理者を作成します。[初回設定を開く](http://localhost:8080/)

セットアップ後、停止したサービスを起動するには `docker compose up -d --wait` を実行します。

[運用・n8n 連携](docs/operations.md) · [要件](docs/requirements.md) · [設計](docs/design.md) · [検証状況](docs/progress.md) · [OpenAPI](api/openapi.yaml)

## ライセンス

information-hub のコードと同梱のカスタム n8n ノードには [MIT ライセンス](LICENSE) が適用されます。n8n 本体には [n8n のライセンス](https://github.com/n8n-io/n8n/blob/master/LICENSE.md) が適用されます。
