# novel-fetcher task recovery runbook

この文書は Issue #15 で追加した `novel-fetcher` の永続 task queue を、再起動・backup restore・一時停止後に確認するための運用手順です。

## 状態の意味

- `queued`: 同じサイトの queue 順に自動実行される。
- `running`: 現在実行中。process 再起動後に残っていた場合は startup recovery の対象になる。
- `paused`: 利用者が一時停止した task。自動実行せず、同じ task ID の再開操作を待つ。
- `interrupted`: shutdown、異常終了、または recovery により実行が確定しなかった task。自動再実行せず、明示的な再開を待つ。
- `failed`: 処理エラーで終了した task。原因を確認してから再試行する。
- `canceled`: 利用者が破棄した task。task-level resume は行わず、必要なら新しい取得要求を投入する。
- `succeeded`: 保存処理の commit fence まで完了した task。commit 後に遅れて cancel が記録された場合も、起動時 recovery は確定済みの保存結果を優先する。

`running` の `requestedAction` が `pause` または `cancel` の間は、実行中の HTTP request、retry wait、host rate-limit wait が停止するのを待ちます。
永続化済みの同じ action の再送は `changed:false` として冪等に扱い、異なる action への切り替えは `409 Conflict` とするため、最初の action が terminal state へ確定してから次の操作を行います。
永続化が一時的に失敗した場合は、停止済み context を元に戻さず、同じ action の再送と runner の finalization が SQLite 書き込みを再試行します。
UI は optimistic に最終状態を確定せず、次の polling 結果を正本として扱います。

download の予約 identity は、対応サイトの作品 ID を正規形とします。同じ作品を N コードと小説家になろう URL、またはカクヨムの作品 URL と episode URL で重ねて投入しても同一作品として扱います。同じ identity・option の要求は既存 task ID へ dedupe し、option が異なる要求や同じ作品への update / resume は先行 task が予約を解放するまで conflict にします。

公開 API は複数の対象を配列で受け取りますが、受理時に 1 resource ずつ別 task へ分割します。
永続 request は `download` なら 1 target、`update` / `resume` なら 1 work ID だけを保持します。
task summary の `targets` / `novelIds` は Service API 契約との互換性のため配列で返しますが、1 task に複数 resource は含めません。

## サイト別の実行順

小説家になろうとカクヨムはそれぞれ 1 作品ずつ並行に処理します。同じサイトの新規ダウンロード・更新・取得再開は同じ実行枠で、投入順に処理します。他サイトのタスクが先に投入されていても、そのサイトの完了を待つ必要はありません。URL と N コードは取得時と同じサイト判定を使い、作品 ID 指定の更新・取得再開は保存済みの取得元 URL を参照します。対応サイトを判定できない対象は別枠で従来どおりエラー処理します。

作品間の待機 `NOVEL_FETCHER_WORK_INTERVAL_MILLIS` は実行枠ごとに適用します。ホスト別のリクエスト間隔と retry、SQLite の単一 writer は変更しません。挿絵の取得とアクセス待ちの間は writer を保持しません。取得した画像は一時ファイルに置き、本文・画像の確定と DB・チェックポイントの更新にだけ書き込みトランザクションを使います。

既存 DB は起動時に migration 5 が適用されます。タスク・待機順・保存済みのデータはそのままで、実行中の一意制約だけがサイト単位になります。migration 5 適用後に旧 build へ戻す場合は、事前に取得した対応 backup を使います。

## 通常の確認

1. ライブラリの「管理」→「動作状況」で実行中の task と待機・一時停止・中断の件数を確認する。「ダウンロード」タブに切り替えると、一括更新の進捗も作品ごとに確認できる。
2. task card の進捗、対象、`resumeEpisodeId` を確認する。
3. `paused` / `interrupted` / `failed` は、原因と保存済み話数を確認してから「再開」または「再試行」を押す。
4. 再開後は同じ task ID のまま queue 末尾へ入り、同じ task の有効な episode checkpoint は再取得されないことを確認する。

内部 API を直接確認する場合は、取得 sidecar の task API ではなく、通常の BFF 経路を使います。

```text
GET  /api/fetcher/tasks/summary
POST /api/fetcher/tasks/{taskId}/pause
POST /api/fetcher/tasks/{taskId}/resume
POST /api/fetcher/tasks/{taskId}/cancel
```

## 再起動・restore 後

1. writer を停止した状態で cold backup / restore を実施する。
2. 対応 build を起動し、migration と startup recovery のログを確認する。
3. `queued` が同じサイトの queue 順に実行されることを確認する。
4. `interrupted` が勝手に実行されていないことを確認する。必要なものだけ明示的に再開する。
5. novel-fetcher の startup recovery log に task request、queue、checkpoint、canonical file の error がないことを確認する。SQLite 自体の切り分けが必要なら、writer 停止中に `PRAGMA quick_check` を実行する。

標準 compose の named volume で実行する command は、[`deployment.md` の state 診断手順](deployment.md#state-の診断)を使います。
次の直接実行例は、repository の `data/` を bind mount する開発構成だけを対象にします。

```bash
sqlite3 ./data/novel-fetcher/library.sqlite 'PRAGMA quick_check'
```

`queued` task に queue row がない、queued 以外に queue row がある、再開可能な task の未知 request version、同一作品の予約 task 重複などは自動推測で修復しません。
対応 build または同じ consistency group の supported backup を使って復旧してください。
startup recovery が request を検証するのは `queued`、`running`、`paused`、`interrupted`、`failed` です。
再開しない `succeeded` / `canceled` の履歴は起動可否を左右させませんが、保持期間は別途運用ポリシーを定めるまで自動削除しません。

task state の読み取りに失敗した場合、sidecar は空キューとして成功応答を返しません。HTTP 5xx と `failed to read task ... state` のログを storage 障害として扱い、SQLite と canonical file の診断を行ってください。

## 一時停止・中止の判断

- 一時停止: 保存済み episode を保持して、後で同じ task を続行したい場合。
- 中止: task を破棄し、同じ対象を新しい option で投入し直す場合。
- 中断: process の終了や障害で実行が確定しなかった場合。resume 前に外部副作用との重複が許容できるかを確認する。

task 状態の正本は SQLite だけです。
`taskqueue.Queue` は永続 repository と wake 通知をまとめる adapter であり、別の queue 状態を memory に保持しません。

control と claim handoff は task ID 単位で直列化します。
runner は task を claim した後の `requested_action` を読んでから executor を開始するため、開始境界でも SQLite が受理した action を context cancellation に反映します。
別 task の control は同じ lock を共有しないため、SQLite writer を待っている queued task が実行中 task の context cancellation を妨げることもありません。

`running` 中は、最初の pause または cancel が context を停止してから同じ action を SQLite へ保存します。
この一連の操作は同じ task の範囲で runner が直列化します。
永続化済みの同じ action の再送は `changed:false`、異なる action は `409 Conflict` です。
SQLite 書き込みが一時的に失敗した場合、同じ action の再送は未完了の永続化を再試行し、executor 終了後も runner が backoff 付きで再試行してから terminal state を確定します。

executor の終了後から SQLite の terminal 更新が完了するまでは、runner が旧 attempt を保持します。
この間の新しい pause、cancel、resume は `409 Conflict` であり、`changed:true` として受理しません。
既に受理済みの同じ pause または cancel を再送した場合だけ、SQLite の同じ action を `changed:false` として返します。
resume は runner が旧 attempt を解放した後に再送してください。
再開後に同じ resume を再送し、task がすでに `queued` または `running` なら `changed:false` で成功します。

terminal status の正本は SQLite です。
`Finalize` は同じ transaction 内で `requested_action` と `execution_committed` を読み、未 commit なら durable action を、commit 済みなら `succeeded` を優先します。
作品の完了 commit も `requested_action` が空の場合だけ成功するため、control と完了処理は SQLite 上で先に commit した側が勝ちます。
1 task は 1 作品だけを処理し、その作品の完了と同時に `execution_committed` を立てます。
永続 request の kind と resource 形状が一致しない場合は、startup recovery と実行開始時の双方で拒否します。

SQLite は単一 writer connection を維持し、task summary、counts、detail は WAL の read-only pool から一貫した snapshot として読みます。
長い作品保存 transaction 中も UI polling は writer connection の解放を待ちません。
control の書き込みは利用者意図を HTTP client の切断で失わないよう runner 管理の context で継続します。

第三者作品の本文、raw HTML、画像、provider の出力をログや issue に貼り付けないでください。障害報告には task ID、status、attempt、phase、進捗、エラー種別だけを記録します。
