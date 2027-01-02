# 入力フォーム

ダッシュボードの「編集」→「ウィジェットを追加」→「入力フォーム」で登録先のコレクションを選び、配置を保存します。入力には編集者または管理者の権限が必要です。登録は毎回新規作成です。既存データはコレクションの編集画面で修正できます。

## スキーマ例

コレクションのスキーマ定義のうち、schema 部分の例です。画面の表示オプションは空のオブジェクトで構いません。

```json
{
  "type": "object",
  "required": ["day", "item", "qty"],
  "properties": {
    "day": {"type": "string", "format": "date", "x-default": "today", "x-order": 1},
    "item": {
      "type": "string", "title": "商品名", "x-order": 2,
      "x-sources": [
        {"label": "履歴", "field": "item", "copy": {"price": "price"}, "detail": ["day"]},
        {"label": "商品台帳", "collection": "products", "field": "name", "copy": {"price": "unitPrice"}}
      ]
    },
    "qty": {"type": "number", "default": 1, "exclusiveMinimum": 0, "x-order": 3},
    "price": {"type": "number", "minimum": 0, "x-order": 4},
    "amount": {"type": "number", "x-order": 5, "x-formula": "row.qty != null && row.price != null ? Number((row.qty * row.price).toFixed(2)) : null"}
  }
}
```

- x-order の昇順で表示します。省略時は 0 です。
- 新規作成時に default を適用します。x-default の today は端末の現地日付、now は UTC の ISO 日時です。x-keep が true の項目は連続登録時に直前の値を保持します。日付をまたいだ場合は日付を確認してください。
- x-sources は文字列欄に指定します。「履歴・候補から入力」を開くと入力中の文字列を含む候補を検索します。collection を省くと同じコレクションが検索先です。検索先は最大8個です。各検索先の更新順上位100件から同名の候補をまとめ、最新の10種類まで表示します。入力すると再検索します。
- field は検索先の文字列項目、detail は補足表示する項目です。copy は「入力先の項目名 → 検索先の項目名」の対応表です。選択すると対応項目を上書きし、検索先にない項目は消去します。コピー後の値は編集可能です。マスタ変更は過去の記録に遡及しません。
- 画像・ファイル列の設定は [添付列と外部データ](files-and-views.md) を参照してください。
- 旧 x-calc は数値欄で add、subtract、multiply、divide を使用できます。left と right は同じレコードの数値項目です。decimals は小数桁数で 0〜12、既定は6です。未入力の計算結果は省略します。循環参照とゼロ除算は保存時にエラーになります。
- 計算は保存時に API、MCP、一括操作でも実行します。JavaScript の `x-formula`、`x-validate`、ページへの入力欄の配置は [デザイナー](designer.md) を参照してください。
- グラフの表示オプション reverse で取得順を反転、scale で縦軸をデータ範囲に合わせます。折れ線の補間を無効にするには smooth を false にします。テーブルの labels には項目名と表示名の対応を指定できます。

## 体重・食事テンプレート

テンプレートの作成画面で「選択せずに JSON を入力」から次へ進み、配布された JSON 全文で置き換え、保存して導入します。ワークスペース内の閲覧者にも内容が共有される1人用の構成です。識別子は health-weight、health-meals、health-foods、health-diary を使用します。

食品データは含まれません。食事は食品名だけでも記録できます。日付、区分、数量は必須です。1食分の値は商品の栄養表示等に合わせて入力してください。数量は何食分かを表し、0.5 で半量になります。体重グラフは新しい90件を測定日順に等間隔で表示します。日別集計は食事を記録した直近30日分です。未入力の栄養値は加算されず、すべて未入力の場合も合計は0です。熱量入力数と食品数を併せて確認してください。

## 動作確認

空の使い捨てデータベースを使うテスト環境だけで実行します。HUB_DIARY_TEMPLATE に JSON の絶対パス、HUB_BOOTSTRAP_TOKEN にテスト用初回設定トークン、HUB_TEST_URL にテスト環境 URL を設定し、npm run test -w web -- forms.spec.ts を実行します。初回セットアップとテストデータ登録が行われます。
