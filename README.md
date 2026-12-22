# narou-viewer

小説家になろう・カクヨムの作品と、手元の EPUB を同じ本棚で管理できる、個人向けの非公式ビューアです。自分の PC やサーバーに作品を保存し、ブラウザで縦書き・横書きを切り替えて読めます。

![Web 小説と EPUB を同じ本棚で管理し、縦書き・横書きや配色を選んで読めます。読書AIには、読んだ話までに絞って質問できます。](docs/assets/feature-overview.webp)

[主な機能](#主な機能) · [スクリーンショット](#スクリーンショット) · [クイックスタート](#クイックスタート) · [利用上の注意](#利用上の注意) · [開発](#開発)

## 主な機能

- **作品の取り込み** — 小説家になろう・カクヨムの作品をダウンロードできます。手元の [EPUB](docs/epub.md) はシリーズごとに取り込み、巻の並べ替えや改訂版への差し替えができます。
- **本棚** — 表示タイトルを編集し、読書状態や保存容量を確認できます。[書籍情報と表紙](docs/publication-info.md)では、Open Library からの一括取得や ISBN 不要の表紙登録ができます。Google Books は既定で無効です。
- **リーダー** — 縦書き・横書きを切り替え、フォント、文字サイズ、行間、余白、配色を調整できます。[タップや矢印キーでのページ送り](docs/reader-controls.md)と音声読み上げにも対応しています。
- **読書の記録** — 読書位置と栞を保存できます。[作品メモ](docs/novel-memos.md)には Markdown と画像を残せます。
- **文字列置換** — 原文を残したまま、作品ごとに指定した語句を置き換えて表示できます。

### AI連携機能

OpenRouter と連携すると、読書をサポートするさまざまな AI 機能が使えます。AI を設定しなくても、作品の取り込みや読書はできます。

「この人、誰だっけ？」「前回はどこまで進んだ？」というときに、読みかけの作品を開いたまま調べられます。読書AI と作品ガイドが参照するのは、既定では前話までです。「現在話を含む」をオンにすると、今開いている話も対象になります。

![『月の港』の例。手紙の差出人ルカを作品ガイドで調べ、月の港と北の塔の位置を地図で確認し、挿絵や表紙を作れます。](docs/assets/ai-overview.webp)

#### 読みながら調べる・振り返る

- **[読書AI](docs/reader-ai-assistant.md)** — 本文の気になる言葉を選んで「読書AIに聞く」を押すと、質問の下書きができます。EPUB では参照範囲を「前巻まで」にも絞れます。
- **[作品ガイド](docs/extraction.md)** — 登場人物や作品独自の用語を一覧にまとめます。本文で名前や用語を選ぶと、登録済みの説明をその場で読めます。
- **[前話の振り返り](docs/novel-memos.md#前話を振り返る)** — 直前の話を短いあらすじにまとめます。あらすじだけ読んで再開することも、印象的な場面を挿絵と一緒に保存することもできます。
- **[本文校正](docs/reader-ai-proofread.md)** — 話ごとに読みやすさを補正し、原文と AI 校正版を切り替えて読めます。保存した原文は変わりません。

#### 物語の世界を絵にする

- **[ワールドマップ](docs/world-map.md)** — 本文の地名や位置関係をもとに地図を描き、気に入った候補を作品メモに残せます。
- **[挿絵](docs/novel-memos.md#話のai挿絵)** — 読んでいる場面の構図や人物の容姿を調整し、水彩風やモノクロ挿絵風などの画風を選べます。保存した挿絵は本文の該当段落の直後に表示されます。
- **[表紙](docs/publication-info.md#手動表紙と表紙の作成)** — 自分で背景を説明するか、未読を含む冒頭最大5話から題材を選べます。「アニメ風、明るめの配色」などの希望を添え、生成後にタイトルや作者名の配置を調整できます。

#### AI 連携の設定

標準の Compose 構成では、起動前に [マスターパスフレーズの環境変数](docs/deployment.md#env) `AI_GENERATION_SETTINGS_MASTER_PASSPHRASE` を `.env` またはシェルで設定します。起動後に「AI機能」の「設定」で OpenRouter の API キーと使用するモデルを設定してください。画像を作る場合は画像生成モデルも必要です。

本文や抜粋などが外部の AI サービスに送信され、料金が発生する場合があります。詳しくは[利用上の注意](#利用上の注意)を確認してください。

## スクリーンショット

架空の作品を使ったスマホの縦書き表示です。画面下のボタンは「読書設定」の「下部ボタン」で変更できます。

<!-- markdownlint-disable MD033 -->

<img src="docs/assets/reader-mobile.png" alt="縦書きの本文と画面下の操作ボタン" width="300">

<details>
<summary>PC の読書テーマを見比べる（森林・深海・ミッドナイト）</summary>

<img src="docs/assets/reader-theme-forest.png" alt="森林テーマの本文表示" width="720">
<img src="docs/assets/reader-theme-ocean.png" alt="深海テーマの本文表示" width="720">
<img src="docs/assets/reader-theme-midnight.png" alt="ミッドナイトテーマの本文表示" width="720">

</details>

<details>
<summary>ライブラリと AI の利用状況を見る</summary>

<img src="docs/assets/library-desktop.png" alt="作品一覧と読書状態" width="900">
<img src="docs/assets/ai-usage-desktop.png" alt="AI の利用履歴と機能別の料金" width="900">

</details>

<details>
<summary>読書AI と作品ガイドを見る</summary>

<img src="docs/assets/reader-ai-desktop.png" alt="前話までを参照する読書AIの質問画面" width="720">
<img src="docs/assets/reader-extraction-desktop.png" alt="作品ガイドの参照範囲と人物一覧" width="720">

</details>

<!-- markdownlint-enable MD033 -->

## クイックスタート

Docker Compose が使える環境で、リポジトリのルートから次のコマンドを実行します。作品の追加や読書に AI の API キーは不要です。

```bash
docker compose -p narou-viewer -f docker-compose.prod.yml up --build
```

1. 起動した PC で <http://localhost:8080> を開きます。
2. ライブラリの「作品を追加」（画面幅が狭い場合は「取得」）を開きます。
   - **Web 小説**は、作品 URL または N コードを入力し、「ダウンロード」を押します。各サイトの利用規約と権利者の条件に従ってください。
   - **EPUB** は「EPUB を取り込む」からファイルを選び、巻名と章の内容を確認して「この巻を保存」を押します。
3. ライブラリで作品を選び、目次から読みたい話を開きます。本文の中央をタップすると「読書メニュー」が開きます。

### 保存先と接続設定

- **保存先**は Docker の名前付きボリューム `shared-data` です。同じデータを使うため、起動・停止・バックアップではプロジェクト名 `-p narou-viewer` を揃えてください。
- **ポート**は既定で `127.0.0.1:8080` です。変更するには、起動コマンドの先頭に `NAROU_VIEWER_HTTP_PORT=18080` などを付けます。
- **別の端末から読む場合**は、[接続設定の手順](docs/deployment.md#self-host-compose)で `NAROU_VIEWER_HTTP_BIND` の指定方法を確認してください。[標準の Compose 構成](docker-compose.prod.yml) は起動した PC からのみ接続でき、TLS や認証を含みません。外部に公開する場合はリバースプロキシや VPN などで通信の暗号化と認証を設定してください。

詳しくは[デプロイとバックアップの手順](docs/deployment.md)を参照してください。

## 利用上の注意

小説家になろう、カクヨム、株式会社ヒナプロジェクト、株式会社KADOKAWA とは無関係です。実サイトへの高頻度アクセスや機械的な連続取得は避けてください。取得したデータの公開・共有・再配布は想定していません。

**外部 AI との連携は任意です。** API キーを設定しない限り、外部 AI サービスへの生成リクエストは行いません。有効にすると、次の情報が送信される場合があり、利用料金が発生することがあります。

- 読書AI・人物や用語の抽出・校正・地図や挿絵の案の作成・前話の振り返りでは、質問、Web 小説や EPUB の本文・抜粋・要約用テキスト、人物や用語の情報などを設定した送信先に送ります。
- AI 表紙は説明（入力した本文・抜粋・要約を含む）と構図指定を OpenRouter に送ります。冒頭を使う場合は未読を含む最大5話（各4,000文字まで）を文章モデルに、情景案を画像モデルに、追加指定を両モデルに送ります。保存しなくても生成ごとに課金される場合があります。
- 地図や挿絵の画像生成では、地図用プロンプトや画風・構図・容姿の指定を OpenRouter に送ります。
- 人物・用語抽出で[予備モデルによる再試行](docs/extraction.md#予備モデルによる再試行)を設定すると、失敗したバッチの本文や抽出候補が OpenRouter 経由で予備モデルの提供元にも送られ、試行ごとに課金される場合があります。

ライブラリの「AI機能」から処理履歴や機能別のトークン数・料金を確認できます。

## ドキュメント

[ドキュメント一覧](docs/README.md)から、機能別の仕様、[アーキテクチャ](docs/architecture.md)、[品質目標](docs/quality-goals.md)、[テスト方針](docs/testing/testing-strategy.md)を確認できます。

## 開発

Bun workspaces でフロントエンドと検証コマンドを管理しています。Go 1.27.5 (`GOTOOLCHAIN=local`) を使用します。Dev Container の起動方法と E2E 用データの準備は[開発手順](docs/development.md)を参照してください。

| 確認する内容 | コマンド |
| --- | --- |
| 静的解析と高速テスト | `bun run lint` → `bun run test:unit` |
| 高速テストとビルド | `bun run verify:fast` |
| E2E を含む確認 | `bun run verify` |
| 作品取得サービスの整形・テスト・ビルド | `bun run verify:novel-fetcher` |

## プロジェクト構成

- `apps/viewer-web` — React、Vite、TypeScript を使った本棚とリーダー
- `apps/viewer-api-go` — 作品の参照と読書状態の保存を担う API
- `services/novel-fetcher` — Web 小説の取得サービス

## ライセンス

[MIT License](LICENSE) · [NOTICE](NOTICE.md) · [セキュリティ](SECURITY.md) · [コントリビューション](CONTRIBUTING.md)
