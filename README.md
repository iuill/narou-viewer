# narou-viewer

![Go](https://img.shields.io/badge/Go-1.27.5-00ADD8?logo=go&logoColor=ffffff)
![TypeScript](https://img.shields.io/badge/TypeScript-7-3178C6?logo=typescript&logoColor=ffffff)
![React](https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=111111)
![Vite](https://img.shields.io/badge/Vite-8-646CFF?logo=vite&logoColor=ffffff)
![Bun](https://img.shields.io/badge/Bun-1.4-000000?logo=bun&logoColor=ffffff)
![Docker](https://img.shields.io/badge/Docker-compose-2496ED?logo=docker&logoColor=ffffff)
![Dev Container](https://img.shields.io/badge/Dev_Container-ready-0A7ACA?logo=visualstudiocode&logoColor=ffffff)
![License: MIT](https://img.shields.io/badge/License-MIT-2E8B57)

narou-viewer is an unofficial self-hosted web novel viewer for personal reading
workflows.

narou-viewer は、Web 小説を自分の環境に保存し、ライブラリ管理、リーダー、栞、読書位置、AI 支援機能をまとめて扱う個人利用向け self-hosted viewer です。

## 主な機能

- [EPUB の取り込み](docs/epub.md)。手元のリフロー型の書籍を元ファイル名とともにシリーズ単位で保存します。シリーズ名の変更、ドラッグや上下ボタンによる巻の並べ替え、改訂版への差し替えができます。解析の改善を反映するには、同じ EPUB をもう一度選んで登録済みの巻に差し替えます。AI 機能を使うと EPUB の本文・抜粋が外部の AI サービスに送信されることがあります。
- 小説家になろう / カクヨム作品の取得 sidecar と連携したローカルライブラリ管理
- PC / スマホ / タブレット向けの本文リーダー。Bluetooth キーボードなどの左右矢印キーでページ送りに対応
- 取得済み本文 HTML の表示用整形と、段落、ルビ、画像の reader 向け正規化
- 縦書き / 横書き、文字サイズ、行間、余白などの組版調整
- 明暗テーマや紙面テーマの切り替え、本文フォントの切り替え
- 話単位の既読位置、栞、読書状態の保存
- [作品ガイド](docs/extraction.md)では、人物・用語の確認や、読んだ範囲からの[地図用プロンプト・地図画像の生成](docs/world-map.md)ができます
- ライブラリの「AI機能」では、人物・用語の抽出、地図、挿絵の処理履歴と、機能別のトークン数・料金を確認できます
- Markdown と添付画像を保存できる [作品メモ](docs/novel-memos.md)。作品ガイドで採用した地図画像もここに残ります
- 本文画面の読書メニューから、その話の[AI挿絵](docs/novel-memos.md#話のai挿絵)を作成できます。新しい挿絵は縦長（幅3：高さ4）で生成するよう指定します。画風はライトノベル風・モノクロ挿絵風・水彩風・水墨画風・アメコミ風・油彩風から選べます。EPUB・Web小説とも、表示ページで最初に見える本文段落の直後に挿絵を入れます。本文中の明示的な改行（`<br>`）も段落の区切りです。段落が次ページに続く場合は生成前にお知らせします。挿絵案の作成時は、その段落末までの本文と作成済みの場面名、直前最大2話の本文または抜粋と、人物の容姿確認に使う人物一覧の容姿・以前の話の検索抜粋が AI 生成設定の送信先に送られることがあります。「前話を振り返る」では目次順で直前1話の本文または抜粋だけを同じ送信先に送り、短いあらすじと挿絵案を確認できます。どちらの場合も、画像生成を選ぶと画風・構図・容姿の指定を OpenRouter に送ります
- 本文リーダーの音声読み上げ、速度・音声・ルビ読み設定
- 通信が切れたときに、開いていた画面へ戻りやすくする最低限のオフライン補助
- 作品ごとのストレージ使用量表示
- AI 生成のキャラクター・用語一覧と、AI チャットによる小説内容の確認・整理
- 原文を保持したまま話単位で生成・切り替えできる AI 本文校正
- 原文を保持したまま作品単位で登録できる複数の文字列置換ルール
- 書籍化情報やカバー候補を扱う publication 情報表示

取得済みの原文や保存済み HTML は変更しません。通常の本文整形は表示時の正規化として行い、任意の AI 本文校正も原文とは別の派生データとして保存して切り替え表示します。

## スクリーンショット

合成 fixture を使った画面例です。

<!-- markdownlint-disable MD033 -->

ライブラリ画面では、保存済み作品、読書状態、取得状況、AI 機能の状態を一覧できます。

<img src="docs/assets/library-desktop.png" alt="ライブラリ画面" width="900">

「AI機能」の「利用状況」では、全期間の機能別合計と、絞り込んだ最近の利用履歴を確認できます。
「AI処理の履歴」の失敗タブには地図やAI挿絵の失敗も表示します。ライブラリの「抽出の失敗」は人物・用語の抽出のみを数えます。

<img src="docs/assets/ai-usage-desktop.png" alt="AI機能の利用状況と機能別の料金" width="900">

スマホ幅の本文表示では、縦書き本文、ページ送り、下部の読書操作を片手で扱えるようにしています。本文の中央をタップするか、下部のボタンを押すと「読書メニュー」が開きます。作品メモは読書操作のグループにあり、読書AI・作品ガイド・AI挿絵は「AIで知る・作る」グループにまとまっています。「読書設定」の「下部ボタン」から、この端末でよく使う操作を選べます。詳しくは [本文リーダーの操作](docs/reader-controls.md) を参照してください。

<img src="docs/assets/reader-mobile.png" alt="モバイルのリーダー画面" width="320">

本文から作った作品メモは、その話より前では題名ごと折りたたみます。編集画面の「表示開始」で、別の話や「常に表示」に変更できます。

読書AIパネルでは、開いている話数までをネタバレ境界として、作品内の人物や状況を確認できます。質問を送信すると、質問や作品本文の抜粋、ツールが取得した人物・用語情報が外部 AI サービスへ送られる場合があります。

<img src="docs/assets/reader-ai-desktop.png" alt="読書AIパネル" width="900">

作品ガイドの「人物」「用語」タブでは、ネタバレ境界を指定して抽出し、並列workerの進み具合と生成済みの人物・用語を同じパネルで確認できます。

<img src="docs/assets/reader-extraction-desktop.png" alt="作品ガイドの人物・用語・地図タブと並列抽出の進捗" width="900">

本文画面の設定から、明るさや色味の異なる5つのテーマを選べます。選んだテーマはライブラリなどのトップ画面にも適用されます。

森林テーマ:

<img src="docs/assets/reader-theme-forest.png" alt="森林テーマの本文表示" width="720">

深海テーマ:

<img src="docs/assets/reader-theme-ocean.png" alt="深海テーマの本文表示" width="720">

ミッドナイトテーマ:

<img src="docs/assets/reader-theme-midnight.png" alt="ミッドナイトテーマの本文表示" width="720">

<!-- markdownlint-enable MD033 -->

## 利用上の注意

narou-viewer は非公式ツールです。小説家になろう、カクヨム、株式会社ヒナプロジェクト、株式会社KADOKAWA とは無関係です。

- 小説家になろう / カクヨム等の実サイト fetcher は、利用者自身の責任で、各サイトの利用規約と権利者の条件に従って使ってください。
- 取得済みデータを公開、共有、再配布する用途を想定していません。
- 実サイトへの高頻度アクセスや機械的な連続取得を避けてください。実装上の rate limit / retry / timeout / cancel は維持しますが、利用時のアクセス頻度にも注意してください。
- cloud LLM 連携は opt-in です。API key を設定しない状態では外部 LLM provider への生成リクエストは行いません。
- AI 機能を有効化した場合、設定した外部 LLM provider に本文またはその抜粋・要約用テキストが送信される場合があります。地図用プロンプトの生成時には、指定したネタバレ境界内の用語と本文の一部が送信されます。地図画像の生成時は地図用プロンプトを OpenRouter に送信し、利用料金が発生する場合があります。
- 人物・用語抽出の予備モデルは任意です。「AI機能 > 設定 > 人物・用語抽出」で予備モデルを設定すると、失敗したバッチの本文や抽出候補を OpenRouter 経由で設定済みの予備モデルの提供元にも送信し、各試行で課金される場合があります。詳細は [予備モデルによる再試行](docs/extraction.md#予備モデルによる再試行) を参照してください。

## クイックスタート

[`docker-compose.prod.yml`](docker-compose.prod.yml) は、ローカルまたは任意の self-host 環境で試せる compose サンプルです。TLS や認証は含まないため、公開する場合は前段の reverse proxy、VPN、tunnel などで設定してください。

```bash
docker compose -p narou-viewer -f docker-compose.prod.yml up --build
```

既定では同一 host の `http://localhost:8080` で開けます。ポートを変える場合は次のように指定します。

```bash
NAROU_VIEWER_HTTP_PORT=18080 \
  docker compose -p narou-viewer -f docker-compose.prod.yml up --build
```

`narou-viewer` は Compose project 名であり、同じ data volume を使う停止、起動、backup、診断でも同じ値を指定します。
別の project 名を使う場合は `.env` の `COMPOSE_PROJECT_NAME` などへ記録し、checkout directory 名から暗黙に決めないでください。

既定では `viewer-web` を host の `127.0.0.1:8080` に bind します。公開 host では前段の reverse proxy、VPN、tunnel などから転送してください。外部 interface へ直接 bind する場合は、TLS と認証を別途設定したうえで `NAROU_VIEWER_HTTP_BIND=0.0.0.0` を明示してください。

compose の主な service:

- `viewer-web`: Nginx。`deploy/viewer-web/Dockerfile` で build した静的ファイルを配信し、`/api/*` を `viewer-api` へ転送して同一 origin にまとめます。
- `viewer-api`: `deploy/viewer-api-go/Dockerfile` で build した API service
- `novel-fetcher`: 取得 sidecar。既定の取得 backend として viewer-api から使います。
- `shared-data-init`: 初回起動時に `shared-data` の必要ディレクトリと所有者を整える one-shot service。
- `shared-data`: `viewer-api` と `novel-fetcher` が共有する named volume

注意:

- `shared-data` は初期状態では空です。起動時に `shared-data-init` が `/data/novel-fetcher` と `/data/state` を作成し、non-root container から書き込める所有者へ補正します。
- `novel-fetcher` の `33006` は publish しません。取得 sidecar 連携は `viewer-api` の `/api/fetcher/*` 経由で扱います。
- `novel-fetcher` の既定 User-Agent は実サイト互換性のため browser-like な値です。ツール名を識別できる UA は既定では送りません。利用者の運用方針に応じて、compose の `.env` や shell environment から `NOVEL_FETCHER_USER_AGENT` で上書きできます。
- この compose 自体は TLS や認証を終端しません。インターネットへ公開する場合は、Caddy、Traefik、Nginx、Cloudflare Tunnel、VPN など任意の前段で TLS と認証を設定してください。
- AI / Google Books 連携に必要な任意 env は、shell か compose の `.env` から渡せます。API key を設定しなければ cloud LLM provider への生成リクエストは行いません。

## ドキュメント

- 入口: [`docs/README.md`](docs/README.md)
- アーキテクチャ: [`docs/architecture.md`](docs/architecture.md)
- 品質目標: [`docs/quality-goals.md`](docs/quality-goals.md)
- 機能別仕様: [`docs/extraction.md`](docs/extraction.md), [`docs/publication-info.md`](docs/publication-info.md), [`docs/reader-ai-assistant.md`](docs/reader-ai-assistant.md), [`docs/reader-ai-proofread.md`](docs/reader-ai-proofread.md), [`docs/state-schema-policy.md`](docs/state-schema-policy.md)
- 開発手順: [`docs/development.md`](docs/development.md)
- テスト方針: [`docs/testing/testing-strategy.md`](docs/testing/testing-strategy.md), [`docs/testing/e2e-setup.md`](docs/testing/e2e-setup.md)
- self-host とデプロイ方針: [`docs/deployment.md`](docs/deployment.md)
- AI 実験・評価手順: [`docs/ai-experiments.md`](docs/ai-experiments.md)
- エージェント向け手順: [`docs/README.md` の Skills 索引](docs/README.md#エージェント向け-skills)

## 開発

ローカルの Go コマンドは Go 1.27.5 (`GOTOOLCHAIN=local`) を使用します。Dev Container では同じバージョンが導入されます。

日常的な確認では、まず lint と高速テストを実行します。

```bash
bun run lint
bun run test:unit
```

build まで含めて確認する場合:

```bash
bun run verify:fast
```

E2E まで含めた最終確認:

```bash
bun run verify
```

`novel-fetcher` を変更した場合:

```bash
bun run verify:novel-fetcher
```

Dev Container、worktree、toolchain、E2E fixture の詳細は [`docs/development.md`](docs/development.md) を参照してください。

## プロジェクト構成

- `apps/viewer-api-go`: viewer-api。開発 / E2E / self-host compose の既定 API
- `apps/viewer-web`: React + Vite + TypeScript
- `services/novel-fetcher`: 取得 sidecar
- `.devcontainer/`: Dev Container 定義
- `docs/`: 設計、開発、運用、テスト、機能別仕様
- `.agents/skills/`: エージェント向けの反復手順

## ライセンス

MIT License です。

関連ファイル:

- [`LICENSE`](LICENSE)
- [`NOTICE.md`](NOTICE.md)
- [`SECURITY.md`](SECURITY.md)
- [`CONTRIBUTING.md`](CONTRIBUTING.md)
