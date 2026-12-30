# 永続 state schema・互換・復旧ポリシー

この文書は、`data/` 配下の server state、`novel-fetcher` の保存データ、library export schema について、所有者、version、互換性、migration、復旧、backup / restore を横断管理する単一正本である。service とデータフローの責務分離は [`architecture.md`](architecture.md)、機能上の意味は各機能仕様を参照する。

registry の「現行」は現在の実装事実、「目標」はこの文書で採用する方針を表す。目標を未実装の安全性として扱わず、差分は follow-up Issue で追跡する。

## 1. 適用範囲と判断軸

### 1.1 所有境界

永続 schema の owner は 1 つにする。他 owner の保存ファイルを直接書き換えず、境界を跨ぐ更新は API または application service で調停する。

| owner | 所有範囲 |
| --- | --- |
| `viewer-api` | `state/` 配下の server state、AI 利用履歴、検索 cache |
| `novel-fetcher` | `novel-fetcher/library.sqlite`、`novel-fetcher/works/**`、fetch task state |
| library export / import | `viewer-web` が生成し、`viewer-api` が検証・適用する交換 document の contract。交換 format は server 内部 schema と分離する |
| browser local | `localStorage` の端末依存設定と、Service Worker / Cache Storage の app-shell cache。server backup / restore の対象外 |

### 1.2 役割と復元可能性

| 役割 | 定義 |
| --- | --- |
| 正本 | 利用者入力、設定、取得済み library を表す通常運用の基準データ |
| 運用正本 | queue、job、status、進捗など、再開、重複防止、状態遷移の基準となるデータ |
| 生成正本 | AI 等で生成され、再生成が高コストまたは非決定的な履歴・event |
| 監査・履歴 | 機能の現在値を決めないが、失うと同じ履歴を再構成できない記録 |
| 派生 view | 別の正本または取得済み本文から意味的に再構築できる表示・索引 |
| cache | 正本から再構築でき、失っても correctness に影響しない高速化データ |
| 一時 state | 処理途中の checkpoint。破棄後の再実行で外部 API 呼出しや料金が再発生する場合がある |
| 交換 schema | export / import 用 document。server 内部 storage schema と独立して version 管理する |

正本か派生かだけで復旧方法を決めない。各 schema について、次のどれに当たるかを registry に記録する。

- ローカルで lossless に再構築可能
- ローカルで再計算可能だが、結果差または処理時間がある
- 外部再取得が必要で、取得元変更・削除により同一内容を保証できない
- 有償処理または外部副作用を伴う再実行が必要
- 再構築不能

### 1.3 互換性の4側面

schema の互換性は「新しい build が旧 data を読める」だけで判断しない。

1. backward read compatibility: 新しい build が旧 data を読める
2. forward read compatibility: 旧 build が新しい data を安全に読める
3. round-trip / write compatibility: 認識しない情報を保存し直しても失わない
4. operational compatibility: job、checkpoint、queue を誤解釈して外部処理や課金を重複させない

## 2. 共通 version・互換方針

### 2.1 version 軸

1 schema に複数の独立した version 軸が存在してよい。

- file document: `schema_version` または `schemaVersion`
- exchange document: `formatVersion`
- SQLite: `schema_migrations` または `PRAGMA user_version`
- encrypted payload: `api_key_version` 等の crypto format version
- prompt / checkpoint semantics: generation fingerprint または contract version

暗号方式変更と document field 変更は別々に判定し、crypto version を document schema version に統合しない。

### 2.2 version を上げる条件

次のいずれかに該当する場合は version を上げる。

- field の削除、rename、型・構造の変更
- required / optional、default、単位、意味、enum、状態遷移の変更
- 同じ値を旧 build が別の意味として解釈する変更
- 新 field を旧 writer が read-modify-write で消し、その消失が correctness、機密性、課金、rollback に影響する変更
- job、queue、checkpoint の解釈変更により二重実行、重複適用、課金再発生があり得る変更
- 正規化規則の変更で保存結果が不可逆に変わる変更
- migration が必要な変更

additive field の追加で version を維持できるのは、次をすべて満たす場合だけとする。

- field は optional で、欠落時の意味が安全かつ固定されている
- support 対象の旧 reader が未知 field を安全に無視できる
- support 対象の旧 writer が未知 field を保持するか、その document を書き戻さない
- field 消失が correctness、機密性、課金、rollback に影響しない
- 新旧 fixture の read と round-trip test がある

### 2.3 旧 version と migration

- 読込可能な旧 version を schema ごとに列挙する。
- field 欠落または version `0` を自動的に現行 version とみなさない。legacy として扱う場合は、その version と migration を registry に明記する。
- 旧 version の typed decode は version header を先に判定した後で行う。
- lazy re-save は明示的に support する旧 version からの migration に限る。
- migration は idempotent とし、同じ input に繰り返し適用しても意味が変わらないことを test する。

| 種別 | 標準 migration |
| --- | --- |
| singleton / per-novel の正本 YAML / JSON | header 判定後に version 別の明示 migrator を通す。認識済み旧 version のみ lazy re-save 可 |
| 生成正本 | 生成履歴や commit frontier を保持する専用 migration。暗黙の再生成を選ばない |
| SQLite 正本・監査履歴 | transaction 内の番号付き migration。未知の将来 migration は write 前に停止 |
| 派生 view / cache | quarantine または削除後に正本から rebuild |
| 運用正本 | schema migration と、旧 `running` を `interrupted` にする等の recovery transition を分離 |
| checkpoint | schema と generation fingerprint の双方を確認。不一致は auto-resume しない |
| 交換 schema | strict validator と version 別 importer。validation 完了前に mutation を開始しない |

### 2.4 未知の将来 version

| 役割 | read | write | recovery |
| --- | --- | --- | --- |
| 正本・生成正本 | 原則 error。検証済み read-only degraded mode だけ例外 | 必ず拒否し、元 bytes を変更しない | 対応 build、正式 migration、または backup を使う |
| 監査・履歴 | error または限定 read | append / update / prune を拒否 | 対応 build または migration。自動 drop しない |
| 運用正本 | `incompatible` として識別 | 自動状態遷移・自動再開を拒否 | 対応 build、migration、または明示的な破棄・再投入 |
| 派生 view・cache | 利用しない | 旧 file へ上書きしない | quarantine 後に正本から rebuild |
| 一時 checkpoint | auto-resume に使わない | 旧 checkpoint へ上書きしない | quarantine。重複課金・副作用を確認してから再実行 |
| 交換 schema | document 全体を拒否 | server state を変更しない | 対応 importer を使う |
| crypto payload | decrypt error | 再暗号化・消去しない | 対応実装と同じ secret を使う |

registry で version guard 実装済みとする viewer-api の YAML / JSON state は、schema ごとの guard で version を判定する。共通 guard を使う state は header を typed decode より先に確認し、明示した legacy version 以外の欠落・未知 version・malformed document に対する read / write / prune を拒否する。派生 view / cache だけは registry に従って利用を避け、quarantine / rebuild できる。

### 2.5 欠落・破損・非対応 schema

- designated singleton state の欠落だけは新規環境として empty document を作成できる。
- 既存 file の parse error、I/O error、未知 version を欠落とみなさない。
- 正本、生成正本、監査・履歴を暗黙に empty state へ置換しない。
- cache / 派生 view は元 file を `.corrupt-*` または `.unsupported-*` として quarantine してから rebuild できる。
- 非対応 error は path、observed version、supported versions、推奨復旧を含める。
- unrelated schema が正常な場合に service 全体を止めるか、該当機能だけ unavailable にするかを schema ごとに決める。

### 2.6 atomicity・locking・multi-instance

| 境界 | 現行方式 | 注意点 |
| --- | --- | --- |
| core singleton YAML | `Store` と各 repository の mutex。最新読込、正規化、temp file、file fsync、rename、parent directory fsync | process 内のみ。typed struct は未知 field を保持しない |
| 生成済み人物・用語 | `novelstate.WithLock(novelID)` と作品ごとの SQLite transaction | 人物イベント、プロフィール、用語と公開境界を同時に確定 |
| extraction job / index | process-wide `jobsMu`、一部 novel lock、atomic file write | job と index の crash 差分を許容し、index は job file から rebuild する |
| checkpoint | atomic JSON write。workflow が処理順を調停 | mismatch 後の再実行は外部 cost を伴い得る |
| `ai_usage.sqlite` | process-wide write mutex、SQLite transaction、`schema_migrations`、`busy_timeout`、file mode `0600`、`journal_mode=DELETE` | service 停止中の data root copy を前提に rollback journal を明示。複数 process writer は対象外 |
| `reader_search.sqlite` | open 初期化 mutex、max open connections 1、SQLite transaction、`busy_timeout`、file mode `0600`、`PRAGMA user_version` | rebuildable cache。version / integrity mismatch は connection close 後に quarantine して新規作成 |
| `novel-fetcher/library.sqlite` | SQLite transaction、WAL、foreign key、番号付き migration、work mutation 前の canonical file preflight | DB と `works/**` は単一 transactionではない。外部 process / 手動 file 変更との同時実行は対象外 |
| `novel-fetcher/works/**` | 一時ファイルを同期し、rename（EPUB 原本は hard link）後に親ディレクトリを同期してから DB を確定 | EPUB 再取り込み時は同一画像を再利用し、内容が異なる画像は取り込み元のデータで置換する |

multi-instance を許可する場合は process 内 mutex を前提にせず、外部 lock または transactional store へ移行する。

### 2.7 機微データ

- credentials、第三者本文、取得済み HTML / 画像、読書行動、model output、会話・tool I/O を含む schema を registry で明示する。
- AI credential の encrypted payload と master passphrase は別管理する。master passphrase を data backup に同梱しない。
- data backup は第三者本文、取得済み HTML、画像、読書行動、model output、AI 利用履歴を含み得る。保存時と転送時の暗号化、最小権限のアクセス制御は運用者または外部 backup 基盤が管理する。
- API usage store は producer から受け取った snapshot をそのまま JSON 化し、credentials 系 key や内容の汎用 redaction は行わない。現行 producer は AI credential を含めない構造を組み立てるが、制限付き tool I/O にはユーザー文言や第三者作品本文が含まれ得る。producer を追加・変更するときは credential 非包含と保存対象を test するか、明示的な redaction を実装して test する。
- repository の fixture、test、docs には synthetic または利用許諾済みデータだけを使う。

## 3. 永続 schema registry

### 3.1 inventory・役割・復元性

path は `data/` からの相対 path を表す。

| ID | path / schema | owner / status | 役割 | 復元性・消失影響 | prune | 機微性 |
| --- | --- | --- | --- | --- | --- | --- |
| `VA-READING` | `state/reading_state.yaml` | viewer-api / 実装済み | 利用者正本 | 再構築不能。既読位置、CAS 世代、tombstone を失う | 物理削除せず tombstone 化 | 読書行動 |
| `VA-BOOKMARKS` | `state/bookmarks.yaml` | viewer-api / 実装済み | 利用者正本 | 再構築不能 | 作品単位で削除 | 読書行動、利用者 label |
| `VA-JUMP-HISTORY` | `state/reader_jump_history.yaml` | viewer-api / 実装済み | 履歴 | 再構築不能。作品ごとに直近10件。library export / import 対象外 | 作品単位で削除 | 読書行動 |
| `VA-PREFERENCES` | `state/reader_preferences.yaml` | viewer-api / 実装済み | 利用者正本 | 元設定は再構築不能。既定値へ戻すことは可能 | 対象外 | 利用者設定 |
| `VA-NOVEL-SETTINGS` | `state/novel_reader_settings.yaml` | viewer-api / 実装済み | 利用者正本 | 元設定は再構築不能 | 作品単位で削除 | 利用者設定 |
| `VA-AI-SETTINGS` | `state/ai_generation_settings.yaml` | viewer-api / 実装済み | 設定正本 | profile / model は再構築不能。credential 復号には同じ passphrase が必要 | 対象外 | credentials、provider / model 設定 |
| `VA-PUBLICATIONS` | `state/publications.yaml` と `state/publication_covers/` | viewer-api / 実装済み | 利用者・補完 metadata（任意の `display_title` を含む）と手動表紙の正本 | 手動表紙・選択状態は再構築不能。両方を同時に復元 | 作品単位で削除 | 外部 publication metadata |
| `VA-EXTRACTION-RESULTS` | `state/extraction_results/<novelId>.sqlite` | viewer-api / 実装済み | AI 生成結果と処理済み公開境界の正本 | 再生成は有償・非決定的。stable ID や名寄せ履歴を失う | 作品単位で削除 | model output、作品由来情報 |
| `VA-NOVEL-MEMOS` | `state/novel_memos/*.yaml` | viewer-api / 実装済み | 利用者のメモの正本 | 再生成不能 | 作品単位で削除 | 作品由来情報、利用者の記述 |
| `VA-NOVEL-MEMO-ASSETS` | `state/novel_memo_assets/<novelId>/` | viewer-api / 実装済み | メモ添付画像の正本 | 再生成不能 | 作品単位で削除、参照されない画像は猶予後に掃除 | 第三者作品の画像を含み得る |
| `VA-WORLD-MAP-SESSIONS` | `state/world_map_sessions/*/*/session.yaml` と `candidates/` | viewer-api / 実装済み | AI 生成正本と利用者の編集版 | 再生成は有償・非決定的 | 作品単位で削除、最終更新から30日間保存 | 作品由来の地名・位置関係、プロンプト、候補画像 |
| `VA-EXTRACTION-JOBS` | `state/extraction_jobs/*.yaml` | viewer-api / 実装済み | 運用正本・job 履歴 | 再構築不能。破棄・再投入は重複課金や重複適用の判断が必要 | 作品単位で削除 | model / profile、error、進捗 |
| `VA-EXTRACTION-INDEX` | `state/extraction_jobs/index/*.yaml` | viewer-api / 実装済み | 派生 index | job file から rebuild 可 | 作品単位で削除 | job ID、進捗 |
| `VA-EXTRACTION-CHECKPOINT` | `state/extraction_jobs/checkpoints/*.json` | viewer-api / 実装済み | 一時 state | 再実行できるが provider request と料金が再発生し得る。並列方式の旧単一ファイルと同じ対象・fingerprint のバッチ単位ファイルを合わせて読む | commit 後と作品削除時に対象の全ファイルを削除 | 未commit model output |
| `VA-AI-USAGE` | `state/ai_usage.sqlite` | viewer-api / 実装済み | 監査・利用履歴 | 再構築不能。消失しても現在の reader / generation state は壊れないが履歴を失う | 作品紐づき run を削除 | 利用 metadata、会話件数・文字数、転記されたユーザー文言、本文 excerpt / snippet / passage を含み得る制限付き tool I/O |
| `VA-READER-AI-PROOFREAD` | `state/reader_ai_proofreads/**/*.json` | viewer-api / 実装済み | 派生 view | 原文とLLM設定から再生成可能。消失・不整合時は原文表示へ戻る | 利用者操作では話単位、作品削除時は作品単位で削除 | 第三者作品由来のAI校正版 |
| `VA-READER-SEARCH` | `state/reader_search.sqlite` | viewer-api / 実装済み | 再生成可能 cache | canonical episode と reader document から lazy rebuild 可 | 作品行を削除 | 第三者作品本文の plain text |
| `NF-LIBRARY` | `novel-fetcher/library.sqlite` | novel-fetcher / 実装済み | library catalog・索引・取得状態の正本 | `works/**` と一体で保護。DB または file 単独 restore は不整合要因 | fetcher の作品削除で処理 | 作品 metadata、取得履歴 |
| `NF-CANONICAL-EPISODE` | `novel-fetcher/works/**/episodes/*.json` | novel-fetcher / 実装済み | 取得済み本文の local canonical copy | 再取得できても削除・改稿により同一内容を保証できない | 作品削除の `withFiles: true` で削除。`false` では残る | 第三者作品本文 |
| `NF-RAW-EPISODE` | `novel-fetcher/works/**/raw/episodes/*.html` | novel-fetcher / 実装済み | raw source snapshot / cache | best-effort 再取得。履歴的同一性は保証できない | 作品削除の `withFiles: true` で削除。`false` では残る | 第三者作品本文、元 HTML |
| `NF-ASSETS` | `novel-fetcher/works/**/assets/**` | novel-fetcher / 実装済み | 取得 asset | best-effort 再取得。元消失・差替えの可能性あり | 作品削除の `withFiles: true` で削除。`false` では残る | 第三者画像等 |
| `NF-TASKS` | `library.sqlite` の `fetch_tasks` / `fetch_task_queue` / `fetch_task_episode_checkpoints`、migration 4 | novel-fetcher / 実装済み | `fetch_tasks` が task request・状態・進捗・制御要求、`fetch_task_queue` が queue 順序、`fetch_task_episode_checkpoints` が task 内の episode 完了を保持する。1 task は 1 target または 1 work ID だけを処理する。`queued` のみ起動時に自動実行し、旧 `running` は recovery で `interrupted` 等へ確定する | queue 順序、利用者意図、resume / cancel / idempotency を保持する。再開可能な status の未知 request version、malformed request、kind と resource 形状の不一致、queue invariant 不整合は起動時に fail-closed。`succeeded` / `canceled` の履歴 request は起動時の再実行対象外として decode しない | `fetch_tasks.request_version = 1`、status enum、requested_action、attempt fencing | 対象 URL、work ID、option、error、進捗、checkpoint |
| `EX-LIBRARY-V1` | library export YAML | viewer-web export / viewer-api import 実装済み | 交換 schema | 利用者管理の export。server 全体 backup ではない | server prune 対象外 | 読書行動、栞、作品一覧 |
| `BROWSER-PREFERENCES` | `localStorage` の `narou-viewer.reader-local-preferences.v1` | browser / server registry 対象外 | 端末設定の正本 | 消失時は既定値へ戻り、元設定は再構築不能 | 利用者による browser storage 消去 | 端末設定 |
| `BROWSER-APP-SHELL` | SW / Cache Storage の `narou-viewer-shell-*` | browser / server registry 対象外 | app-shell cache | `/` と manifest を再取得して再構築可能 | SW activate / browser eviction | 第三者本文を含まない app shell |

### 3.2 version・現行挙動・目標

| ID | 現在の version 軸 | 現行挙動 | 目標 / recovery |
| --- | --- | --- | --- |
| `VA-READING` | `schema_version: 3`、supported legacy なし | current のみ typed read / write / prune。欠落・malformed・未知 version は mutation 前に拒否し、元 bytes を維持 | 対応 build または supported backup を使う。tombstone の `state_version` は schema version と別軸 |
| `VA-BOOKMARKS` | `schema_version: 3`、supported legacy なし | current のみ typed read / write / prune。未知 version は作品単位 prune でも拒否 | 対応 build または supported backup を使う |
| `VA-JUMP-HISTORY` | `schema_version: 1`、supported legacy なし | 初回の履歴追加時に作成し、以後は atomic write。未知 version は read / write / prune を拒否 | データルートのバックアップから復元 |
| `VA-PREFERENCES` | `schema_version: 3`、supported legacy なし | current のみ typed read / write。未知 version を既定値へ暗黙変換しない | 対応 build または supported backup を使う |
| `VA-NOVEL-SETTINGS` | `schema_version: 5`、legacy v3 / v4 | v3 / v4をreadし、次回writeでv5化する。v5では作品単位の任意文字列置換ルールを追加する。その他の未知versionを作品単位pruneで上書きしない | v3 / v4は対応buildでmigration。その他は対応buildまたはsupported backupを使う |
| `VA-AI-SETTINGS` | document `schema_version: 3`、legacy v2、credential `api_key_version: 1` | document / crypto を独立判定。v2 は画像モデル未設定として読み取り、次回の書き込みで v3 を保存する。平文 key は passphrase があれば encrypted v1 へ lazy migration し、未知 crypto payload は decrypt・消去・再保存しない | document または crypto に対応する build と同じ master passphrase を使う |
| `VA-PUBLICATIONS` | `schema_version: 1`、legacy v0（field 欠落 / `0`） | v0 を read し、次回 materialize / write で v1 化。その他の未知 version は write / prune を拒否 | v0 は対応 build で migration。未知 version は対応 build / backup を使う |
| `VA-NOVEL-MEMOS` | `schema_version: 3` | version 1 / 2 / 3 を typed read。保存時に version 3 へ更新。未知 version は read / write / prune を拒否 | メモ画像と同じバックアップから復元 |
| `VA-NOVEL-MEMO-ASSETS` | SHA-256 + 検出画像形式の拡張子 | PNG / JPEG / WebP / GIF の元 bytes | メモ YAML と同じバックアップから復元 |
| `VA-WORLD-MAP-SESSIONS` | `schema_version: 2`、legacy v1 | v1 のプロンプト専用セッションも読み取る。新規作成と既存セッションへの候補画像追加は v2 で保存する。未知 version は拒否 | データルートのバックアップから復元 |
| `VA-EXTRACTION-JOBS` | `schema_version: 2`、supported legacy なし | current job はfile名と`job_id`の一致、安全な単一componentの`novel_id`、非負整数のrequested boundary、既知statusをtyped decode後に検証し、作品ごとのactive jobを最大1件に制限する。`queued` / `running` / `pausing`をactiveとし、pause後は`paused`、起動時の旧running/pausingは`interrupted`へ確定して明示resumeを待つ。cancelは`canceled`へ確定して自動再実行しない。違反時は一覧・実行・recovery・overwriteを拒否して元bytesを維持する。未知 version を一覧では `incompatible` と表示し、同一作品のcurrent jobも含む自動 queue / background実行 / resume / recovery / overwrite / prune を拒否。未知versionの`novel_id`が文字列かつ安全な単一path componentとして特定できなければbackground実行・recovery・全作品のqueueを停止。malformed job は一覧・queue・recovery・全作品の prune を停止 | 対応 build、migration、または明示的な破棄・再投入。状態遷移と停止境界は [`extraction.md`](extraction.md) を参照 |
| `VA-EXTRACTION-INDEX` | `schema_version: 2`、derived | mismatch / malformed / 未知 version を quarantine し、current job file から rebuild | job file から rebuild |
| `VA-EXTRACTION-RESULTS` | `PRAGMA user_version = 3` | 人物の集計用インデックスを含め、作品ごとのトランザクションで確定。v3 以外の既存スキーマは読み込み、更新、削除を拒否。旧 YAML は明示クリアまで利用しない | 対応 build またはバックアップ。旧形式の自動移行・再生成・削除はしない |
| `VA-EXTRACTION-CHECKPOINT` | `schemaVersion: 5` + generation fingerprint、supported legacy なし | 順次抽出の集約済み状態に加え、`parallel_identity` は成功した runtime batch の正規化済み delta を保存する。schema、typed payload、novel、boundary、strategy、fingerprint mismatch では、running jobの自動再開停止を先に保存してからquarantineする。provider 呼出し前に停止し、空 checkpoint として自動再実行しない | 重複 request / cost を確認し、対応 build または明示再実行を使う |
| `VA-AI-USAGE` | `schema_migrations`、既知 latest `1` | migration 1 が既存3テーブルを検証・採用し、旧 request metadata 列を補完する。viewer-api startup と write / prune の RW open で supported migration を適用し、read は read-only open で検証だけを行う。future version は全経路で拒否し、自動 drop しない。transaction、process 内 write mutex、`journal_mode=DELETE` | 対応する新しい build または supported backup を使う。writer 停止・connection close 後に main DB を cold backup する |
| `VA-READER-AI-PROOFREAD` | JSON `formatVersion: 1` + `promptVersion: 5` | writer は current version を保存する。reader は JSON decode 後に format version と novel / episode ID を検証し、原文 ETag または prompt version が一致しない結果も表示しない。未知 format version は未生成として扱い、利用者が再生成すると current version で上書きする | 再生成する |
| `VA-READER-SEARCH` | `PRAGMA user_version = 1`（table schema + `BodyText` normalization contract） | open 時に version、required columns、`PRAGMA quick_check` を検査。不一致・破損は connection close 後に `.unsupported-*` / `.corrupt-*` へ quarantine し、current DB を新規作成。canonical reader document から lazy rebuild | cache のため履歴 migration は行わない。normalization 変更時は cache version と golden test を同時更新 |
| `NF-LIBRARY` | `schema_migrations`、既知 latest `8` | migration 8 は volumes.source_name を追加し、既存行は空文字で保持する。migration 7 は volumes.cover_path と revision を追加。既存の巻は表紙未設定・版番号 1 で保持する。migration 6 は EPUB の volumes と episodes.volume_id / kind を追加。原本と展開後のファイルを作品と一緒に保護し、epub-imports は 24 時間で失効する一時データとして扱う。read-only connection で ledger の最大 version を preflight し、RW connection でも PRAGMA・migration 直前に再検査する。supported latest 超過時は application-issued write / migration を行わず、論理 DB 内容を変更しない。番号付き migration、transaction、WAL、foreign key、incremental auto-vacuum。migration 4 の task table は queue invariant と request version を startup recovery 時に検証する。migration 5 は既存 task を保持したまま実行中の一意制約をサイト単位に広げる | 対応する新しい build または supported backup を使う。DB 単独で normalize / restore しない |
| `NF-CANONICAL-EPISODE` | JSON `schema_version: 1`。supported legacy version なし | work mutation の preflight で既存 `body_path` と新 target path を検査し、typed decode・API 応答・TOC metadata/status 更新・skip・prune・再保存より前に拒否する。field 欠落、`1` 以外、parse error では元 file と DB metadata を変更しない | 対応 build または supported backup を使う。`library.sqlite` と `works/**` を同じ consistency group で復旧する |
| `NF-RAW-EPISODE` | version なし | opaque HTML | schema migration 対象外。DB metadata、source URL、hash で管理 |
| `NF-ASSETS` | file format 固有、索引は DB | opaque binary | schema migration 対象外。DB metadata と hash の整合を検査 |
| `NF-TASKS` | migrations 4–5 | `fetch_tasks` / `fetch_task_queue` / `fetch_task_episode_checkpoints` | task request・状態遷移・idempotency・queue order・起動 recovery を管理する。`queued` のみ自動実行し、`paused` / `interrupted` / `failed` は明示 resume まで保持する |
| `EX-LIBRARY-V1` | `formatVersion: 1` | producer が YAML を生成。reader state 取得失敗は warning とし部分 export を作れる。import は unknown version / field / malformed data を mutation 前に strict reject し、dry-run と apply で同じ validator を使う | 未取得作品と存在しない話は warning 付きで skip し、既存優先で読書位置と栞を適用する |

`VA-NOVEL-SETTINGS`をschema v5対応前のbuildへロールバックする場合、旧buildはv5を読み込めないため、そのまま再保存して移行することはできない。サービスを停止してから対象buildが対応するv3またはv4のbackupを復元する。作品別読書設定を失ってよい場合は`state/novel_reader_settings.yaml`を退避または削除し、旧buildに対応schemaで再作成させてもよい。v4へ手動で戻す場合は`schema_version`を4へ変更し、v5で追加した`custom_replacements`を全作品から削除する。v3へ戻す場合はさらに`tilde_normalization`と`consecutive_period_normalization`も削除する。いずれも取得済み原文には影響しない。

人物・用語抽出では、`VA-EXTRACTION-RESULTS` の人物イベントに話 ID と本文識別値を目次順に保存し、処理済み範囲の先頭から保存済み境界までを照合する。表示・追加抽出では両方の目次が先頭から一致する範囲だけを使い、変更された範囲は再抽出時に置き換える。末尾が削除されただけなら、再抽出時に不要な履歴を削除し、残りは再送しない。目次順が話 ID の数値順と異なる抽出では、`VA-EXTRACTION-CHECKPOINT` の generation fingerprint に対象範囲の順序を含める。互換性と復旧手順は [人物・用語抽出機能](extraction.md) を参照。

## 4. schema 別の重要事項

### 4.1 reader state、bookmarks、preferences

`reading_state.yaml` の現行 shape:

```yaml
schema_version: 3
revision: 1
novels:
  "<novel_id>":
    last_read_episode_index: "120"
    position: 42
    state_version: 7
    updated_by_client_id: "reader-device-a"
    scroll:
      type: ratio
      value: 0.42
    updated_at: "2026-03-01T00:00:00.000Z"
```

- `state_version` は作品単位の CAS / tombstone 世代であり、document `schema_version` とは別である。
- `revision` は file 書換えごとに加算する document 内部世代であり、作品単位の `state_version` とは別である。
- `ExpectedStateVersion` が現在の `state_version` と一致しない場合は書き込まず、現在 state と conflict を返す。
- 旧 `line_number` は decode するが位置へ変換せず、`position` 欠落時は `0` とする。旧 line 単位と reader document の線形 position は意味が異なるためであり、新規保存、CAS 更新、tombstone 更新では `line_number` を書き出さない。
- `deleted` tombstone は stale client による復活を防ぐため物理削除しない。意味上の情報は `state_version` と `deleted: true` に限定し、既読位置、scroll、更新日時、client ID は復元しない。再 prune でも世代を加算する。
- `scroll.type` は `ratio` だけを認識し、値を `0..1` に clamp する。
- 空文字または空白だけの `updated_by_client_id`、不正な `last_read_episode_index` / `scroll` は正規化後の値として保持しない。
- 破損 YAML を empty document に置換せず、missing file だけ初期化できる。
- bookmarks、preferences、novel reader settings にも同じ unknown-version write fence 原則を適用する。

### 4.2 AI settings と暗号化 credential

AI settings は schema version 3 でプロファイルに任意の `image_model` を追加します。version 2 を読み取り、画像モデル未設定として扱います。設定を書き込むときに version 3 を保存します。ワールドマップセッションは新規作成時と既存セッションへの候補画像追加時に version 2 を保存し、version 1 のプロンプト専用セッションも読み取れます。旧バージョンに戻すときは、対応する data root 全体のバックアップを使用します。採用済み画像は独立したメモ添付として扱います。

作品メモは schema version 3 で任意の `visible_from_episode_index`（10進数字文字列）を追加します。表示開始の話と出典の話は独立しています。v1 / v2 のメモに表示開始は補完しません。次回保存時に v3 へ更新します。更新前にサービスを停止して data root 全体をバックアップし、旧 build に戻す場合はそのバックアップ全体を復元してください。

話のAI挿絵は作品メモの任意の `source` に `kind: episode_illustration`、`asset_id`、任意の場面名 `scene` と場面照合用の `scene_key`、任意の挿入位置 `position`（`after_block`、`content_etag`、任意の `before_break`）を追加し、既存メモはそのまま読み取れます。`position.after_block` は本文の段落だけを数えた0始まりの番号です。`position.content_etag` は取得時刻、章見出し、前書き、後書き、表記補正に依存しない本文段落の版です。前話の振り返りは `kind: episode_recap` と、対象話の `episode_index`、生成した短い `summary` を同じ任意の `source` に保持します。既存メモの事前移行は不要です。挿絵画像は既存のメモ添付として保存します。挿絵やワールドマップなどが参照する話 ID（`source.episode_index`）は schema version 2 以降、10進数字文字列として保存します。version 1 の整数形式も読み取れます。

- document schema version と `api_key_version` を独立管理する。
- encrypted credential の restore には同じ `AI_GENERATION_SETTINGS_MASTER_PASSPHRASE` が必要である。
- 現行 document は legacy 互換用の平文 `api_key` field を読み込む。master passphrase がない場合は暗号化 migration を行わないため、既存 file に平文 credential が残り、互換経路から使用され得る。
- data backup の復号情報と AI settings の master passphrase は backup 本体と分けて管理し、log に出力しない。
- unknown crypto version、passphrase 不足、認証失敗を「key なし」に正規化しない。
- plaintext から encrypted payload への lazy migration は recognized document にだけ適用する。
- viewer-api は起動時に typed load する。malformed document、未知 schema version、不正な crypto version、復号失敗は service 全体の起動を失敗させ、master passphrase 設定時の lazy migration もこの読込時に実行する。

### 4.3 character / term / extraction state

- 人物イベントと用語履歴は生成正本、人物プロフィールは表示用データとする。AI 生成では人物イベント・プロフィール・用語履歴と処理済み境界を作品単位の SQLite で同時に確定する。ヒューリスティックでは同じトランザクション内でプロフィールと用語を確定する。
- 一覧と地図の用語確認は、同じ読み取りトランザクションで目次との一致範囲と処理済み境界を確認する。地図のプレビューは行を展開しない。生成開始時には用語の行も読み取り、検証する。
- `journal_mode=DELETE` を用いる。SQLite のロック待ち上限は一覧などの読み取りで5秒、保存で30秒とし、読み取りと競合しただけで課金済みの抽出結果を失う可能性を下げる。サービス停止後に DB をデータルートごとバックアップし、人物・用語を別々に復元しない。明示クリア時は残存する rollback journal も削除する。
- 旧抽出 YAML と旧抽出 SQLite v1 の非移行は [upgrade 方針](quality-goals.md#upgrade-と互換性) の例外とする。v1 のファイルは [人物・用語抽出機能](extraction.md) の手順で手動退避する。
- job file は cache ではなく、利用者に見せる状態と重複実行防止の運用正本である。unreadable / unknown job を黙って一覧から消さない。
- checkpoint mismatch は correctness 上再計算できても、既に発生した provider request と cost を戻せない。単に「破棄・再実行が安全」としない。
- extraction job は `queued`、`running`、`pausing`、`paused`、`interrupted`、`canceled`、`completed`、`failed`、`incompatible` の状態を区別し、schema version と状態遷移を一体で検証する。

抽出固有の保存順、公開境界、retry は [`extraction.md`](extraction.md) を参照する。

### 4.4 viewer-api SQLite

`ai_usage.sqlite` は reader state や AI settings の正本ではないが、producer が投入した token / cost 等の利用情報、request 分類、tool I/O、分析用 snapshot は再生成不能である。migration 1 は既存 schema を検証して採用し、runtime の `CREATE TABLE IF NOT EXISTS` と request metadata column fallback を置き換える。viewer-api は HTTP 公開前に既存 DB の supported migration を適用し、GET 系の read path は DB bytes や mode を変更しない read-only connection を使う。未知の将来 migration は startup / read / write / prune のすべてを停止し、schema mismatch で drop / rebuild しない。rollback journal の `journal_mode=DELETE` を明示し、service 停止後は data root 全体の copy に main DB を含める。

現行の読書AI snapshot は `message` / `history` / `answer` の本文を会話用の専用 field としては保存せず、件数・文字数を保存する。ただし、件数・深さ・文字列長を制限した tool request / result には、モデルが転記したユーザー文言・検索語や、作品本文の excerpt / snippet / passage 等が含まれ得る。この制限処理は内容の redaction ではなく、usage store に key 名・内容ベースの汎用 redaction はない。既知 producer は AI credential を構造へ含めず、自由記述を上限付き tool I/O に限定する契約を再帰的な構造 test で固定する。失敗 run の `error_message` は snapshot 外の列であり、provider 由来文言が含まれ得るため契約 test の対象を分ける。

`reader_search.sqlite` は correctness に影響しない cache である。`user_version = 1` は table schema と `BodyText` / 検索対象 text の normalization contract を一体で表す。required column に加え、runtime の upsert conflict target と一致する `(novel_id, episode_index, content_etag)` の複合 primary key または同値の非 partial unique constraint を必須とする。version、schema、`quick_check` の mismatch / 破損時は DB connection を close し、旧 main DB と残存 journal / WAL / SHM を quarantine してから current DB を新規作成する。本文は canonical reader document の通常アクセスで lazy rebuild する。full rebuild と作品 prune は繰り返しても current cache の意味が変わらない。quarantine file は自動削除せず、復旧確認後に機微データとして cleanup する。

### 4.5 novel-fetcher storage

- `library.sqlite` と `works/**` は1つの logical consistency group である。
- `library.sqlite` は WAL と番号付き migration を使う。existing DB は read-only connection で、未 checkpoint WAL を含む ledger view の最大 version を preflight する。その後に RW connection を開き、WAL / auto-vacuum 等の PRAGMA と既知 migration の適用直前にも同じ検査を行う。未知の将来 migration では path、observed / supported version、復旧案を報告し、application-issued write / migration を開始しない。
- この DB guard の zero-mutation は SQLite の論理 schema・data と application-issued write に対する保証である。SQLite 自身が open 時に既存 journal / WAL を recovery したり、`-wal` / `-shm` 等の補助 file を作成・更新・整理したりする可能性があるため、consistency group の物理 bytes 不変は保証しない。backup / restore は main DB 単体の byte 比較ではなく、writer barrier または online backup を用いる。
- canonical episode JSON は work mutation の preflight で、今回再保存する episode だけでなく、`skip_unchanged` 対象、prune 対象、DB 上の旧 `body_path`、新しく計算した target path をすべて検査する。非対応 schema が1件でもあれば TOC metadata、取得 status、failure metadata、file を変更せず work 単位で停止し、個別 episode の fetch failure として記録しない。保存直前にも再検査する。
- canonical episode の現行 writer / reader が support するのは v1 だけで、supported legacy version はない。field 欠落は legacy とみなさず拒否する。
- raw HTML と asset は再取得可能な場合があっても同一 bytes を保証できないため、履歴保存を重視する backup から自動除外しない。
- task state は novel-fetcher owner 内に置き、future-version write fence、request shape、queue invariant、work reservation を起動時と mutation 前に検査する。

### 4.6 library export

現行 `formatVersion: 1` export は export timestamp、件数、warning、作品識別・metadata、reading state、bookmarks を含む。本文、asset、AI 生成 state、AI settings、AI usage、server cache は含まないため、server backup / restore と呼ばない。

`formatVersion: 1` importer は viewer-api の `POST /api/library/import` が所有する。strict shape / version validation と unknown field 拒否をmutation前に行い、dry-runとapplyで同じ判定を使う。作品はexport時の `novelId` で既存libraryへ照合し、未取得作品と存在しない話はwarning付きでskipする。

取り込みの上限は YAML ファイルと送信用の JSON リクエストそれぞれ4 MiBとする。ブラウザはファイル読み込み前と JSON 送信前にサイズを確認する。

競合方針は個人利用向けの安全な既定として「既存優先」に固定する。既読位置は既存値がない場合だけ復元し、栞は作品・話・位置・labelが同じものを重複追加しない。apply中はviewer-apiのstate facadeで更新を直列化し、既読位置と栞をそれぞれ一括でatomic writeする。`reading_state.yaml` と `bookmarks.yaml` の更新前snapshotを保持し、途中失敗時は両fileをatomic writeで復元する。本文、asset、未取得作品の自動取得は行わない。

書き出した YAML には `readingState.updatedAt` が含まれるが、既読位置を復元した作品の最終既読日時（`lastReadAt`）には復元時のサーバー時刻を使う。既読位置がすでにある作品の日時は変わらない。

## 5. prune と reconciliation

### 5.1 現行

作品削除成功後、`viewer-api` は対象 ID を正規化・重複排除し、全対象について次を read-only preflight する。

1. reading、bookmarks、reader jump history、novel settings
2. 抽出結果 SQLite、extraction jobs、checkpoints
3. publications
4. `ai_usage.sqlite` の future migration と baseline migration 可能性
5. 作品メモとワールドマップセッションの YAML の schema version と識別子

いずれかに unknown version、malformed document、I/O error、partial usage schema があれば最初の mutation 前に全体を拒否する。特に malformed extraction job / checkpoint は `novel_id` を安全に特定できないため、対象外作品の削除も停止する。malformed job はさらにjob一覧・新規queue・起動 recoveryを停止し、checkpointは対象生成・対応jobのrecoveryでprovider呼出し前に停止する。preflight 後は再生成可能な `reader_search.sqlite` の作品 row を先に削除し、各作品について次の順に処理する。

1. reading state を tombstone 化し、bookmarks、reader jump history、novel reader settings を削除
2. 抽出結果 SQLite、旧抽出 YAML、derived job index、job、checkpoint を削除
3. publications の作品 entry を削除
4. AI 校正の派生データを削除
5. ワールドマップセッションと、作品メモおよび添付画像を削除
6. `ai_usage.sqlite` の作品紐づき run / request / snapshot を削除

reader preferences と AI settings は作品非依存なので prune しない。derived job index / reader search は正本の unknown version fence を妨げず削除できる。再 prune は reading tombstone の世代だけを加算し、他の削除対象を復活させない。複数 file / DB を跨ぐ全体 transaction はないため、preflight 後の I/O failure や process crash では先行変更を rollback しない。orphan / partial failure は次回の runtime access と service log で確認する。

### 5.2 cache version

`reader_search.sqlite` は version mismatch を検出したら作品単位 mutation ではなく安全な cache quarantine / rebuild を選ぶ。再生成可能 cache のため、正本の operation-wide fence とは別に扱う。

### 5.3 診断

runtime repository は parse error と unknown version を読み書き時に fail-closed で検出し、元 file や DB を変更せず、path、observed version、supported version、復旧案を error に含める。
job index や reader search cache は再構築または quarantine する。人物プロフィールは抽出結果 SQLite の一部として保存し、診断時に自動再構築しない。
SQLite の手動 `PRAGMA quick_check` は [`deployment.md`](deployment.md#state-の診断) を参照する。

## 6. backup、restore、rollback

backup は `viewer-api` と `novel-fetcher` を停止し、`state/` と `novel-fetcher/` を含む data root 全体を一度に copy する。
稼働中の file や SQLite を順次 copy する方法と、DB、作品、schema 単位の部分 backup は正式な復旧手段として扱わない。

restore は両 service を停止したまま、空の data root または新しい volume へ backup 全体を復元する。
復元後は backup に対応する build を起動し、その build の startup migration と version guard に検証を委ねる。
現在の data を残した上書き restore と、application binary だけを戻す in-place downgrade はサポートしない。

rollback では upgrade 前に取得した data root 全体と、それに対応する旧 build を組み合わせる。
backup の暗号化、保存先、copy 完了性、retention、復号情報の管理は運用者または外部 backup 基盤が担う。
標準 compose の named volume を使う具体的な backup、restore、診断 command は [`deployment.md`](deployment.md#backup-と-restore) を参照する。

## 7. schema 変更 PR の完了条件

永続 schema を変更する PR は、該当する項目を満たす。

- [ ] registry の該当 ID を同一 PR で更新した
- [ ] 現行 version と変更後 version を明記した
- [ ] version を上げる / 上げない理由を round-trip compatibility を含めて説明した
- [ ] support する旧 version と未知将来 version の read / write / recovery を定義した
- [ ] unknown future version で元 file / DB を変更しない test がある
- [ ] 旧 fixture の read test と current writer の golden fixture または semantic round-trip test がある
- [ ] migration の idempotency test がある
- [ ] job / checkpoint / queue なら重複外部呼出し、重複課金、重複適用の test がある
- [ ] multi-file commit の crash point と recovery を説明した
- [ ] prune の対象、繰り返し安全性、reading tombstone の世代加算を test した
- [ ] rollback 可否と必要な退避手順を記載した
- [ ] credentials、第三者本文、model output、AI usage snapshot の file mode、credential 非包含または redaction を確認した
- [ ] `architecture.md` と機能仕様に矛盾しないことを確認した
- [ ] export / import なら malformed、unknown version / field、dry-run、zero-mutation failure を test した

## 8. follow-up

| Issue | gap |
| --- | --- |
| [#15](https://github.com/iuill/narou-viewer/issues/15) | 完了: novel-fetcher task state の path、version、状態遷移、idempotency、recovery |
| [#16](https://github.com/iuill/narou-viewer/issues/16) | 完了: extraction job / checkpoint の状態機械、incompatible state、再実行 cost 保護 |
| [#17](https://github.com/iuill/narou-viewer/issues/17) | 完了: `EX-LIBRARY-V1` strict importer、dry-run、atomic apply、conflict policy |
| [#20](https://github.com/iuill/narou-viewer/issues/20) | 完了: viewer-api file state の version guard、write / prune fence、fixture / migration test、character profile schema |
| [#21](https://github.com/iuill/narou-viewer/issues/21) | 完了: `ai_usage.sqlite` の番号付き migration、future-version guard、snapshot の credential・ユーザー文言・作品本文保持契約 |
| [#22](https://github.com/iuill/narou-viewer/issues/22) | 完了: `reader_search.sqlite` の cache version と安全な quarantine / rebuild |
| [#23](https://github.com/iuill/narou-viewer/issues/23) | 完了: novel-fetcher DB / canonical episode の future-version guard |
| [#24](https://github.com/iuill/narou-viewer/issues/24) | 旧横断診断 tooling として完了後、runtime guard と手動診断へ移行して撤去 |
| [#25](https://github.com/iuill/narou-viewer/issues/25) | 旧専用 tooling として完了後、writer 停止中の data root 全体 copy へ移行して撤去 |
