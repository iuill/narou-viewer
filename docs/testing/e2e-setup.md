# E2E セットアップと運用

この文書は `narou-viewer` の E2E 実行経路、環境差分、復旧手順をまとめる。高速テスト全体の方針は [`testing-strategy.md`](testing-strategy.md)、エージェント向けの実行判断は [`.agents/skills/e2e-recovery/SKILL.md`](../../.agents/skills/e2e-recovery/SKILL.md) と [`.agents/skills/e2e-smoke/SKILL.md`](../../.agents/skills/e2e-smoke/SKILL.md) を参照する。

## 1. E2E サービス構成

`viewer-dev` 起動時には、コード変更後すぐ検証できるように E2E 用常駐サービスもあわせて起動する。

- `novel-fetcher-e2e`: テスト用 `novel-fetcher`
- `viewer-api-e2e`: `data_e2e` を読む API
- `viewer-web-e2e`: E2E 向け web
- `playwright-e2e`: 公開 GHCR にある軽量 Playwright image をそのまま使うテストスイート実行用サービス

`viewer-api-e2e` / `viewer-web-e2e` は `viewer-dev` の起動直後からコンテナとして常駐するが、workspace の Bun 依存関係が入るまでは待機し、`bun run install:locked` 完了後に dev server を開始する。これにより、VS Code Dev Container と GitHub Codespaces のどちらでも同じ構成を使える。

ローカルの既定では bind mount 上の所有者と合わせるため `uid/gid 1000:1000` で動かす。GitHub Actions では runner 側 checkout の所有者とずれるため、workflow から `E2E_SERVICE_USER=0:0` を渡して起動する。ローカルでこの上書きが必要になるのは、意図的に同じ条件を再現したい場合だけである。

## 2. 基本手順

テスト実行時のデータは `data_e2e` に分離し、通常の E2E 実行では再生成しない。初回だけ fixture を初期化する。すでに `data_e2e` が揃っている場合、`e2e:fixture:init` は何もしない。E2E 経路は `novel-fetcher-e2e` で、`viewer-api-e2e` は `data_e2e/novel-fetcher` をライブラリルートとして読む。

`tests/fixtures/e2e/novel-fetcher/library.sqlite` は git 管理する E2E fixture の正本である。`data_e2e/novel-fetcher/library.sqlite` は `e2e:fixture:init` / `e2e:fixture:rebuild` が正本から用意する作業コピーであり、E2E service が触っても git 差分として扱わない。

fixture builder の既定は通常 E2E 用作品だけを生成する。`--work-set e2e` で通常 E2E 用作品だけ、`--work-set verification` で検証用作品だけ、`--work-set all` で両方を生成できる。通常 E2E fixture は既存 smoke の固定期待と合わせるため検証用作品を含めない。検証用 site は `verification` とし、キャラクター抽出の名前解決を調べる「E2E 人物名寄せ検証」と、作品単位の通常校正・AI本文校正および縦書きの括弧・約物・半角全角文字を原文と比較する「校正確認用 チルダ・連続ピリオド合成本文」を生成する。校正確認用作品は、第一話を文字・約物の網羅例、第二話を同じ表記が会話と地の文に現れる自作短編として構成する。

Dev Container の `viewer-dev` には SQLite CLI (`sqlite3`) も入っているため、正本の `tests/fixtures/e2e/novel-fetcher/library.sqlite`、作業コピーの `data_e2e/novel-fetcher/library.sqlite`、`data_e2e/state/ai_usage.sqlite` の調査に使える。

```bash
bun run e2e:fixture:init
```

次に Bun 依存関係をインストールする。

```bash
bun run install:locked
```

E2E 用常駐サービスを手動で起動し直す場合:

`viewer-dev` に attach して実行すると、起動中の Dev Container Compose プロジェクトを再利用し、既存イメージの再ビルドは行わない。VS Code Dev Container / GitHub Codespaces では、起動時に Docker socket proxy を補正するため、通常は `sudo` を付けずにそのまま実行できる。

```bash
bun run e2e:services:up
```

`e2e:services:up` は fixture が未作成のときだけ `data_e2e` を初期化する。必要な E2E service image がまだ存在しない場合は、自動で `docker compose up -d --build` に切り替えて再試行する。Go cache 用 named volume は、E2E サービス起動前に `go-cache-init` が `E2E_SERVICE_USER` に合わせて初期化する。

通常の既定経路は次のとおり:

```bash
bun run e2e:test:container
```

ローカルから環境判定込みで実行する場合:

```bash
bun run e2e:test
```

ブラウザをローカルに入れて直接実行したい場合だけ:

```bash
bun run e2e:test:local
```

`e2e:test` / `e2e:test:local` / `e2e:test:container` は実行前に `data_e2e/state` を初期化する。作品 fixture は保持される。

TTY なしのローカル実行環境では、`e2e:test:container` が `script` を使って疑似 TTY を挟み、Playwright の通常の進捗表示を見やすく保つ。CI や GitHub Actions ではこの補正を行わない。

`e2e:services:up` は `viewer-api-e2e` と `novel-fetcher-e2e` を起動する。AI 生成は `viewer-api` の internal AI module が扱う。

`novel-fetcher-e2e` と `viewer-api-e2e` は既定では `golang:1.27.5-trixie` 上で dev 起動する。各 service の E2E binary path と image を指定すると、事前 build した binary を軽量 runtime image 上で起動できる。GitHub Actions の Playwright E2E job では、同じ workflow run で build した両 service の binary artifact と `busybox:1.37` を使い、Go toolchain image の pull を避ける。`Service API contract` job は web と Playwright を起動せず、既定の Go dev container で `viewer-api` と `novel-fetcher` だけを起動する。

`playwright-e2e` は [別リポジトリ](https://github.com/iuill/narou-viewer-playwright-images)で作成・公開された `ghcr.io/iuill/narou-viewer-playwright` をそのまま使う。Debian 13、固定版の Bun、Chromium headless shell / WebKit、curl、Noto CJK と IPAex ゴシック・明朝を含む。Node.js、npm、full Chromium、Firefox、`fonts-noto-cjk-extra` は含めない。CI は matrix job ごとに完成イメージを直接 pull し、Buildx での再ビルド、フォントの後付け、Actions build cache への書き出しは行わない。

ローカルでは `e2e:test:container` の初回実行時にイメージを取得する。公開済みの同じ tag を手元で更新する場合は `bash ./scripts/e2e-compose.sh --profile e2e pull playwright-e2e` を実行する。`PLAYWRIGHT_BASE_IMAGE` で取得先全体を上書きできる。上書き先にはフォントを含む完成イメージを指定する。

OS package は公開イメージの日次 rebuild で更新される。イメージの tag は Playwright と Bun の固定版を含み、Bun はリポジトリの `.bun-version` に揃える。`@playwright/test` の版は `package.json` が既定で、ブラウザと同じ版に揃える。更新時はイメージ側の smoke test と新 tag の公開を先に完了し、このリポジトリの依存・lockfile と Compose の `PLAYWRIGHT_IMAGE_VERSION` 既定値を合わせて更新する。

コンテナ・ローカルともに Playwright Test を Bun で実行する。失敗時の HTML レポート、スクリーンショット、trace は従来どおり保存する。ただし Bun ではテストコードの `console` 出力は trace に入らないため、実行ログを参照する。画面確認用の `playwright-cli` は別ツールで、この変更の対象外とする。

library smoke suite (`e2e/library-smoke-*.spec.ts`) では `viewer-api-e2e` の `data_e2e/state` を複数シナリオで共有するため、既定では reader の自動既読保存を無効にしている。既読位置そのものを検証するシナリオだけが明示的に自動保存を有効化し、他シナリオの遅延保存が `reading_state.yaml` を上書きして干渉するのを防ぐ。状態変更系の spec は専有 fixture 作品を使い、runner script 側は CI で workers を 2 に制限して同一 project 内の並列実行を許可する。GitHub Actions では各 project の suite 全体を 2 分割し、各 job で 2 workers を使う。

## 3. GitHub Codespaces での注意

このリポジトリの Dev Container は `runServices` により、Codespaces 起動時点で次の E2E 用サービスも一緒に起動する。

- `novel-fetcher`
- `novel-fetcher-e2e`
- `viewer-api-e2e`
- `viewer-web-e2e`

Codespaces でも VS Code Dev Container でも、通常は次の 1 コマンドだけで E2E を実行できる。`e2e:test:container` 側で fixture 初期化済みの E2E サービスを再利用し、必要なら `e2e:services:up` で補完する。

```bash
bun run e2e:test:container
```

Codespaces 環境の Docker ホストが古い API バージョンを使用している場合、`docker compose` 実行時に次のエラーが出ることがある。

```text
Error response from daemon: client version X.XX is too new. Maximum supported API version is Y.YY
```

その場合は、`DOCKER_API_VERSION` を明示して再実行する。

```bash
export DOCKER_API_VERSION=1.43
bun run e2e:test:container
```

サポートされている API バージョンは `docker version --format '{{.Server.APIVersion}}'` で確認できる。

`viewer-web-e2e` / `viewer-api-e2e` は長時間起動したまま再利用されるため、`vite.config.ts` や dev server の起動オプションを変えた直後は古い設定を保持したまま動き続けることがある。たとえば `Blocked request. This host ("viewer-web-e2e") is not allowed.` のように旧設定が見える場合は、次で E2E 用サービスを立ち上げ直す。

```bash
bun run e2e:services:down
bun run e2e:test:container
```

Codespaces では E2E 用 sidecar の公開ポートを `forwardPorts` に固定登録していない。E2E 実行自体はコンテナ間通信で完結するため問題ないが、必要に応じて VS Code / Codespaces 側で `15173` や `18080` を手動 forward する。複数の git worktree を別 Dev Container として同時起動する場合は、2 つ目以降の worktree で `.devcontainer/.env.example` を `.devcontainer/.env` にコピーし、E2E 用の host port も重複しない値へ変更する。

Codespaces 判定には、GitHub が標準で設定する環境変数 `CODESPACES=true` を使うのが簡単である。必要に応じて `CODESPACE_NAME` や `GITHUB_CODESPACES_PORT_FORWARDING_DOMAIN` も利用できる。

## 4. ターゲットと描画差

Playwright のターゲット環境定義は [`playwright.targets.ts`](../../playwright.targets.ts) に集約している。現在の既定ターゲットは次の 2 つである。

- `pc-xga`: Chromium / `1024x768`
- `iphone-16e`: WebKit によるモバイル端末エミュレーション

`iphone-16e` は Playwright の `iPhone 16e` device profile を使う。後からターゲットを変更・追加する場合も、このファイルの配列を編集すれば反映される。

縦書きスクリーンショットではブラウザエンジン差が残る。

- `playwright-e2e` は Noto CJK と IPAex を含む軽量 Playwright image を使い、日本語の字形差を抑えている。
- それでも `pc-xga` の Chromium と `iphone-16e` の WebKit では、句読点、罫線記号、三点リーダなどの見え方が一致しないことがある。
- 現在は reader 表示に限り、WebKit 系エンジンだけ `text-orientation: mixed` を使っている。

特定ターゲットだけを実行したい場合:

```bash
bun run e2e:test -- --project=pc-xga
bun run e2e:test:local -- --project=pc-xga
bun run e2e:test:container -- --project=iphone-16e
```

## 5. Smoke

本番 URL 向けの read-only smoke test:

```bash
bun run e2e:test:smoke
bun run e2e:test:smoke:container
```

`e2e:test:smoke` / `e2e:test:smoke:container` は [`e2e/prod-readonly-smoke.spec.ts`](../../e2e/prod-readonly-smoke.spec.ts) だけを実行し、state 初期化は行わない。`PLAYWRIGHT_BASE_URL` を指定して外部 URL を検証する用途は `e2e:test:smoke` を正規経路とする。Dev Container / Codespaces 内では `e2e:test:smoke` の既定接続先も `http://viewer-web-e2e:15173` へ自動で切り替わる。`e2e:test:smoke:container` は `playwright-e2e` だけを起動するローカル用ショートカットである。

CI の常設確認はアプリ単体の Playwright E2E を中心に行う。公開入口の TLS / 認証を含む browser E2E は配置先の前段 proxy や運用方針に依存するため常設せず、必要時に `e2e:test:smoke` で外部 origin の read-only 確認を行う。

## 6. 成果物とキャッシュ

初回の `bun run e2e:test:container` では、`playwright-e2e` コンテナ内の専用 volume に `@playwright/test` を展開する。以後はそのキャッシュを再利用するため、Windows bind mount 上の `node_modules` を毎回たどらない。

テスト実行後の `playwright-report` と `test-results` は workspace 側へ同期され、呼び出し元ユーザーで再利用できる所有者へ合わせる。スクリーンショットは成功時・失敗時の両方で保存される。Playwright trace も既定で常時保存する。

一方、GitHub Actions 上では artifact 消費量を抑えるため、`GITHUB_ACTIONS=true` のときだけ `screenshot: "only-on-failure"` と `trace: "retain-on-failure"` を既定に切り替える。必要なら `PLAYWRIGHT_SCREENSHOT_MODE` / `PLAYWRIGHT_TRACE_MODE` で明示的に上書きできる。

GitHub Actions の既定 E2E では、`pc-xga` と `iphone-16e` をそれぞれ Playwright の `--shard=1/2` と `--shard=2/2` に分け、計 4 job で並列実行する。各 job は独立した GitHub-hosted runner 上で `data_e2e/state` を初期化してから実行するため、job 間で同じ state を共有しない。

必須チェック `E2E (pc-xga)` と `E2E (iphone-16e)` は、それぞれの project の両 shard が成功した場合にだけ通る。成果物は `playwright-artifacts-<target>-<shard番号>-<run_attempt>` ごとに保存する。ローカルでは引数を指定しなければ従来どおり分割せず、特定の shard は `bun run e2e:test:container -- --project=iphone-16e --shard=2/2` のように再現できる。

- 生の成果物: `test-results/<target>/...`
- HTML レポート: `playwright-report/<target>/index.html`

現在の既定ターゲットでは、`test-results/pc-xga` / `test-results/iphone-16e` と `playwright-report/pc-xga` / `playwright-report/iphone-16e` に分かれて保存される。

## 7. 復旧・補助コマンド

fixture を明示的に作り直したい場合:

```bash
bun run e2e:fixture:rebuild
```

`bun run e2e:seed` はこの再生成コマンドの別名である。

検証用作品だけを `data/novel-fetcher` へ追加・更新したい場合:

```bash
cd services/novel-fetcher
go run ./cmd/e2e-fixture-builder --output ../../data/novel-fetcher --work-set verification
```

state だけを手動で初期化したい場合:

```bash
bun run e2e:state:reset
```

`data_e2e` の所有者や権限が壊れた場合:

```bash
bun run e2e:repair
```

`e2e:repair` は既定で `busybox:1.37` の一時コンテナを使い、`data_e2e` の `chown` / `chmod` だけを行う。必要なら `E2E_REPAIR_IMAGE` で image を上書きできる。

停止:

```bash
bun run e2e:services:down
```

開発用と E2E 用の Docker 公開ポートはホストの `127.0.0.1` に限定する。コンテナ間では引き続きサービス名で接続する。既定ポートは以下のとおり。

- `viewer-web`: `5173` (`VIEWER_WEB_HOST_PORT`)
- `viewer-api`: `8080` (`VIEWER_API_HOST_PORT`)
- `viewer-web-e2e`: `15173`
- `viewer-api-e2e`: `18080`

`viewer-web-e2e` と `viewer-api-e2e` の host port は、それぞれ `VIEWER_WEB_E2E_HOST_PORT` と `VIEWER_API_E2E_HOST_PORT` で変更できる。
