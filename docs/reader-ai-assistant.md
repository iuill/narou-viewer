# 読書AI機能

この文書は、本文表示画面の「読書AI」に関する機能仕様をまとめる。全体の責務分離、データ境界、API 一覧は [`architecture.md`](architecture.md) を優先する。

## 目的

- 長編小説を読み直すときに、人物、用語、状況、直近の出来事を思い出しやすくする。
- 作品内検索、本文ロード、生成済みの人物・用語一覧参照を AI が tool として使い、根拠を集めて回答する。
- 未読話の情報を混ぜないことを最優先する。

## 導線

- AI 設定の読み込み中と保存中は連携モードを切り替えられない。連携モードを変更すると、サーバーが返した有効な生成方法に応じて読書AIの利用可否を更新する。ページの再読み込みは不要で、編集中のプロファイルは保持する。
- 本文表示画面の読書メニュー、または下部ボタンの「読書AI」から reader panel として開く。
- 「現在話を含む」は同じ作品を開いている間、作品ガイドの人物・用語・地図と共有する。作品を開き直すと前話までに戻る。各発話の参照上限は送信時点の値を保持する。EPUB では発言者と時刻の下に参照上限を表示し、長い巻名・章題は折り返す。
- 本文を選択し、選択範囲が確定するとポップアップが開く。人物の名前、フルネーム、別名、用語名に一致する項目があれば、作品ガイドの「人物」「用語」タブにある「現在話を含む」設定に従って説明を表示する。
- 人物・用語の照合は100文字以内の選択に対応する。100文字を超える選択からも読書AIの質問を作れる。
- ポップアップで「読書AIに聞く」を押すと、質問欄に「選択テキストってなに？」が入る。下書きがあるときは末尾に追記する。質問は編集でき、送信操作を行うと質問、作品本文の抜粋、ツールが取得した人物・用語情報が OpenRouter などの外部 AI サービスに送られる場合がある。
- 目次、栞、表示設定、作品ガイドと同じ reader panel 系 UI に揃える。
- チャット履歴は、同一作品を開いている間はクライアント側で保持し、会話履歴そのものをサーバ側の正本 state としては永続化しない。
- ただし、読書AIの usage / run 分析用 snapshot は `state/ai_usage.sqlite` に保存する。`message` / `history` / `answer` の本文は会話用の専用 field としては保存せず、会話件数と文字数を記録する。一方、件数・深さ・文字列長を制限して保存する tool request / result には、モデルが `query`、`name`、`summaryFocus` へ転記したユーザー文言・検索語と、tool が返した作品本文の excerpt / snippet / passage、local summary、人物・用語情報が含まれ得る。この制限処理は内容の redaction ではなく、usage store に credentials 系 key の汎用 redaction もないため、producer が AI credential を含めない構造を組み立てる。この DB は現在値の正本ではないが再生成不能な監査・利用履歴であり、schema と復旧方針は [`state-schema-policy.md`](state-schema-policy.md) を参照する。

## ネタバレ境界

- EPUB では「前巻まで」も選択できる。目次順で直前の巻の最終章を上限にし、参照範囲内の巻の表示名・題名と話番号の範囲を外部 AI に送る。

- 境界は `episodeIndex` を基準にする。
- 本文画面では「現在話を含む」を既定で無効にし、直前話を上限とする。有効にした場合だけ現在表示中の話を上限へ含める。第1話では、有効にするまで質問を送信できない。
- `viewer-web` は `novelId`、実際に開いている `currentEpisodeIndex`、選択した `spoilerBoundaryEpisodeIndex`、直近会話履歴、ユーザー発話を送る。同一作品では話移動や境界切替後も会話を保持し、各発話にその時点の参照上限を記録する。全作品で、現在の上限より先を参照した会話や元の参照上限を確認できない会話は質問と回答の両方を送信履歴から除く。新しい検索、本文ロード、人物・用語情報参照にはリクエスト時点の上限を適用する。
- `viewer-api` は両方の episode index を目次と照合する。「前話」「直近N話」などの相対表現は実際の現在話を基準に解決し、本文・検索・人物・用語の取得可否には `spoilerBoundaryEpisodeIndex` を強制する。通常応答・ストリーミングともに `spoilerBoundaryEpisodeIndex` は必須。省略・空文字の場合は外部 AI を呼び出す前に HTTP 400 を返す。
- 「直近N話」は、選択した参照上限を終端とするN話として扱う。
- 境界外の検索、本文ロード、人物・用語情報参照はサーバ側で拒否する。

## 実行境界

- 読書AIの agent loop は `viewer-api` 内で動く。
- LLM 接続は internal AI module の OpenRouter chat/tool calling 経路を使う。
- 作品本文や state へのアクセスは `viewer-api` の local tool に閉じ込める。AI 実行層が `novel-fetcher/works/*` を直接読む構成にはしない。
- 将来 MCP endpoint を追加する場合も、ネタバレ境界の最終検証は `viewer-api` 側に残す。

## 主要 tool

- `get_current_episode`: 現在話の参照情報を返し、現在話がネタバレ境界内の場合だけ本文抜粋も返す。
- `get_previous_episode`: 前話のタイトルと本文抜粋を返す。
- `load_episode`: 指定話を境界内で読み込む。
- `load_episode_range`: 最大20話の範囲を読み込む。広い振り返りでは `output: "summary"` と `summaryPurpose` / `summaryFocus` を使い、中間要約を返す。
- `search_episodes`: 最大50話の範囲で作品内検索し、話数、話タイトル、スニペット、本文位置を返す。
- `search_full_text`: 現在のネタバレ境界内を広く検索し、本文全体ではなく run 内限定の `hitId`、話数、話タイトル、スニペット、本文位置、score を返す。初出、過去の言及、長編全体の具体語探索に使う。検索結果は score 上位の `topMatches` と、既読範囲を話数帯で横断する `coverageMatches` に分け、`matches` には両者を統合して返す。`maxResults` は `topMatches` の最大数で、`matches` は `coverageMatches` 追加により `maxResults` を超える場合がある。候補総数、マッチした話数、最初/最後のマッチ話数、score 上位枠の打ち切り有無、未返却候補数は metadata として返す。query は短い具体語検索に限定し、長すぎる query や term 過多の query は回復可能な tool error とする。
- `load_passages`: 同一 reader-assistant run 内で `search_full_text` が返した `hitId` の周辺本文だけを読み込む。未知 `hitId` や境界外 context は回復可能な tool error とし、再検索を促す。
- `list_characters` / `list_terms`: ネタバレ境界かつ生成済み範囲で見える人物を最大20件、用語を最大30件返す。人物は既存の重要度カテゴリなどで並べた先頭、用語は現在の用語一覧順の先頭を返す。引数は受け付けない。生成済みの範囲で対象の名前が分かるなら、一覧に含まれるかにかかわらず `lookup_*` を使う。生成が部分的な場合は、一覧が上限に達していても未処理の既読範囲の本文検索を優先して案内する。
- `lookup_character` / `lookup_term`: 必須の `name`（1〜120文字）を使って完全一致検索する。人物は表示名・フルネーム・別名、用語は用語名が対象で、説明や読みは対象外。本文の選択検索と同じ索引と正規化（Unicode NFKC、前後の空白、英字の大小）を使い、境界内で見える候補だけ返す。返却上限は一覧と同じ。検索できたときは `matchStatus` が `found`、`ambiguous`、`not_found` のいずれかになる。未生成や読み込み失敗は一致なしと区別する。
- 4ツールとも `totalCount`、`returnedCount`、`truncated` を返す。一覧の総件数は現在のネタバレ境界と生成済み範囲の両方で見える件数、完全一致検索の総件数はその範囲で名前が一致した件数。生成境界が手前なら `status: "partial"` と `processedUpToEpisodeIndex` で示す。生成範囲が途中であることと件数上限で打ち切ったことは別扱い。必要な情報が見つからなければ `search_full_text` で既読本文を検索する。
- 以前の `get_character_snapshot` / `get_term_snapshot` は新しい tool 定義には含めない。過去の実行記録は変更しない。

20話または50話を超える範囲指定は agent loop 内で回復可能な tool output として返し、モデルに分割再実行を促す。境界違反や危険な入力は安全上のエラーとして扱う。

## API

- `POST /api/library/novels/{novelId}/reader-assistant/chat`
  - 非 streaming の最終回答を返す。
- `POST /api/library/novels/{novelId}/reader-assistant/chat/stream`
  - `application/x-ndjson` で `status`、`tool_call`、`tool_result`、`result`、`error` を返す。
- request の `currentEpisodeIndex` は実際に開いている話、`spoilerBoundaryEpisodeIndex` は参照上限を表す。response の `currentEpisodeIndex` は実際の現在話、`maxEpisodeIndex` は参照上限を表す。
- 読書AIの run / request 単位の usage は、ライブラリの「管理」→「AI機能」→「利用状況」で「表示する機能」を「読書AI」に絞って確認できる。

## テスト観点

- 境界外の `load_episode` / `search_episodes` が拒否され、人物・用語の一覧や完全一致検索にも境界外のデータが出ない。
- `load_episode_range` と `search_episodes` の範囲上限が守られる。
- mock LLM で tool call を伴う streaming 応答が成立する。
- UI が設定未完了、検索中、本文ロード中、長い回答、エラーを表示できる。
