# ページ・クエリデザイナー

[添付列、コンテナ、外部データと表示形式](files-and-views.md) には読書管理の設定例もあります。

## フォームを作る

1. コレクションに保存先を用意します。例として orders に数値の price と qty を追加します。
2. ダッシュボードを作成し、配置の編集で「フォームとイベント」を開きます。保存先に orders を選びます。
3. 数値入力を 2 個配置して、それぞれ「入力先」を price、qty に設定します。入力先を空にすると検索条件などに使える非連結の入力になります。
4. 「計算結果」を配置し、計算式に `(form.price ?? 0) * (form.qty ?? 0)` と入力します。表示専用です。保存する計算列には後述の `x-formula` を使います。
5. ボタンを追加し「クリック時」に `save` を選択します。`new` は新規入力、`cancel` は元の値に戻す操作です。`view` と `edit` で閲覧と編集を切り替えられます。
6. 同じコレクションのテーブルを置くと、行を選択してレコードを編集できます。配置を保存してから試してください。保存時は revision を送信し、別の更新による上書きを防ぎます。

一括で項目を生成する「入力フォーム」も使えます。こちらはウィジェットごとに登録します。ページと共通の保存前後イベントと計算エンジンを使用します。サブフォームには保存済みページを指定し、親と独立して保存できます。同じページの再帰表示を防ぎ、親を含めて最大4階層まで表示します。

## JavaScript の式とスクリプト

式には `=` や `{{ }}` を付けず、JavaScript の式をそのまま記入します。画面、API、保存時の計算、クエリで同じ Go の評価処理を使います。[goja](https://github.com/dop251/goja) で構文を解析し、対応する構文だけを解釈します。

| 場所 | 参照できる値 |
| --- | --- |
| スキーマの計算・検証 | `row` が登録するデータ |
| クエリ | `row` が結合・計算後のデータ、`id` がレコード ID、`params` が引数 |
| ページ | `form`、`dirty`、`record`、`vars`、`url`（URL の ? 以降、# の手前）、`parent`、`parentRecord` |
| ウィジェット | `widgets.qty` が入力値、`results.orders` が取得済みの行配列、`row` が自分の先頭行、`lookup` が参照先の最終更新レコード、`value` が自分の値 |
| イベント | 変更後の `value`、選択時の `selected` と `row`、エラー処理時の `error` など |

ハイフンを含む ID には `widgets["start-day"]` を使います。未取得の値には `??` で既定値を設定します。入力の変更時は式に使うデータを比較し、短時間の連続入力をまとめて再評価します。固定名で参照する計算列・ウィジェットの循環は保存時に検査します。動的に計算したキーによる循環は避けてください。

- `+ - * / % **`、比較、`&& || ! ??`、三項演算子、オブジェクト、配列、プロパティ参照に対応します。
- `Math.round`、`floor`、`ceil`、`abs`、`sqrt`、`pow`、`min`、`max`、`Number`、`String`、`toFixed(0〜12)`、`slice`、`trim`、`includes`、`toUpperCase`、`toLowerCase`、`length` を使えます。
- `Date.now()` と `Date.parse("2027-01-02")` はミリ秒を返します。`hub.today("Asia/Tokyo")`、`hub.date(row.at, "Asia/Tokyo")`、`hub.addDays(row.day, 7)` は YYYY-MM-DD を返します。日時には RFC 3339 を使います。既定は UTC です。
- `hub.sum(results.orders ?? [], "amount")` は取得したページ内の合計です。同じ形式で `avg`、`min`、`max`、`count` を使えます。全件を集計する場合はクエリの集計を使います。
- スクリプトでは `const`、`let`、変数への代入、`if / else`、ブロック、`hub` の操作を記述できます。ループ、関数定義、任意モジュール、DOM、ファイル、直接のネットワークアクセス、`eval` は使えません。値は JSON の範囲です。欠損値と null は同じ扱いになり、型の自動変換には制約があります。数値と文字列の比較では明示的に型を揃えてください。ゼロ除算などの非有限値はエラーになります。

### 保存する計算列と検証

コレクションの schema.properties 内の例です。

```json
{
  "qty": {"type":"number","x-validate":"row.qty > 0"},
  "price": {"type":"number"},
  "amount": {"type":"number","x-formula":"row.price != null && row.qty != null ? Number((row.price * row.qty).toFixed(2)) : null"}
}
```

`x-formula` は入力された計算結果を破棄して依存順に再計算します。null の場合は項目を省きます。`x-validate` は保存時に true を返す必要があります。既存レコードはスキーマ変更だけでは書き換わりません。旧 `x-calc` は共通式に読み替えます。

### 表示とデータ連携

- 「条件とデータ連携」の `visibleIf`、`readOnlyIf`、`highlightIf`、`validate` には真偽値を返す式を指定します。画面の表示制御とは別に、保存時にも必須の条件はスキーマで指定してください。
- 日付選択の初期値は端末の今日です。表示オプション `{"dayTimezone":"Asia/Tokyo"}` で基準を指定できます。日時を絞る側には `{"filterWidget":"day","filterField":"received_at","timezone":"Asia/Tokyo"}` を指定します。日付だけの項目では timezone を省略します。
- `filterExpression` に `parentRecord?.id`、`filterField` に `orderId` を指定すると、サブフォームに対象の明細だけを表示できます。`paramsExpression` で `({min: widgets.minimum ?? 0})` のようにクエリに引数を渡せます。
- 統計には `lookup` で指定した別コレクションと先頭行を使い、`row.total - lookup.goal` のような計算結果を併記できます。

## アクションとイベント

「フォームとイベント」でアクションを追加します。ボタン、入力変更、行選択、ページ表示、保存前後に割り当てられます。別のページからは `ページID:アクションID` を選びます。呼び出し元の入力・変数を使用します。

```js
const qty = widgets.qty ?? 0;
if (qty < 1) {
  hub.error("数量を入力してください");
} else {
  hub.set({name: "total", value: qty * form.price});
  hub.message("確認しました");
}
```

手順の配列を先に実行し、最後にスクリプトを評価します。各手順の `when` は実行条件、`expression` は値を作る式です。エラー時のアクションを指定しなければ停止してメッセージを表示します。保存を止める検証ではエラーを処理済みにしないでください。

```json
[
  {"type":"query","id":"orders-by-day","name":"recent","expression":"({day: widgets.day})"},
  {"type":"message","when":"vars.recent.length === 0","value":"対象がありません"}
]
```

スクリプト内の `hub.query({id:"orders-by-day", name:"recent"})` も同じ操作を予約します。スクリプトの評価が終わってから操作を順に実行するため、結果は後続の手順や別のアクションから `vars.recent` で参照します。通常行には `$id` と `$revision` が付きます。

| 操作 | 指定内容 |
| --- | --- |
| set / setWidget | name と value で変数またはウィジェットに代入 |
| query / apply | 保存済みクエリの id、params、結果の保存先 name。書き込みは apply と action の指定が必要 |
| create / update / delete | collection、data、更新・削除では id と revision。更新はデータの置換 |
| transaction | changes 配列で複数コレクションの操作を一括処理 |
| request | 管理者セッション限定。url に HTTPS の宛先、data に JSON オブジェクト。POST の応答は最大 256 KiB |
| call / refresh / navigate | name でアクション呼び出し、再読み込み、value で `dashboards/orders` などに移動 |
| message / error | value を通知、またはエラーとして停止 |

```js
hub.transaction({changes: [
  {collection:"orders", action:"create", id:"order-1", data:{price:500,qty:2}},
  {collection:"lines", action:"create", data:{orderId:"order-1"}}
]});
```

DB 操作をまとめて取り消すには、同じ transaction に含めます。別手順の書き込み、外部送信、フォーム保存後の処理はそれぞれ独立します。外部サービスとの長時間処理、再試行、定期実行は Webhook と n8n を利用してください。ページ定義は閲覧・出力できるため、秘密情報を埋め込まないでください。

## クエリ

画面で抽出、並べ替え、結合、計算列、条件、集計、操作を設定してプレビューします。詳細設定には JSON 表示も使えます。次は query 部分の例です。

```json
{
  "collection":"orders",
  "joins":[{"collection":"customers","local":"customerId","foreign":"$id","kind":"left","as":"customer"}],
  "columns":[{"as":"customerName","expr":"row.customer?.name ?? '未登録'"}],
  "params":{"min":100},
  "where":"row.amount >= params.min && row.customer?.active === true",
  "sort":[{"field":"amount","desc":true}],
  "limit":50
}
```

- filters、結合、計算列、where、集計、並べ替え・ページ分割の順に処理します。left または inner の等値結合で、local の ID 配列は行に展開します。結合先に filters、groupBy、metrics を設定したサブクエリを使えます。
- クロス集計は groupBy の行項目、pivot の列項目、metrics の集計を各1つ指定します。結果は `col:` で始まる最大128列です。
- `"mutation":{"action":"update","values":[{"as":"price","expr":"row.price + params.delta"}]}` で変更を定義できます。create のみ target で別の追加先を指定できます。delete では values は不要です。結合・集計との併用はできません。
- プレビューは操作対象の読み取りです。保存したクエリを実行して対象を確認し「操作を実行」を選択します。現在の limit と offset の範囲だけが一括処理されます。画面では定義と対象 ID・revision を再確認します。

## リレーション

コレクションの「リレーション」で、参照元に保存する ID 項目、参照先、表示項目を設定します。通常は子から親への単一参照、`one:true` は一対一、`many:true` は ID 配列による多対多です。フォームで参照先を選び、コレクションの詳細で逆参照を確認できます。

削除時は既定で参照が残る削除を拒否します。`onDelete` を unlink にすると参照を外し、cascade にすると参照元を削除します。必須項目や一意制約に違反すると全体を取り消します。ID は固定です。単一参照の `"onUpdate":{"customerName":"name"}` は親更新時に親の name を子の customerName にコピーします。参照時に最新値を使う場合は JOIN を利用します。

## API・移行と上限

[OpenAPI](../api/openapi.yaml) のパスは `/api/v1` が起点です。`POST /evaluate` は値と予定操作を返すだけです。`/collections/{collection}/calculate` は保存前の試算、`/query` と `/queries/{slug}/run` は読み取り、`/queries/{slug}/apply` と `/transaction` は編集権限を要する書き込みです。権限は操作の実行時に確認します。[MCP の設定](mcp.md) も参照してください。

- 式は各 2,048 バイト、スクリプトは 8,192 バイトです。evaluate は最大64式、32操作、100ミリ秒、30,000回の処理カウント、値のサイズ等の計算予算 1 MiB です。アクション連鎖は深さ8、呼び出しを含む64ステップを上限とします。
- クエリは既定100件、最大500件ずつ返します。等値・日時条件、簡単な件数取得とページ分割は PostgreSQL で実行します。複雑な条件では候補行・結合先・結合結果が各50,000件以内になるよう絞ってください。結合は5個、計算列は32個までです。連鎖を含む一括書き込みは500件までです。
- JSON Bundle では計算列・関連を collections、保存済みクエリを queries、変数・アクションを pages の designer に保存します。個別出力時は参照先、共通アクションを持つページ、サブフォームも移行してください。Import 前にスクリプト・操作クエリ・外部送信先を確認してください。

設計時には NocoBase の [イベントフロー](https://docs.nocobase.com/flow-engine/event-flow) と [変数](https://nocode.docs.nocobase.com/interface-builder/variables) を参考に、イベントから操作を呼び出す構成と、画面データを参照する仕組みを分けました。
