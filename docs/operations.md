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

## GitHub Release

新しい `vX.Y.Z` タグを push すると、GitHub Actions が API と Gateway のイメージを GHCR に配布し、リリースノート付きのドラフトを作成します。ドラフトには Linux x86_64 のイメージアーカイブと SHA-256 が添付されます。GitHub の Releases で内容を確認してから手動で公開します。

## n8n

- n8n は PC や別のサーバーで起動します。HTTP Request ノードから information-hub の公開 HTTPS URL に接続し、`Authorization: Bearer <API キー>` を設定します。読み取り専用のワークフローには閲覧者キーを使います。
- n8n 用テンプレートは、n8n から接続できる information-hub の URL を入力して JSON をダウンロードし、n8n で読み込みます。有効化の前に n8n 側で資格情報を割り当てます。information-hub から到達できる n8n に直接送る場合は、**設定 → n8n** にその HTTPS オリジンを保存し、n8n API キーで接続をテストします。
- 専用ノードは `npm ci`、`npm run api:types`、`npm run build -w n8n-nodes-information-hub` でビルドします。ノードの `dist` を外部 n8n の `N8N_CUSTOM_EXTENSIONS` に配置して再起動し、ノード資格情報に Base URL と information-hub の API キーを設定します。

## テンプレートの設定を進める

- **テンプレートを導入** で保存先とダッシュボードを作成し、詳細の **設定手順** で接続先とテスト方法を確認できます。
- 接続先 n8n の API が利用できる場合は **導入して n8n に作成** からまとめて作成できます。RSS と HTTP 監視では、画面で入力した URL と実行間隔がダウンロードと直接作成の両方に反映されます。 [n8n のスケジュール設定](https://docs.n8n.io/integrations/builtin/core-nodes/n8n-nodes-base.scheduletrigger/)
- メールは Gmail、iCloud メール、既存の Webhook から取り込み元を選べます。Gmail と iCloud メールでは受信トリガーと保存項目を自動設定します。各アカウントの資格情報を n8n で割り当てます。 [Gmail Trigger](https://docs.n8n.io/integrations/builtin/trigger-nodes/n8n-nodes-base.gmailtrigger/) · [iCloud メールの IMAP 設定](https://support.apple.com/ja-jp/102525)
- OwnTracks では、テンプレート詳細に HTTPS の本番 Webhook URL を入れ、**OwnTracks で設定を開く** から HTTP モードを設定できます。端末で外部設定の取り込みを許可し、Basic Auth のユーザー名とパスワードを入力してください。 [OwnTracks の設定インポート](https://owntracks.org/booklet/features/remoteconfig/) · [OwnTracks の設定と認証](https://owntracks.org/booklet/features/security/)
- GitHub の Webhook は、転送前に GitHub の署名を検証できる受信側を用意します。 [GitHub の Webhook 署名検証](https://docs.github.com/en/webhooks/using-webhooks/validating-webhook-deliveries)

## iPhone ショートカットを配布する

管理者が各ショートカットを iPhone で一度作成して共有すると、ほかの端末では **テンプレート → iPhone イベント** から追加できます。両方を使う場合は、共通の日付や ID を生成する部分を作り、ショートカットを複製して送信方法を切り替えます。

| 用途 | POST の送信先 | 認証 | JSON 本文 |
| --- | --- | --- | --- |
| n8n なし | information-hub の `/api/v1/collections/iphone-events/records` | `Authorization` に `Bearer <編集者 API キー>` | `{"data":{"externalId":"…","title":"…","timestamp":"…","category":"shortcut"}}` |
| n8n 用 | 有効化した **Receive Event** ノードの Production URL | 例として `Authorization` に `Bearer <Webhook の秘密情報>` を使い、n8n の Header Auth も同じ値に設定 | `{"id":"…","title":"…","timestamp":"…","category":"shortcut"}` |

1. 各ショートカットの **URLの内容を取得** で POST と JSON を指定します。日時はタイムゾーン付き ISO 8601 に整形し、ID は実行ごとに作成します。
2. URL と認証値を参照するテキストを **読み込み時の質問** に指定します。既定の回答は空欄にし、配布用ショートカットに API キーや Webhook の秘密情報を保存しないようにします。 [Apple の読み込み時の質問](https://support.apple.com/en-mide/guide/shortcuts/apdf330fd3a0/ios)
3. iPhone のショートカットエディタの共有メニューで **iCloudリンクをコピー** を選び、用途に対応するリンクを VPS の `.env` に設定します。設定した用途のボタンが表示されます。 [Apple の共有手順](https://support.apple.com/ja-jp/guide/shortcuts/-apdf01f8c054/ios)

```dotenv
HUB_IPHONE_SHORTCUT_DIRECT_URL=https://www.icloud.com/shortcuts/<直送用の共有ID>
HUB_IPHONE_SHORTCUT_N8N_URL=https://www.icloud.com/shortcuts/<n8n用の共有ID>
```

この機能を含むイメージで `docker compose up -d --no-build --wait api gateway` を実行し、設定を反映します。自動実行するには、iPhone のショートカットアプリで「メール」や「メッセージ」などの受信条件を選び、追加したショートカットをパーソナルオートメーションに割り当てます。[Apple の受信トリガー設定](https://support.apple.com/en-jo/guide/shortcuts/apdd711f9dff/ios)

## 開発

Go 1.25、Node.js 24、PostgreSQL を使用します。`DATABASE_URL` と `HUB_BOOTSTRAP_TOKEN` を設定し、`go run ./cmd/information-hub` と `npm run dev -w web` を起動します。依存関係と API 型は `npm ci` と `npm run api:types` で用意します。

SQL のクエリやマイグレーションを変更したら、`go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0 generate -f internal/db/sqlc.yaml` で Go コードを再生成します。

`go test ./...` は `TEST_DATABASE_URL` を指定すると DB 統合テストも実行します。Playwright は検証用の `HUB_TEST_URL` と `HUB_TEST_BOOTSTRAP` を設定して `npm run test:e2e` を実行します。

## 一覧の並び順と個別 Export

管理者と編集者はコレクション、ダッシュボード、保存済みクエリの一覧でハンドルをドラッグするか、ハンドルにフォーカスして矢印キーで移動できます。順序はワークスペース全体で共有されます。

設定の Import / Export では、必要な項目を選択して JSON を保存します。API は `GET /api/v1/export?section=collections&section=queries` のように指定できます。省略すると全種類が対象です。レコードは collections を含めて data=true とした場合のみ出力されます。参照先は自動追加されません。個別に移行する場合は、コレクション、クエリ、ダッシュボードの順に Import します。

## ダッシュボードの絞り込み

1. 編集画面で日付選択、コンボボックス（単一選択）、リストボックス（複数選択）のいずれかを追加します。日付は端末の今日から始まります。選択した値は閲覧中の画面だけに適用されます。
2. コンボボックスとリストボックスではコレクションまたはクエリを選び、表示オプションに `{"value":"code","label":"name"}` のように値と表示名の項目を指定します。コレクション直接指定では先頭500件の値から重複を除きます。必要に応じて候補を絞ったクエリを用意してください。
3. 統計、グラフ、テーブル、地図、タイムラインで「絞り込みに使うウィジェット」と項目識別子を設定します。日付は YYYY-MM-DD の日付項目を指定します。選択条件はクエリの既存条件に追加され、集計前に適用されます。例として日付項目 day で絞り込む統計に `{"collection":"meals","metrics":[{"op":"sum","field":"kcal","as":"total"}]}` と表示オプション `{"value":"total","unit":"kcal"}` を指定すると選択日の合計が表示されます。

体重の統計には `{"value":"kg","unit":"kg","bmiCollection":"profile","heightField":"height"}` を指定すると、profile で最後に更新されたレコードの身長（cm）と表示中の体重（kg）から BMI を計算します。BMI のリンクから身長の登録・修正ができます。
