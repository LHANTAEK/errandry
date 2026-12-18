<h1 align="center">Errandry</h1>

<p align="center"><b>エージェントに渡すのは鍵ではなく、おつかいです。</b></p>

<p align="center">
自分の権限のうち、範囲を区切った一部だけを AI エージェントに任せるための、オープンなプロトコルと小さなツールです。<br>
このフォルダだけ、2 時間だけ、5 万ウォン未満の切符を 1 枚だけ。あなたが署名し、操作のたびに検査します。
</p>

<p align="center">
<a href="README.md">English</a> | <a href="README.ko.md">한국어</a> | <a href="README.zh-CN.md">简体中文</a> | <a href="README.es.md">Español</a> | <b>日本語</b>
</p>

<p align="center">
<a href="https://github.com/LHANTAEK/errandry/actions/workflows/ci.yml"><img src="https://github.com/LHANTAEK/errandry/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
<img src="https://img.shields.io/badge/spec-0.1%20experimental-orange" alt="spec 0.1 experimental">
<img src="https://img.shields.io/badge/conformance-110%20vectors%2C%202%20implementations-brightgreen" alt="110 vectors, 2 implementations">
<a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="Apache-2.0"></a>
</p>

<p align="center"><img src="docs/assets/demo.gif" alt="台本どおりに動くエージェントが、許可されたフォルダだけを読み、それ以外はすべて拒否され、そのあと所有者が署名した上限の範囲内で列車の切符をちょうど 1 枚買う様子" width="900"></p>

## 問題

アシスタントに、列車の切符を 1 枚買ってもらうとします。いまそれをするには、アシスタントがあなたとしてログインします。
その瞬間から、あなたのパスワードでできることを何でも、好きなだけ長く実行でき、相手のサービスからはあなたと区別がつきません。

サービス側はこれに気づいています。2026 年、米国の連邦控訴裁判所は、Amazon とある AI 企業の訴訟について、争いの核心は
「Perplexity が user-agent 文字列を使わないと決めたこと」だったと書きました
（[判決文](https://cdn.ca9.uscourts.gov/datastore/opinions/2026/08/04/26-1444.pdf)）。ある航空会社は運送約款を書き換え、
AI エージェントの利用を禁じました。「乗客または他の個人がその行動を監督または承認しているかどうかにかかわらず」という文言付きです
（[報道](https://onemileatatime.com/news/united-airlines-bans-ai-agents-protect-customers/)）。
韓国では数週間のうちに、Naver、Coupang、韓国鉄道公社、Musinsa、そして携帯 3 社すべてが、ひとつのアシスタントアプリを締め出しました。
携帯各社は理由を述べています。「顧客本人かどうか、権限が委任されたかどうかを明確に確認できない」
（[韓国語の報道](https://www.ddaily.co.kr/page/view/2026120411371998928)）。

その結果、エージェントがサービスに入る方法は 2 つしかありません。あなたになりすますか、ブロックされるか。
前者はあなたにとって危険で、サービス側には誰が来たのか見えません。後者はエージェントを使う意味そのものを捨てています。

欠けているのは、人が毎日している、ごく普通のことです。**おつかいを頼むこと。**
あそこへ行って、これをして、この金額を超えないで、6 時までに戻ってきて。
責任を持つ人が書いたメモを持たせ、店の人はそのメモを確かめます。

## Errandry とは

**委任（grant）。** エージェントが何を、どこで、いくらまで、いつまでしてよいかに、あなたが署名します。
エージェントはそれを広げることも、延ばすこともできません。

**執行者（enforcer）。** リソースを守る側（Mac のフォルダ、店のアカウント）が、操作のたびに委任と照らし合わせます。
自分で計算した事実と、自分で管理するカウンタで確かめます。モデルに「これは大丈夫か」と尋ねることはありません。

**レシート（receipt）。** エージェントからのリクエストごとに、執行者が自分の判定に署名し、鎖のようにつなぎます。
エージェントが何をして、何を断られたのかを、あとから確認できます。

すでに使われているエージェントと一緒に動きます。エージェントは誰でも作れ、どこにも登録する必要がありません。
エージェントの鍵が証明するのは「同じ鍵がまた頼んでいる」ことだけです。できることはすべて委任から生まれます。

## 60 秒で試す

アカウントも、API キーも、モデルも不要です。macOS か Linux に [Go](https://go.dev/dl/) 1.25 以降だけ用意してください。

```sh
go run github.com/LHANTAEK/errandry/cmd/errandry@latest demo
```

上の録画と同じ内容が、あなたのマシンで動きます。ローカルの執行者と、127.0.0.1 で動くテスト用の予約サービスです。
画面に出る結果はどれも、それらが実際に下した判定です。作り物の画面はありません。

## 自分のエージェントで使う

```sh
go install github.com/LHANTAEK/errandry/cmd/errandry@latest   # $(go env GOPATH)/bin に入ります

errandry init                                      # 自分の鍵と空の状態を作る
errandry install claude-code                       # codex、gemini、hermes、opencode、goose も可
claude mcp add --scope user errandry -- errandry mcp --agent claude-code
```

これでエージェントは Errandry のツールを持ちますが、委任はひとつもありません。おつかいを頼みます。

```sh
errandry allow claude-code read ~/Documents/meetings --for 2h
```

```text
claude-code may now, for 2h 0m:
  - list, read in ~/Documents/meetings; no dotfiles
grant g_KjOWbqgS   stop it with: errandry revoke g_KjOWbqgS
```

エージェントが範囲の外に手を伸ばすと、拒否のメッセージが、何が必要かをそのまま伝えます。

```text
no_permission
The owner can allow it with: errandry allow claude-code read ~/Documents/private --for 2h
```

| したいこと | 入力 |
|---|---|
| フォルダに新しいファイルを作らせる | `errandry allow claude-code write ~/notes` |
| 既存ファイルの置き換えを、確認なしで 5 回まで許す | `errandry allow claude-code write ~/notes --overwrite 5` |
| `.ics` ファイルのフォルダから今日の予定を読ませる | `errandry calendar-source ~/calendars` のあと `errandry allow claude-code calendar today` |
| 待っている置き換えや削除を 1 件承認する | `errandry approve` |
| 各エージェントがいまできることを見る | `errandry status` |
| いますぐ全部止める | `errandry revoke --all` |
| 何が起きたかを見る | `errandry log` |

委任は、指定しなければ 8 時間で切れます。ドットで始まるファイルは `--hidden` を付けたときだけ対象になります。
書き込みの委任では、新しいファイルの作成はすぐに通ります。置き換えと削除は、あなたを待ちます。
エージェントには `approval_required` が返り、`errandry approve` がその操作を新しい内容も含めてそのまま見せたうえで、
その 1 件を承認するかを尋ねます。

> **頼る前に必ず読んでください。** 普通のノート PC では、あなたのユーザーで動くプログラムは、Errandry を通さずにファイルへ届き、
> Errandry 自身の鍵ファイルも読めます。制限のないシェルを持つエージェントは、そういうプログラムです。
> Errandry はそれを隠しません。`errandry status` が保護レベルを報告し、0.1 ではローカルのすべてのパスが GUARDED までです。
> [保護レベル](docs/protection-tiers.md)を参照してください。

## 仕組み

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/architecture-dark.svg">
  <img src="docs/assets/architecture-light.svg" alt="所有者が委任に署名し、エージェントが呼び出しごとに署名し、執行者が判定してレシートに署名する。コアは固定で、バインディングとプロファイルは開かれている。" width="900">
</picture>

3 つの問いと、3 つの鍵。**何を任せたのか。** 委任にある所有者の署名が答えます。
**誰が頼んでいるのか。** 呼び出しごとのエージェントの署名が答えます。
**いま、これを実行してよいか。** 執行者が判定し、その判定をレシートに署名します。

「今日、釜山行きの KTX を 1 席。49,999 ウォンを 1 ウォンも超えないこと」という一文は、委任の中でこういう許可になります。

```json
{
  "id": "buy",
  "resource": "rail:tickets",
  "actions": ["rail.purchase"],
  "constraints": {
    "train_type":     {"op": "in",  "value": ["KTX"]},
    "to":             {"op": "eq",  "value": "BUSAN"},
    "seats":          {"op": "max", "value": 1},
    "total_krw":      {"op": "max", "value": 49999},
    "departure_date": {"op": "eq",  "value": "2026-12-19"}
  },
  "allowances": ["tickets", "spend"]
}
```

左側の項目は、エージェントが主張する値ではありません。サービスが自分で発行し、変更できないオファーから
**サービス自身が計算した事実**です。`tickets` と `spend` はサービスが管理するカウンタで、購入 1 回、合計 49,999 ウォンを表します。
だからこそ、上限を書いた人と、それを執行するサービスが、同じ意味で読めます。

コアは意図して小さくしてあります。署名付きオブジェクトが 5 つと、12 の順序付きステップからなる判定手順が 1 つ。
ここが土台で、動かしません。テストでは 12 件のリクエストが 1 枚の切符を同時に奪い合い、通るのは 1 件だけです。
取り消しは次のリクエストから効きます。同じ操作をもう一度送ると、二重に買うのではなく、記録済みの結果が返ります。
それ以外は上に開いています。新しい種類のリソースは新しいプロファイル、新しい通信路は新しいバインディングとして加わり、
どちらもコアを変えません。

## サービス運営者の方へ

ユーザーのアカウント内で動くエージェントは、通常のリクエストにヘッダーを 1 つ足して送ります。
パスワードもセッションも持ちません。

```http
POST /purchase HTTP/1.1
Errandry-Invocation: eyJhbGciOiJFUzI1NiIsImtpZCI6...

{"offer_id":"of_0001","seats":1}
```

ユーザーは自分のアカウントに公開鍵を一度登録しています。このヘッダーは、まさにこのメソッド、この URL、
このボディに対するエージェントの署名であり、その鍵で署名された委任のもとにあります。判定するのはあなたです。
どのエージェントを、どんな理由で断る権利も残り、許可した内容の署名付き記録が手元に残ります。

- [`rail/`](rail)：Go で書いたテスト用の予約サービス（メモリ上で動作、サインインは代用品）と、そのシナリオテスト
- [`verifier-node/`](verifier-node)：同じ判定エンジンの Node 実装。外部依存なし
- [HTTP バインディング](spec/v0.1/http-binding.md)：仕様

## しないこと

- **プロンプトインジェクションは止めません。** 乗っ取られたエージェントも、委任が許すことは実行できます。
  Errandry は被害の範囲を区切り、証拠を残します。
- **操作の組み合わせは判断しません。** 非公開ファイルを読むことと、許可されたメッセージを送ることは、
  それぞれ許可された 2 つの操作です。
- **迂回する道は守れません。** すでにログイン済みのブラウザや、制限のないシェルがそうです。
  Errandry はそのことをパスごとに示します。
- **あなたが誰かを証明せず、誰が責任を負うかも決めません。**
- **外部監査は受けていません。** 0.1 は実験段階です。お金や本番データの前には置かないでください。

[脅威モデル](spec/v0.1/threat-model.md)に、保証する項目、目的としない項目、既知の穴をすべて記しています。

## 仕様を信頼できる理由

参照エンジン（Go）と検証器（JavaScript）は、別々の作者が書きました。2 人目は仕様の文章だけをもとに作業し、
1 人目のコードを読むことは許されませんでした。どちらも同じ [110 個のベクタ](conformance)に合格し、
ベクタの期待結果は手で書かれています。敵対的なレビューと 2 つ目の実装の過程で、仕様と参照エンジンにまたがる指摘が 23 件あり、
0.1 までにすべて修正しました。そのうち 1 件は参照エンジンに実際に開いていた穴で、参照エンジン自身のテストは
それを見逃していました。経緯は[設計の根拠](docs/design-rationale.md)にあります。

どちらの実装にも、サードパーティへの依存はありません。

## 位置づけ

Errandry は、新たなエージェント ID の仕組みでも、新しいログイン方式でもありません。リクエストの署名、
サービスの発見、サインインは、[Web Bot Auth](https://datatracker.ietf.org/doc/html/draft-ietf-webbotauth-httpsig-protocol)、
[Poppy](https://personalagentprotocol.org/docs/1.0/spec)、[AAuth](https://openid.net/wg/aauth/)、OAuth が整えつつあります。
Errandry が扱うのは、それらが空けている部分です。人が署名する委任、リソースが操作ごとに下すべき判定、そしてレシート。
それらの中に載せられるように書かれています。[関連する取り組み](docs/related-work.md)に比較があり、
他が先を行っている点も書いています。

## 現状とロードマップ

| | |
|---|---|
| 現在（0.1） | コア、ローカルバインディング（ファイル、カレンダー）、HTTP バインディング、テスト用予約サイト、ベクタ 110 個、実装 2 つ |
| 実験的 | スポンサープロファイル：サービスは、エージェントの背後に責任を負う人がいることだけを知り、名前は知りません |
| 次 | 署名のたびに指紋を求める、ハードウェア保管の所有者鍵。エージェントホスト向けサンドボックス設定の生成。メールとメッセージのプロファイル。ビルド済みバイナリ。 |
| その後 | HTTP Message Signatures 上のバインディング。Poppy と OAuth 向けアダプタ。複数のエージェントを経由する委任。 |

## ドキュメント

| 仕様 | ガイド |
|---|---|
| [コア](spec/v0.1/core.md) | [保護レベル](docs/protection-tiers.md) |
| [ローカルバインディング](spec/v0.1/local-binding.md) | [設計の根拠](docs/design-rationale.md) |
| [HTTP バインディング](spec/v0.1/http-binding.md) | [関連する取り組み](docs/related-work.md) |
| [スポンサープロファイル](spec/v0.1/sponsor-profile.md) | [適合性ベクタ](conformance) |
| [脅威モデル](spec/v0.1/threat-model.md) | [セキュリティポリシー](SECURITY.md) |

仕様とガイドの本文は英語です。

## コントリビュート

3 つ目の実装、新しいベクタ、別のエージェントホスト向けアダプタ、あなたが運用するリソースのプロファイルを歓迎します。
[CONTRIBUTING.md](CONTRIBUTING.md) をご覧ください。弱点を見つけたら [SECURITY.md](SECURITY.md) をご覧ください。

名前は *errand*、おつかいから取りました。韓国語では 심부름。誰かの代わりに、メモを 1 枚持って出かける小さな用事です。

## ライセンス

[Apache-2.0](LICENSE)
