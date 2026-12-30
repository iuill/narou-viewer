# 開発ガイド

このドキュメントは、narou-viewer を開発・検証するための手順をまとめます。通常の self-host 起動だけなら、先に [`README.md`](../README.md) のクイックスタートを参照してください。

## Dev Container セットアップ

以下の Dev Container 手順は Linux ホストで検証しています。ネイティブ Windows ホストでは、`${localEnv:HOME}`、ホスト側の `bash`、bind mount を含む現在の初期化経路は未検証です。Windows から利用する場合は、この制約を理解したうえで WSL などの Linux 環境を優先してください。

1. このリポジトリを VS Code で開きます。
   - 複数の git worktree を別 Dev Container として同時起動する場合は、各 worktree フォルダ自体を VS Code で開きます。親フォルダを VS Code workspace として開く運用とは混ぜないでください。
   - 2 つ目以降の worktree では `.devcontainer/.env.example` を `.devcontainer/.env` にコピーし、ホスト側公開ポートを重複しない値へ変更してください。通常の単一 Dev Container では `.devcontainer/.env` は不要です。
2. `Dev Containers: Reopen in Container` を実行します。
   - `viewer-dev` には Dev Containers の `github-cli` feature 経由で `GitHub CLI` (`gh`) もインストールされます。
   - Docker CLI は `docker-outside-of-docker` feature の `moby: false` を指定して Docker 公式パッケージから導入します。Debian trixie では、この feature の既定値である `moby: true` は利用できません。
   - `viewer-dev` は `mcr.microsoft.com/devcontainers/typescript-node:5-24-trixie` を薄く拡張したイメージを使い、`ja_JP.UTF-8` ロケールを生成して `LANG` / `LC_ALL` に設定し、タイムゾーンも `Asia/Tokyo` に揃えます。Python は `python3` に加えて `python` でも呼べるようにしてあり、Go 1.27.5 (`GOTOOLCHAIN=local`) と SQLite CLI (`sqlite3`) もインストールします。
   - `postCreateCommand` では workspace 依存の `bun install` に加えて、グローバル CLI として `@github/copilot` (`copilot`) の固定版を導入します。Codex CLI はホストのstandalone版を共有します。coding agent 向けのブラウザ操作 CLIである `@playwright/cli` (`playwright-cli`) は固定版をインストールし、Go LSP の `gopls` も導入します。
   - ホストの `${HOME}/.codex/packages/standalone` は同じ絶対パスへread-onlyでbind mountされます。`codex` はこのstandalone版を実行するため、ホスト側で更新するとコンテナ側にも反映されます。standalone版が存在しない、実行権限がない、または起動できない場合は `initializeCommand` がインストール案内を表示して起動を中止します。
   - Dev Container は `${localEnv:HOME}/.codex/auth.json` だけを `/home/node/.codex/auth.json` へ read-write で bind mount します。ローカルでは Dev Container を開く前にホスト側で `codex login` を実行しておくと、その認証を複数の repository / worktree のコンテナから共有できます。`config.toml`、session、history、database、log など `.codex` 配下の他の状態は共有しません。
   - 認証ファイルがまだ存在しない場合は `initializeCommand` が権限 `0600` の空ファイルを作るため、コンテナ起動後に `codex login` できます。`auth.json` 自体が bind mount point になるため、コンテナ内の `codex logout` ではファイルを削除できない場合があります。認証情報を完全に削除する場合は、Dev Container を停止してホスト側で `codex logout` を実行するか、`${HOME}/.codex/auth.json` を削除してください。GitHub Codespaces でのこの認証 mount 経路は未検証です。ローカルホストの認証は引き継がれないため Codespace 内で別途ログインし、コンテナ内で削除できない認証情報を完全に破棄する場合は Codespace 自体を削除してください。
   - GitHub CLI はホストの `${HOME}/.config/gh` をコンテナの `/home/node/.config/gh` へ read-write で bind mountし、`GH_CONFIG_DIR` も同じコンテナ内パスへ設定します。ホストで `gh auth login` 済みなら、コンテナ内で再ログインする必要はありません。コンテナ内でのログイン、ログアウト、アカウント切り替えはホストにも反映されます。
   - GitHub CLI の設定ディレクトリがまだ存在しない場合は `initializeCommand` が権限 `0700` で作成します。GitHub Codespaces ではローカルホストの設定は引き継がれないため、Codespace 内で別途 `gh auth login` を実行してください。
   - コンテナ起動時に `.github/skills` が `.agents/skills` へのシンボリックリンクとして自動作成され、`GitHub Copilot CLI` など `.github/skills` を参照する環境から project skills として見える形になります。
3. コンテナ起動後、次を実行します。

```bash
bun run dev
```

Dev Container image には固定版の Betterleaks が含まれ、`postCreateCommand` は他の開発ツールと同じく版を確認して、不足または不一致なら checksum 検証付きで再導入します。同時に、この clone の `core.hooksPath` を `.githooks` に設定します。既存の `core.hooksPath` が別の値なら上書きせず、hook 有効化を見送って警告します。`pre-commit` は staged diff、`commit-msg` は commit message、`pre-push` は push 対象 commit の diff と message を検査します。手動確認では commit 前に `bun run security:scan:staged`、PR / push 前に `bun run security:scan:branch` を使います。fork や通常と異なるbaseへPRを出す場合は `bun run security:scan:branch -- upstream/main` のように実際のbase refを明示してください。baseを省略して走査対象commitが0件になった場合、コマンドは未検査の正常終了を避けるため失敗します。全 commit を走査する `bun run security:scan:history` は定期 CI、scanner 変更時、または明示的な全履歴 audit に限定します。

Betterleaks は Git が選んだ差分を `stdin --git-diff` で、コミットメッセージを `stdin` で検査します。`--redact` で検出値を伏せても、ファイル名や同じ行の周辺テキストが表示されることがあります。公開 CI のログにこうした情報を残さないよう、Git hook と CI の両方で `--silent` を併用し、検出箇所も表示しません。

`--no-allow-signatures` で allow marker を無効にします。検出候補を外部 API へ送信しないよう、外部検証を有効にする `-v` は指定せず、検査時に `BETTERLEAKS_VALIDATE` と `BETTERLEAKS_ANALYZE` を解除します。

Pull Request では、権限を `contents: read` に限定した独立 workflow が base から head までの commit path、追加行、message、author / committer identity を検査します。repository ruleset では `Sensitive Information / Scan commits` を required check に設定します。scanner または workflow を変更する Pull Request では `bun run test:security` の結果と権限差分を maintainer が確認し、自動 merge や review bypass は使いません。この review を信頼境界とし、自動検査は通常の開発での誤混入を検知する仕組みとして扱います。

Pull Request のタイトル、本文、通常コメント、review comment は自動検査の対象外です。編集で除去できる情報であっても機微情報を記載せず、maintainer が merge 前に内容を確認します。required check の移行時は、新しい check が Pull Request の head で成功したことを確認してから repository ruleset を差し替えます。

必要なら先に `.env.sample` を `.env.local` へコピーして値を調整してください。root の `.env.local` が存在する場合、`bun run dev` と各 app の主要 script から自動で読み込みます。シェルや CI で明示した環境変数は `.env.local` より優先されます。

`bun: command not found` になった場合は、`postCreateCommand` の反映前か、ターミナルの `PATH` に `~/.bun/bin` が入っていない可能性があります。次を一度実行してからターミナルを開き直してください。

```bash
bash .devcontainer/scripts/install-bun-and-deps.sh
```

このスクリプトは `bubblewrap` / `ripgrep` の補完、Bun 本体、workspace 依存、`Copilot CLI`、固定版の `@playwright/cli` (`playwright-cli`)、`gopls` をまとめて導入します。Copilot CLI は Dev Container のビルド時に固定版を導入します。このスクリプトでは、未導入の場合や指定した版と異なる場合にインストールします。Codex CLIはホストのstandalone版を使います。`Codex could not find system bubblewrap at /usr/bin/bwrap` という警告が出た場合も、同じスクリプトで `bubblewrap` をインストールできます。インストール後にターミナルや Codex セッションを開き直すと警告が消える想定です。

4. ブラウザで `http://localhost:5173` を開きます。`.devcontainer/.env` で `VIEWER_WEB_HOST_PORT` を変更した worktree では、そのポートを使います。
5. API の疎通確認は `http://localhost:8080/api/health` で行えます。`.devcontainer/.env` で `VIEWER_API_HOST_PORT` を変更した worktree では、そのポートを使います。
6. `bun run dev` では `viewer-web` と `viewer-api` を起動します。
7. 小説のダウンロード・更新・削除は viewer UI から行います。`novel-fetcher` sidecar は Dev Container でも外部 publish しません。

Dev Container の開発用ポートはホストの `127.0.0.1` にのみ公開します。既存環境では Dev Container を再作成すると反映されます。コンテナ外での `bun run dev` も既定では `127.0.0.1` で待ち受けます。

PWA のインストール確認を行う場合は、`bun run --filter @narou-viewer/viewer-web build` 後に `bun run --filter @narou-viewer/viewer-web preview` を使い、ブラウザで到達できる preview URL で installability を確認してください。PC なら `http://localhost:4173`、iPhone / iPad 実機ならアクセスを制限したリバースプロキシ経由の HTTPS URL を Safari で開き、共有メニューから「ホーム画面に追加」を使います。

## git worktree を Dev Container で並行利用する場合

ネイティブ Windows ホストでの現在の Dev Container 初期化経路は未検証です。Windows ホスト側で `git worktree add` すると、worktree の `.git` 参照や Git 内部メタデータに Windows パスが入り、Dev Container 内で解決できない場合があります。Windows から試行する場合も、worktree は Dev Container 内で作成してください。

既存 clone を並行開発用の親フォルダ配下へ移す場合の例:

```text
C:\path\to\repos\narou-viewer\
  narou-viewer-main\
  narou-viewer-feature-x\
```

`narou-viewer-main` を VS Code で開いて Dev Container に入った後、コンテナ内で作業ブランチ用 worktree を作成します。

```bash
cd /workspaces/narou-viewer-main
git fetch origin
git worktree add ../narou-viewer-feature-x -b feature-x origin/main
```

Dev Container 内では、現在の worktree が `/workspaces/${localWorkspaceFolderBasename}` として開かれます。`viewer-dev` には現在の worktree が従来どおり `/workspace` にも bind mount され、親フォルダは `/workspaces` に bind mount されます。

作成した worktree は Windows 側からも `C:\path\to\repos\narou-viewer\narou-viewer-feature-x` として見える想定です。そのフォルダを別 VS Code window で開き、Dev Container で reopen してください。

## 開発運用ルール

- UI の新設・変更では [UI デザインガイドライン](ui-design-guidelines.md) を参照し、画面固有スタイルを追加する前に既存の共通部品とトークンを確認してください。機能検証とは別に、ガイドラインに沿って画面を確認してください。
- Dev Container では post-create 時に機微情報検査用の Git hooks が自動で有効になります。Dev Container 外では Betterleaks を導入後、`bash scripts/install-git-hooks.sh` を一度実行してください。
- コミットメッセージは日本語で記述してください。
- Pull Request のタイトルと本文は日本語で記述してください。
- Pull Request の作成・更新前に [PR template](../.github/pull_request_template.md) を読み、ユーザーへの影響、互換性・移行、検証結果を含む各セクションを維持してください。AI エージェントにも同じ手順を `AGENTS.md` で必須化しています。
- Pull Request へ追いコミットする場合は、PR 本文の更新要否も確認し、必要であれば更新してください。
- default branch（現在は `main`）は repository ruleset `main-protection` で保護し、変更を Pull Request と required checks 経由に限定します。approval は solo 運用のため 0 件とし、未解決の review conversation は merge 前に解決します。管理者や GitHub App を含む常設 bypass は設定しません。
- required check の context または workflow job 名を変更・削除する場合は、repository ruleset の設定も同じ作業で更新してください。現在の対象条件、required checks と expected source、loose mode の採用理由、変更履歴、緊急時手順は [Issue #13 の適用結果](https://github.com/iuill/narou-viewer/issues/13#issuecomment-4979908781) を参照してください。
- Pull Request の merge には squash merge を使い、merge commit / rebase merge は使いません。GitHub repository settings は squash merge だけを許可する運用とします。エージェントはユーザーから明示的に依頼された場合だけ merge を実行します。
- merge 後は PR の base repository から対象 branch ref だけを fetchし、base branchへのfast-forwardと不要になったremote / local branchの削除確認までを一続きの作業として扱います。dirty worktree、別worktreeで使用中のbranch、ほかのopen PRが使うbranchは勝手に変更・削除しません。

## ランタイムメモ

- 開発時は `viewer-web` と `viewer-api` を `viewer-dev` コンテナ内のプロセスとして動かし、`novel-fetcher` と E2E 用常駐サービスは sidecar コンテナとして動かします。
- `bun run dev` は `VIEWER_API_DEV_CORS=1` を付けて `viewer-api` を起動し、localhost などの開発用 origin を許可します。CORS の設定はポートの公開範囲を変更しません。本番ではこの fallback を有効にせず、同一 Host または `VIEWER_API_ALLOWED_ORIGINS` の明示 allowlist だけを CORS 許可にします。
- 別端末から利用する場合はアクセスを制限したリバースプロキシで Web へ転送します。`/api` は Vite が中継します。転送時に独自の Host ヘッダーを維持する場合は、管理下のホスト名だけを `__VITE_ADDITIONAL_SERVER_ALLOWED_HOSTS` に指定します。API の許可 origin を追加する場合は、ブラウザの開発者ツールで `location.origin` を確認し、root の `.env.local` に完全一致するoriginを指定して `bun run dev` を再起動します。VPNのアドレス帯やDNS suffixは暗黙許可しません。

  ```env
  __VITE_ADDITIONAL_SERVER_ALLOWED_HOSTS=viewer-dev.example.test
  VIEWER_API_ALLOWED_ORIGINS=https://viewer-dev.example.test
  ```

  `VIEWER_API_ALLOWED_ORIGINS` の値は `http` または `https` のscheme、host、必要なportだけで構成します。末尾の `/`、path、query、fragment、userinfoを含む場合、viewer-apiは修正理由を示して起動を中止します。国際化ドメイン名はブラウザの `location.origin` と同じpunycodeで指定してください。複数指定する場合はカンマで区切ります。診断メッセージには設定値そのものを表示せず、何件目の指定に問題があるかだけを表示します。シェル、Dev Container、CIなどで明示した同名の環境変数は `.env.local` より優先されます。
- 取得 sidecar は `novel-fetcher` です。作品一覧・目次・本文は sidecar の内部 API 経由で読み、保存済み asset 配信時だけ `VIEWER_API_DATA_DIR/novel-fetcher` 配下の共有ファイルを検証して返します。`novel-fetcher` は小説家になろうとカクヨムの基本取得に対応します。
- `novel-fetcher` への操作は `viewer-web` -> `viewer-api` -> `/api/fetcher/*` を正規経路とし、sidecar API には compose 外部から直接アクセスしません。旧 `/api/narou/*` 互換 API は廃止済みです。
- `.agents/skills` は Dev Container / Codespaces のコンテナ起動時に `.github/skills` として symlink 連携されるため、`GitHub Copilot CLI` など `.github/skills` を参照する環境から同じ skill 群を project skills として再利用できます。
- 共有データは同じホストディレクトリ `data/` を見ますが、コンテナ内パスは異なります。
  - `viewer-api`: `/workspace/data`
  - `novel-fetcher`: `/data/novel-fetcher`
- Dev Container 内から sidecar を手動で `docker compose` 再作成する場合、`HOST_DATA_DIR=/workspace/data` のようなコンテナ内パスを渡さないでください。Docker daemon から見たホスト側 `data/` パスを渡す必要があります。マウント元の確認は `docker ps --format '{{.Names}}'` で対象 container 名を確認し、`docker inspect <container-name> --format '{{.Name}} {{range .Mounts}}{{.Source}}=>{{.Destination}} {{end}}'` で行えます。
- オフライン読書用の話本文キャッシュと容量設定はサーバではなくブラウザローカルに保持します。

## Bun / Node ツールチェーン方針

- このリポジトリでは、依存解決と workspace の入口を `bun install` / `bun run` に統一します。
- 日常の依存同期は lockfile を変更しない `bun run install:locked` を標準とし、`bunfig.toml` では新規公開から 21 日未満の版を既定で避けます。依存の追加や意図的な更新だけを `bun add` / `bun update` で行ってください。
- CI とリポジトリの検証コマンドでは、ビルド、Vitest、Playwright Test、規模レポートを Bun で実行します。フレームワークやテストランナーは置き換えません。GitHub Actions 自身が管理する JavaScript action の実行環境とは別です。
- 開発ツールの Node.js 対応はこれと分けて扱います。`playwright-cli` など、Node.js を必要とするツールは開発コンテナに残します。
- Bun の patch version の正本は root の [`.bun-version`](../.bun-version) とし、`package.json` の `packageManager`、CI、Dev Containerで同じ版を使用します。Dev Container imageの既定版がずれていても、post-create時に`.bun-version`へ揃えます。
- 開発コンテナ用 Node の patch version の正本は root の [`.node-version`](../.node-version) とします。Dev Container は同じ major の `mcr.microsoft.com/devcontainers/typescript-node:5-24-trixie` ベースの `viewer-dev` イメージを使っており、Bun と Node の両方が使える前提です。Node binary は `.node-version` と同じ24.24.0へ固定しています。`viewer-dev` では `ja_JP.UTF-8` ロケール、`Asia/Tokyo` タイムゾーン、Go 1.27.5 (`GOTOOLCHAIN=local`) を有効化しています。
- 依存更新では公開後21日以上の最新安定版を採用し、メジャー更新も unit / build / E2E で互換性を確認します。Node の型定義は実行環境と同じ major を使います。既知脆弱性を修正する toolchain release と依存、その必須依存は、理由を PR に記載して緊急の例外にできます。
- `overrides` は、通常の依存解決で修正版を選べない場合に限って使用します。`minimumReleaseAgeExcludes` は package 名単位で全 version に効くため、必要な package に限定し、更新時に採用版を確認してください。修正版が通常の21日ルールで解決できるようになったら、override と不要な exclude を同時に削除します。前提依存であることだけを理由に global override を追加しません。
- CI では `bun run audit:bun:vulnerabilities` と `bun run audit:go:vulnerabilities` で Bun / Go それぞれの依存脆弱性を常時監査します。Go は一方の module で失敗しても両 module を監査し、いずれかの失敗を終了 status に反映します。Go toolchain の整合性と module の公開後経過日数は、別の `bun run audit:go:toolchain` / `bun run audit:go:module-age` で検査します。
- 依存差分のレビューは GitHub Actions の `Dependency Review` workflow を使い、`pull_request` のみで実行します。これは push ごとの再検査ではなく、「その PR が新たに持ち込む依存変更」を確認するためです。
- 既知の悪性版や脆弱性通知は Dependabot alerts と CI の dependency audit で補完します。
- Dependabot の version updates は、このリポジトリの `minimumReleaseAge` と運用ノイズの兼ね合いを見て、既定では前提にしません。必要になったときだけ個別に導入を検討します。
- Copilot CLI、画面操作用 Playwright CLI、uv、Serena の固定版は [Dockerfile](../.devcontainer/viewer-dev/Dockerfile) で確認できます。[セットアップスクリプト](../.devcontainer/scripts/install-bun-and-deps.sh) の既定値も同時に更新してください。`gopls` の版はこのスクリプトでのみ指定します。E2E の Playwright は画面操作用 CLI と別に管理します。Bun / uv は installer script を直接実行せず、固定した release archive の SHA-256 を検証して導入します。版を更新するときは `.devcontainer/viewer-dev/install-pinned-tool.sh` の checksum も更新します。Go archive も Dockerfile に固定した SHA-256 で検証します。
- Serena が固定する [filelock](https://github.com/advisories/GHSA-v4x8-3wr5-3wq8) と [Werkzeug](https://github.com/advisories/GHSA-g6x2-hccm-hh4m) の脆弱性に対応するため、Serena のインストールに限り [修正版を指定](../.devcontainer/viewer-dev/serena-overrides.txt)します。上流が修正版に移行したら指定を外します。指定を変更・削除したときは Dev Container を再ビルドし、TypeScript と Go の検索を確認してください。
- Dev Container の再ビルド時に Serena の設定を新規作成するときは、`scripts/serena-query` でシンボルを検索できるように `agent_interface: tools` を選びます。既存の設定は維持します。REPL モードで検索ツールが無効になる場合は、`~/.serena/serena_config.yml` の `agent_interface` を `tools` に変更し、プロジェクトサーバーを再起動してください。ローカルの認証情報はループバック宛てにだけ渡します。

## Go ツールチェーン方針

- Go patch version の正本は root の [`.go-version`](../.go-version) です。`go.mod`、Docker image tag、Dev Container / E2E compose、CI の `setup-go` がこの値からずれていないことと、Dev Container feature から Go を二重導入していないことを `bun run audit:go:toolchain` で検査します。CI でも脆弱性検査とは別 step で実行するため、どの方針に違反したかを job 上で区別できます。
- Go module と監査ツールにも公開後21日ルールを適用します。緊急修正の例外は `audit:go:module-age` の allowlist で version 単位に限定し、理由は PR に記載します。通常のルールを満たした例外は更新時に削除します。
- Go は `apps/viewer-api-go` と `services/novel-fetcher` で使います。どちらも Bun workspace の package としては扱わず、Go の検証は Go の標準コマンドで行います。
- Dev Container / sidecar / E2E サービスは named volume `narou-viewer-go-cache` を共有し、`GOCACHE=/go/.cache/go-build-shared`、`GOMODCACHE=/go/pkg/mod-shared` を使います。起動時に短い init service が `/go` 配下を `E2E_SERVICE_USER`、未指定時は `1000:1000` に合わせて初期化します。
- ただし monorepo ルートからの入口として、薄い alias `bun run verify:novel-fetcher` を用意しています。これは `services/novel-fetcher` へ移動して `gofmt -l .`、`go test ./...`、`go build -o /tmp/novel-fetcher-check ./cmd/novel-fetcher` を実行するだけです。
- `bun run verify:fast` は workspace の高速テストに続けて `viewer-api` と `viewer-web` を build します。`novel-fetcher` を変更した場合は、別途 `bun run verify:novel-fetcher` も実行してください。
- 小説家になろう / カクヨムの実 URL を投入して動作検証する場合は、アクセス過多によるアクセス制限を避けるため、短編または話数の少ない作品を少数だけ使い、同じ URL の連続再試行を避けてください。失敗原因の調査は、まず sidecar ログ、保存済み raw HTML、fixture ベースの parser unit test で行います。

## 高速テスト

Playwright E2E の前段として、Vitest による高速なコードレベルテストを追加しています。日常的な変更確認では、まずこちらを回してください。
`viewer-web` のコードレベルテストでは必要なテストだけ JSDOM を明示的に生成します。実ブラウザのレイアウト、Service Worker、ブラウザ固有挙動は Playwright E2E で担保します。

```bash
bun run test:unit
```

build まで含めて確認する場合:

```bash
bun run verify:fast
```

`viewer-api` を変更した場合は Go の検証を実行します。

```bash
bun run verify:api-go
```

`viewer-api` の公開 API、fetcher proxy、または `novel-fetcher` の HTTP 契約に触れた場合は、E2E の前にローカル用 API contract helper を実行します。CI の通常 contract suite は独立した `Service API contract` job で 1 回だけ実行します。

```bash
bun run verify:api-go:contract
```

lint / format を CLI で確認する場合:

```bash
bun run lint
bun run format:check
```

必要なら整形は次でまとめて反映できます。

```bash
bun run format:write
```

E2E まで含めた最終確認:

```bash
bun run verify
```

`novel-fetcher` を変更した場合:

```bash
bun run verify:novel-fetcher
```

変更範囲がフロントエンドだけなら、workspace 単位ではなく package 単位でも実行できます。

```bash
bun run --filter @narou-viewer/viewer-web test:unit
```

## E2E セットアップ

- 既定の実行経路は `bun run e2e:test:container` です。
- E2E の `viewer-api-e2e` は `viewer-api` を既定で起動します。
- fixture 初期化、Codespaces 差分、`DOCKER_API_VERSION` 回避策、smoke、成果物運用は [`testing/e2e-setup.md`](testing/e2e-setup.md) にまとめています。
- 復旧や smoke の判断をエージェントへ委ねる場合は [`.agents/skills/e2e-recovery/SKILL.md`](../.agents/skills/e2e-recovery/SKILL.md) と [`.agents/skills/e2e-smoke/SKILL.md`](../.agents/skills/e2e-smoke/SKILL.md) を参照してください。

## 開発構成図

現在の Dev Container 構成は [`.devcontainer/docker-compose.yml`](../.devcontainer/docker-compose.yml) と [`architecture.md`](architecture.md) を正本として確認します。

## リポジトリ規模の確認

公開 repository では、commit 履歴や coverage 推移をまとめた静的統計ページは生成しません。同一 repository の branch から作成した Pull Request では、専用 workflow がコメントする `Repository size report` を maintainer が確認します。fork 由来の Pull Request では書き込み workflow を実行せず、maintainer が変更差分から規模、意図しない生成物、責務の膨張を確認します。

将来 public repository 上で長期的な coverage 推移や履歴ダッシュボードが必要になった場合は、public repository の初回 commit 以降を対象にした新しい記録方式として設計します。
