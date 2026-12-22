# narou-viewer

小説家になろう・カクヨムの作品と、手元の EPUB を同じ本棚で管理できる、個人向けの非公式ビューアです。自分の PC やサーバーに作品を保存し、ブラウザで縦書き・横書きを切り替えて読めます。

[主な機能](#主な機能) · [スクリーンショット](#スクリーンショット) · [クイックスタート](#クイックスタート) · [利用上の注意](#利用上の注意) · [開発](#開発)

## 主な機能

- **作品の取り込み** — 小説家になろう・カクヨムの作品をダウンロードできます。手元の [EPUB](docs/epub.md) はシリーズごとに取り込み、巻の並べ替えや改訂版への差し替えができます。
- **本棚** — 作品詳細の「表示タイトルを編集」で元のタイトルを残したまま一覧の表示タイトルを変更できます。作品ごとの読書状態や保存容量、[書籍化情報と表紙](docs/publication-info.md)を確認できます。ISBN 登録時の表紙取得には既定で Open Library を使います。既存の表紙は「管理」→「表紙を一括更新」で移行できます。作品の「書籍情報」では、ISBN がなくても画像の選択・貼り付け・定型作成・AI 背景生成から表紙を登録できます。
- **リーダー** — 縦書き・横書きを切り替え、フォント、文字サイズ、行間、余白、配色を調整できます。[タップや矢印キーでのページ送り](docs/reader-controls.md)と音声読み上げにも対応しています。
- **読書の記録** — 読書位置と栞を保存できます。[作品メモ](docs/novel-memos.md)には Markdown と画像を残せます。
- **文字列置換** — 原文を残したまま、作品ごとに指定した語句を置き換えて表示できます。

### AI 機能（任意）

標準の Compose 構成では、起動前に [マスターパスフレーズの環境変数](docs/deployment.md#env) `AI_GENERATION_SETTINGS_MASTER_PASSPHRASE` を `.env` またはシェルで設定します。起動後に「AI機能」の「設定」で OpenRouter の API キーを保存してください。送信される情報と料金については[利用上の注意](#利用上の注意)を確認してください。

- **[作品ガイド](docs/extraction.md)** — 登場人物や用語を一覧にまとめ、物語の舞台の[地図](docs/world-map.md)を生成できます。
- **[読書AI](docs/reader-ai-assistant.md)** — どの話まで参照するかを選んで、作品の内容について質問できます。
- **[挿絵](docs/novel-memos.md#話のai挿絵)** — 読んでいる場面の挿絵を生成できます。
- **[本文校正](docs/reader-ai-proofread.md)** — 話ごとに本文を校正し、原文と切り替えて表示できます。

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

- 読書AI・人物や用語の抽出・校正・地図や挿絵の案の作成では、質問、Web 小説や EPUB の本文・抜粋・要約用テキスト、人物や用語の情報などを設定した送信先に送ります。
- AI 表紙は通常、入力した説明と構図の指定を OpenRouter に送信します。表紙用タイトル、改行、文字サイズ、タイトルと作者名の上下位置は生成後に端末内で調整できます。「冒頭の最大5話から題材を選ぶ」をオンにして生成すると、未読を含む冒頭最大5話の本文（各4,000文字まで）を OpenRouter 経由で文章モデルに送り、作成した情景案を画像モデルに送ります。「アニメ風、明るめの配色」などの追加指定は任意で、入力すると両モデルに送信します。説明に本文・抜粋・要約を含めた場合、その内容も送信されます。保存しなくても生成ごとに課金される場合があります。定型表紙は端末内で作成します。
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
