# 人物・用語抽出機能

本文から人物一覧と作品固有の用語一覧を同じ抽出 response で生成する機能の仕様を定める。全体の責務分離は [`architecture.md`](architecture.md)、永続 schema の version、互換性、共通 recovery は [`state-schema-policy.md`](state-schema-policy.md) を優先する。

## 境界と表示

- 話 ID（`episodeIndex`）は識別子として照合する。抽出、処理済み範囲、人物・用語の表示境界は目次（掲載順）を使い、指定話と保存済み境界のうち目次上で先の位置へは進まない。
- 本文画面では「現在話を含む」を既定で無効にし、直前話を生成・表示境界とする。有効にした場合だけ現在表示中の話を境界へ含める。第1話では、有効にするまで生成を実行できない。 「現在話を含む」は読書AIと地図でも共有し、作品を開き直すと既定値に戻る。
- `GET /api/library/novels/{novelId}/characters` は人物一覧、`GET .../terms` は用語一覧を返す。
- 両 API は人物と用語を同時に確定した SQLite の処理済み境界を使う。目次の変更があれば、現在の目次と保存済み目次が一致する範囲内だけを公開する。
- 用語 API は人物の表示一覧を組み立てず、保存済み境界と目次の一致範囲だけを使う。SQLite の処理済み境界は人物履歴の行を展開せずに取得する。
- 用語の `reading`、`category`、`description` は履歴として保持し、境界以下の最新 snapshot を選ぶ。読みは本文に明示された場合だけ保存する。
- 生成済みで用語が0件の場合も `terms: []` の document を保存し、API は `ready` を返す。
- 要求境界より committed frontier が手前の場合、人物・用語 API は `partial` と生成済み範囲の一覧を返す。`not_generated` は生成済み frontier 自体がない場合に限る。

### EPUB

巻順と巻内の章順を合わせて目次順とします。口絵・紹介とあとがきは話 ID とハッシュを保持し、人物・用語の抽出には本文チャンクを作りません。読み飛ばした巻でも、目次で境界より前なら既読範囲に入ります。人物・用語・地図で「前巻まで」を選ぶと、現在の目次順で直前の巻の最終章が上限になります。並べ替え、差し替え、削除後は変更箇所以降の再抽出が必要になる場合があります。取り込みや巻の変更だけで抽出は始まりません。AI 機能を実行すると EPUB の本文や抜粋が外部サービスに送信されることがあります。

## pipeline と保存

- serial、parallel identity、discovery + parallel correction の3戦略が、detail extraction 1 response から人物と用語を同時生成する。抽出方式は人物・用語を含む抽出ジョブ全体へ適用する。
- parallel identity と discovery + parallel correction の detail extraction は、各本文バッチを人物用・用語用に二重送信せず、1回の並列リクエストで人物差分と用語の事実差分を同時抽出する。
- 抽出用の本文読み込みは、対象範囲を決めた目次の内部IDで取得 sidecar に本文を要求する。話ごとに目次を取り直さず、本文応答の掲載位置がその目次と食い違う場合は生成を中断する。本文の識別値は本文応答から取得する。
- 並列方式の同時LLMリクエスト数は「AI生成 > 設定 > 人物・用語抽出」で「自動（最大20）」または手動の1〜20を選べる。未設定時は自動とし、保存済みの1〜20は手動設定として維持する。API / YAML の値 `0` は自動を表す。自動は各段階で実際に残っている話を重複抜きで数え、3並列を基準に、100話につき1枠（端数切り上げ）を目安として増やす。ただし、残りバッチ数と20は超えない。1600話なら最大16枠、2000話なら最大20枠が目安で、再開時は保存済みバッチを除く。名前の事前探索と詳細抽出に適用し、順次抽出や抽出後の名寄せなどには適用しない。
- Linux ではバッチの割り当て時にホストの空きメモリ（`MemAvailable`）を確認し、余裕が少なければ自動・手動とも新規割り当てを最大3並列に抑える。空きメモリを取得できない場合、自動は最大3並列とし、手動は指定上限を維持する。実行済みの割り当ては取り消さない。この制御はコンテナ単体の使用量や、本文の先読み・結果の集約・保存を含む総メモリの上限を保証しない。
- 並列実行中のjob APIは、各workerの番号、batch番号、処理中の開始・終了話、名前の探索・抽出準備・詳細抽出・再開用データ保存の段階を`activeWorkers`で返す。本文画面は進行中のworkerを話数範囲つきで表示し、完了または失敗したworkerを一覧から除く。
- 本文画面では、読書メニューまたは下部ボタンの「作品ガイド」から「人物」「用語」タブを開く。抽出した用語は同じパネルの[「地図」タブ](world-map.md)でも使う。
- 作品ガイドの「人物」「用語」タブは、進行中jobがある間は前回の取得完了から2秒後にjob状態だけを逐次取得し、完了を検知した時点で人物・用語・job状態を一度まとめて再取得する。進行中jobがない間は、前回の取得完了から4秒後に人物・用語・job状態を逐次再取得する。全体取得が実行中の場合は重複して開始しない。
- `characterUpdates` は現在バッチの差分だけを受け取り、既存人物の初登場話は更新 response で変更しない。
- discovery の人物名候補は response の話数を当該バッチで検証し、最終補正では既存の名前・別名の話数を維持する。補正理由は物語上の人物履歴へ保存しない。
- 人物の名寄せは、一括リクエストが件数やコンテキストの上限に収まらない場合、または再試行後も出力が途中で切れる場合に、名前・別名などの一致で比較グループに分ける。互いに独立した小グループは1リクエストに同梱できるが、グループをまたぐ判定は採用しない。大きなグループは共通候補を含む小グループへ分割する。共通候補との同一性はモデルの判定に従い、2候補でも収まらない組は自動統合しない。最終補正も上限に応じて分割し、1候補でも収まらない場合は補正せずに残す。
- 出力切れ後の分割によって追加するモデルリクエストは、名寄せ・最終補正それぞれの1回の実行につき最大8件とする。1件内の出力再試行と、送信前に件数・入力長の上限を判定して分割した通常リクエストは別に数える。上限に達した分だけ統合・補正を見送り、既に取得した判定は維持する。人物IDを持つ候補が比較グループ内にいれば、件数・トークンのどちらで分割する場合も共通候補として優先する。
- 人物の同一性判明は `identity_merge_events` に source / target ID と有効話数を保存する。明示的な `mergeProposals` は返却した runtime batch の境界、identity resolver の判定は生成上限を有効話数とし、それより前の表示境界では別人物のまま投影する。
- 並列バッチの用語説明は、そのバッチで新しく判明した事実差分として受け取り、`description_facts` に話単位で保存する。表示時だけ境界以下の事実を合成し、中間話ごとの累積 snapshot を重複保存しない。後続プロンプトへ渡す説明は長さを制限する。
- character event / profile の `identity_merge_events` も旧ビルドでは無視される。旧ビルドで保存し直すと時系列identity情報を失うため、同じくロールバック前にstateを退避する。
- snapshotを持たない用語は、表示境界以下の事実をすべて連結して説明を構築する。長編で説明が長くなる場合の表示要約・折りたたみはfollow-upとする。
- serial は従来どおり直前までの用語 snapshot を次バッチへ渡し、LLM response 自体に自己完結型 snapshot を返させる。
- AI provider に送る既存用語候補は最大16件です。バッチ本文に登場する用語を優先し、同じ優先度では目次上の最新履歴が後ろの用語を先に選びます。説明や読み・分類も目次順で組み立て、目次にない履歴は候補の評価と説明から除きます。目次の位置情報がない場合に限り、既存の用語履歴を話 ID の数値順で評価します。
- response の `terms` は必須で、欠落または `null` は job failure とする。
- OpenRouter で人物・用語一覧を生成するときは、各工程で使用するモデルの `supported_parameters` に `temperature` が含まれないことを確認できた場合、`temperature` を送らない。対応している場合や対応一覧が取得できない場合は、従来どおり詳細抽出（主モデル・予備モデル）は `0.2`、名前の事前探索・名寄せ・最終補正は `0.1` を指定する。
- 人物・用語の履歴や名前事前発見の話数が不正、または現在の runtime batch 外の場合は、項目を黙って捨てず job failure とする。structured output を保証しない provider でも、誤った話数を保存してネタバレ境界を壊さないことを優先する。
- 予備モデル未設定時は、provider が応答した JSON のdecode、正規化、話数境界検証に失敗した場合や、空応答・`finish_reason` による切断の場合は、元の指示に再生成のヒントを添えて最大2回再試行する（初回を含めて最大3回）。各回の token usage を合算し、すべて不正ならエラーにする。通信・rate limit 等の retry は provider 共通層で別に扱う。
- OpenRouter の通信・rate limit・client timeout は provider 共通層で最大3attemptまで再試行する。既定client timeoutは1attemptあたり120秒で、環境変数による上書きを含めると最悪所要時間は概ね3attempt分と待機時間になる。親jobのcancel / deadlineは再試行しない。
- HTTP 200受信後のresponse body読み取り失敗も、親jobが継続中なら一時的なtransport failureとして再試行する。provider側では生成・課金が完了している可能性があり、失敗attemptのusageをresponseから取得できない場合はusage履歴と実支出が一致しない。この重複課金リスクより、長時間jobを一時切断から完走・再開可能にすることを優先する。
- 生成した範囲の話 ID は既存の `episode_etags` に目次順で保持する。処理済み範囲に挿入・削除・並べ替えがあった場合も、保存時と現在の目次が先頭から一致している範囲の人物・用語は表示する。再抽出時は、目次順か本文の識別値が最初に変わった話から、指定された話までを再処理する。末尾の削除だけなら、最後に残った話を対象にすることで、残った話を AI provider に再送せずに削除分の結果だけを取り除く。処理済み境界より後ろの追加は妨げない。並びの記録がない旧データは、保存済み境界までが話 ID の昇順の場合に限り従来の形式として扱う。
- 作品ごとの SQLite トランザクションで、人物イベント・人物プロフィール・用語履歴・処理済み境界を一緒に確定する。commit 後だけ checkpoint を削除する。
- 旧 `character_events`・`character_profiles`・`term_profiles` の YAML が残る作品では、新規生成・再開を拒否する。旧ファイルは読み込まず、自動変換・自動削除・本文の自動再送もしない。必要ならバックアップし、進行中のジョブを取り消してから作品ガイドで「生成データをクリア」、その後に利用者が再生成する。クリアは作品の抽出ジョブ履歴とチェックポイントも削除する。
- 旧版は新しい SQLite を読み取れない。旧版へ戻すには切り替え前のバックアップを対応する旧版と組み合わせる。取得済み本文・読書設定・メモ・AI利用履歴は抽出データのクリア対象外。
- 成功した並列batchのcheckpoint保存に失敗した場合は、課金済みdeltaをメモリ上だけで続行せずjobを停止する。checkpointへ永続化されていないbatchを完了扱いにして再開保証を壊すことを避け、再実行時の重複requestがあり得る状態を明示的なfailureとして残す。
- retry / reprocess は置換境界以降の人物・用語履歴を目次順で削除してから再適用する。 保存の失敗では人物と用語を一緒にロールバックする。

保存先:

- `state/extraction_results/<novelId>.sqlite`
- `state/extraction_jobs/*.yaml`
- `state/extraction_jobs/index/*.yaml`
- `state/extraction_jobs/checkpoints/*.json`。並列抽出の新規完了分は1ファイルに1バッチを保存する。新しい viewer-api は従来の単一ファイルとバッチ単位ファイルを合わせて読み、どちらも同じ生成 fingerprint を要求する。

SQLite の人物イベントと用語履歴は生成正本、人物プロフィールは派生データとする。作品ごとの DB で、人物 ID・初登場話、名前・履歴・登場情報、名寄せ、用語表記・読み・カテゴリ・説明の履歴、抽出時の目次順・本文 ETag をそれぞれ SQL 列として保存する。説明文は TEXT とし、検索用の正規化名に索引を付ける。正規化規則を変更する場合は、既存の検索キーも再計算する SQLite スキーマ移行を同時に行う。保存用の列は API やチェックポイントの JSON 形式とは独立する。人物・用語一覧はカテゴリとページを選び、表示する項目だけ履歴から詳細を組み立てる。人物の重要度は、生成結果と同じトランザクションで保存したコンパクトな集計用インデックスから、表示境界までの言及と概要履歴を集計して計算する。境界時点で有効な名寄せのみを反映し、過去話やカテゴリ切り替えでも全人物の詳細履歴は再構築しない。話ごとの完成済み一覧や概要テキストの複製は保存しない。集計用インデックスがなかったり形式を読めなかったりする場合、または有効な名寄せ先が循環している場合は、保存済みの人物履歴から一覧を計算する。SQLite 自体の読み取りエラーはこのフォールバックで隠さない。選択検索は索引で候補を絞り、目次の一致範囲と表示話で名前の公開可否を再確認し、一致分だけ返す。

旧抽出 YAML は「生成データをクリア」するまで利用しない。作品ガイドと本文の選択検索はクリアと再生成を案内する。

旧 SQLite v1・v2 は v3 への移行対象外で、アプリからの削除にも対応しない。v2 から v3 への切り替えは、必要な作品だけを手動退避して再生成する運用を前提とする今回限りの例外であり、移行処理は追加しない。再生成には料金が発生し得る。現行形式に切り替える場合は、対象作品の実行中・待機中の抽出ジョブを取り消してから viewer-api を停止し、`state/extraction_results/<novelId>.sqlite` を手動でデータ領域外へ退避する（不要と確認できれば削除してよい）。再起動後、必要なら作品ガイドから「生成データをクリア」して残った抽出ジョブ・チェックポイントも片づけ、再生成する。現行 version、backup / restore、prune の横断方針は [状態スキーマ](state-schema-policy.md) を参照する。

malformed job file は対象作品を安全に特定できないため、一覧・新規queue・起動時recovery・作品削除でlogしてskipせずfail-closedにする。未知versionでもtyped headerから対象を識別できるjobは`incompatible`として表示し、対応buildまたは明示復旧まで自動resume / overwriteしない。同じ作品に`incompatible` jobが1件でもあれば、currentなqueued / running jobを含むbackground実行・起動時recoveryと、job IDが異なる新規enqueueを拒否し、将来buildへ切り替えた際の二重resume・provider課金を防ぐ。未知versionで作品IDを安全に特定できない場合は、background job実行・recovery・全作品の新規enqueueを停止する。

## 予備モデルによる再試行

「AI機能 > 設定 > 人物・用語抽出」の「予備モデル1」「予備モデル2」に、OpenRouter モデル ID（`提供元/モデル`）を指定して設定を保存する。空欄は個別に無効で、片方だけの指定もできる。主モデルと同じモデルは使わず、予備モデル同士が同じなら1回だけ送信する。有効な予備モデルがなければ従来の再試行を維持する。

設定は全プロファイルで共通で、既存の AI 設定 YAML の `extraction_strategy_models.fallback_model_id` と `fallback_model_2_id` に保存する。既存 YAML にキーがなければ未指定として扱う。設定 API の `extractionStrategyModels.fallbackModelId` と `fallbackModel2Id` は、それぞれ `null` で解除し、省略した場合は現在値を維持する。

- 初回は主モデルに1送信する。モデル出力の契約違反や1回目のリクエストタイムアウトで、主モデルの再試行と有効な予備モデルへの送信を並列で始める。各モデルの再試行は1送信で、初回分を含めてバッチあたり最大4件の生成リクエスト。主モデルの strict JSON Schema リクエストが対応パラメータ不足でルーティング拒否された場合は、モデル生成を伴わない送信が1件加わる。429 やその他の一時的な通信失敗では主モデルだけを直列で再試行し、認証・課金エラーやジョブ取消では予備モデルに送らない。
- 全モデルで最初は strict JSON Schema を要求する。主モデルの strict JSON Schema リクエストを OpenRouter が対応パラメータ不足でルーティング拒否した場合は、従来どおり主モデルだけ JSON mode に切り替える。切り替え後もアプリの出力検証は同じで、予備モデルは JSON mode に切り替えないため、strict JSON Schema に対応する接続先が必要。予備モデルは主モデルと同じ OpenRouter API key を使うが、provider 順序・推論設定は引き継がない。予備モデルのコンテキストに収まらないバッチは再送しない。名前の事前探索、名寄せ、最終補正には予備モデルによる並行再試行を適用しない。
- 先に既存の出力契約と話数境界の検証を通った結果だけを採用し、残りのリクエストをキャンセルする。成功済みバッチの保存方法は変わらない。予備モデルの追加・変更・解除は再試行の方針だけを変更する。バッチの入力や検証契約は変わらないため、成功済みの checkpoint を引き継ぎ、未完了バッチに新しい予備モデル設定を適用する。主モデル・プロンプト・入力等が変わった場合の再開制限は維持する。
- 並行再試行する場合、同じ本文や抽出候補が別の外部 provider にも送信される。1 worker あたりの送信が一時的に最大3本になり、キャンセルした側も課金され得る。

### 試行記録

有効な予備モデルがある詳細抽出では、初回成功も含め、実行した試行を run 終了時に既存の AI 利用履歴に保存する。「生成データをクリア」でジョブや生成結果を消しても、この履歴は残る。作品そのものをファイルごと削除した場合は、従来どおり作品に紐づく利用履歴も削除する。

「AI機能 > 利用状況」の対象 run で「JSON」をダウンロードできる。`snapshot.extractionAttempts` は本文、モデル出力、provider の生エラーを含まず、request 番号・バッチ番号・要求モデル ID・結果・所要時間・費用が報告されたかを記録する。同じ request 番号の `requests` から試行の役割、初回 request への参照、取得できたトークン数と費用を読める。費用が報告されなかった試行は、費用ゼロと区別する。採用は「先に検証を通り採用された」という意味で、キャンセル側が待てば成功したかは分からない。記録追加前の run にさかのぼって補完はしない。

## job制御と復旧

- 状態は `queued`、`running`、`pausing`、`paused`、`interrupted`、`canceled`、`completed`、`failed`、`incompatible` を区別する。
- 抽出キューは作品をまたいで1件ずつ処理する。ジョブ一覧では `queued` に対して、別の抽出ジョブが実行中・停止処理中なら「別の生成の完了待ち」、該当ジョブがなければ「生成の開始待ち」、互換性のない履歴で実行がブロックされていれば「生成履歴の復旧待ち」と表示する。待機理由は一覧取得時の状態から導き、保存データや別作品の情報は変更・公開しない。
- 実行中は `progressStage` で本文読み込み、バッチの準備・開始待ち、再開用データの保存、抽出結果の集約、名寄せ、人物の統合・補正、用語の統合、人物・用語一覧の保存など、方式と処理内容に応じた段階を表示する。表示上の段階が変わっても、一覧を公開する保存境界は従来どおり。
- 総数が分かる段階では、任意の `stageProgress`（`completed` / `total`）を表示する。本文読み込みは今回の対象話、まとまりの準備は本文チャンク（本文を分割した単位）、人物候補の探索はバッチを数える。モデル情報を確認している間は段階名だけを表示し、チャンクの件数は振り分けを開始してから表示する。本文読み込みとチャンク振り分けの進捗は開始・完了時と処理中おおむね1秒間隔で更新する。既存の全体進捗率や抽出バッチ数、再開位置とは独立した表示用の値で、旧 job との互換性のため省略できる。
- 並列方式の名寄せでは、一括判定の準備と AI 応答待ち、名前による候補のグループ分け、グループ別の処理を区別して表示する。グループ別の件数は、比較対象が2人以上いる元グループを数える。内部で再分割・再試行しても総数は増やさず、元グループの処理が終わった時点で加算する。制限により比較を見送ったグループも処理済みに含める。AI の一括応答中は途中件数を取得できないため件数を表示しない。名寄せの実行順序やリクエスト数は変えない。
- 「AI処理の履歴」の実行中・停止処理中・完了・失敗ジョブでは「所要時間の内訳」を開ける。実行中は最後に進捗を保存した時点までの途中経過を表示する。準備、本文読み込み、まとまり準備、人物候補の探索、人物・用語の抽出、統合・補正、保存・後処理のうち、記録がある工程を表示する。並列 worker の個別時間を足さず、各工程の実時間を集計する。対象ロック待ちは合計と別に表示し、キュー待ちと一時停止中は計測しない。
- 本文画面の作品ガイドを開くと、人物・用語一覧とは別に、その作品の抽出ジョブを取得する。第1話の開始前など一覧の表示対象がない場合や、一覧取得に失敗した場合も、ジョブ状態を取得できれば進捗を表示する。
- 一覧は開いたタブだけを読み込み、取得が終わるまでは「一覧を読み込み中」と表示する。人物・用語ごとに同じ作品・目次順・表示境界の直近の取得結果を再利用する。実行中も抽出ジョブの状態を別に確認し、生成結果の反映があったときは開いている一覧を更新する。同じ境界の取得済み一覧があれば更新中も表示し続ける。
- 人物一覧の初期表示はメインキャラ、用語一覧は全カテゴリとする。地図タブから「用語タブを開く」で移動した場合だけ、用語一覧を「場所」で絞り込む。地図生成で使う用語のカテゴリには影響しない。どちらも API から1ページ50件を取得する。人物の重要度は表示境界内の全員を基準に計算し、カテゴリを絞ってからページを確定する。名寄せに関係する人物の履歴は集計にも必要になるが、通常の人物・用語の詳細は表示ページについてのみ組み立てる。
- 工程別の時間は表示用の任意フィールド `stage_durations_ms`（API では `stageDurationsMs`）に保存し、再開後は保存済みの計測値に加算する。強制終了などでまだ保存されていない区間や、対応前のジョブの所要時間は推定しない。抽出結果・チェックポイントや外部送信の内容には影響しない。
- 所要時間の内訳には、目次上の対象話数（どの話までか）、直近の実行で本文を読み込んだ話数、抽出バッチの完了数と総数を、記録がある場合に表示する。本文読み込み話数は最後に記録した進捗であり、AI に送った話数や再開前の実行との合算ではない。対象話数と本文読み込み話数は任意フィールド `target_episode_number` / `loaded_episode_count`（API では `targetEpisodeNumber` / `loadedEpisodeCount`）として保存する。
- `pause` は queued job を直ちに `paused` にする。running job は `pausing` を永続化してから実行contextをcancelし、worker停止後に `paused` へ確定する。
- pause時は実行中provider requestもcontext経由で停止する。完了済みの安全なcheckpointは保持し、resume時は同じjobを`queued`へ戻してcheckpointから再開する。
- `cancel` は再開可能なjobを`canceled`へ確定してから実行contextをcancelする。以後は自動実行せず、resumeも受け付けない。
- viewer-api起動時に残っている`running` / `pausing`は自動再実行せず`interrupted`へ確定し、利用者の明示resumeを待つ。
- processorはcontext cancellation時にjobを`failed`へ上書きしない。pause/cancel APIが先に永続化した状態を正本とする。
- serialはbatch完了checkpointから再開する。`parallel_identity` は成功した runtime batch の正規化済み delta を直ちにcheckpointへ保存し、同じgeneration fingerprintでの再開時は保存済みbatchをproviderへ再送せず、batch index順に決定的にreduceする。未commitの並列結果は人物event/profile、term historyへ公開せず、SQLite の commit 後だけ公開する。`discovery_parallel_correction` は現時点では生成単位で再実行する。
- `parallel_identity` は1 batchが再試行上限または恒久errorで失敗しても共有contextをcancelせず、他batchを継続して成功分をcheckpointへ保存する。認証・課金・model設定など複数batchに共通する恒久errorでも残りのbatchが走り切る場合があるが、再開costを抑えるfail-nonfastを優先する。親jobのcancel / deadlineは全体を停止する。
- 旧 viewer-api はバッチ単位の checkpoint を再開に使えない。未完了ジョブがある状態で旧版へ戻すと再送・再課金され得るため、並列ジョブを現行版で完了させてから戻すか、一時 state を退避して旧版では再開しない。
- jobの人物・用語件数は、completedなら「反映済」、checkpoint再開対象のserial / `parallel_identity` がfailed / paused / interruptedなら「再開用保存済」、実行中なら「一時集計」と表示する。checkpoint再開対象外のstrategyやcanceled / incompatibleは「未反映」とし、canonical stateへの反映と混同しない。
- 話 ID の数値順と掲載順が一致しない場合、チェックポイントの fingerprint に対象範囲の目次順を含める。並びが異なるチェックポイントは再利用せず、その実行ではproviderへ再送しない。
- providerへ送信済みでusageを取得できたrequestは中断時もusage runへ記録する。送信前にcontext cancellationで開始されなかったrequestは記録しない。

### 名寄せ・最終補正のログ

実行中の名寄せ・最終補正を追うには、viewer-api の起動時に `VIEWER_EXTRACTION_TIMING_LOG=1` を指定する。サーバーログには段階開始、各モデル試行の直前、リクエストの終了、上限の種類ごとの初回到達、段階終了時の集計が出る。集計には対象候補数、論理リクエスト数、抽出側の出力再試行数、上限に達した回数、比較・補正を見送った件数、トークン数と所要時間を含む。通信層の再送は試行数に含めない。ログには本文・プロンプト・人物名を含めない。

本番用 Compose では既存のプロジェクト名で viewer-api に設定を反映し、別の端末からログを追尾できる。ローカル開発では `VIEWER_EXTRACTION_TIMING_LOG=1 bun run dev:api-go` を起動した端末にログが出る。

```bash
VIEWER_EXTRACTION_TIMING_LOG=1 docker compose -p narou-viewer -f docker-compose.prod.yml up -d --build viewer-api
docker compose -p narou-viewer -f docker-compose.prod.yml logs -f --tail=50 viewer-api
```

長編の一覧読み込みを測る方法は [テスト方針](testing/testing-strategy.md#長編の人物用語一覧の計測) を参照する。

## API

- `GET /api/library/novels/{novelId}/characters?upToEpisodeIndex=...&category=main&page=1`
- `GET /api/library/novels/{novelId}/terms?upToEpisodeIndex=...&category=all&page=1`
  - `page` は1始まり、省略時は1。最終ページより先を指定した場合は最終ページを返す。カテゴリの省略時は両方とも全件を対象にするが、応答は1ページだけ返す。
  - `page.totalCount` は表示境界内かつ生成済みの総件数、`filteredCount` はカテゴリを適用した件数、`offset` は0始まりの開始位置、`limit` はページサイズ（50）。人物のカテゴリは `main`、`regular`、`semi-regular`、`all`。用語は用語カテゴリまたは `all`。
  - 旧クライアント向けの全件応答は提供しない。抽出・再抽出は別の保存履歴読み取り経路を使う。
- `POST /api/library/novels/{novelId}/selection-lookup` は `text`（1〜100文字）と `upToEpisodeIndex` を受け取り、完全一致する `characters` と `terms` を返す。DB を更新せず、選択語を外部 AI provider に送らない。選択語を URL に含めない。
- `GET/POST /api/library/novels/{novelId}/extraction-jobs`
- `PATCH /api/library/novels/{novelId}/extraction-jobs/{jobId}` (`action`: `pause` / `resume` / `cancel`)
- `DELETE /api/library/novels/{novelId}/extraction`
- `/api/ai-generation/playground/extraction` と stream final event は `characters` と `terms` を返す。

## 旧名称からのカットオーバー

- settings は `extraction_strategy_models` のみを読み書きする。旧 `character_summary_strategy_models` は読み取らない。
- 環境変数は `EXTRACTION_*` / `VIEWER_EXTRACTION_TIMING_LOG` のみを使用する。旧 `CHARACTER_SUMMARY_*` / `VIEWER_CHARACTER_SUMMARY_TIMING_LOG` を使用している `.env.local` は利用者側で更新する。
- PR #1 を含む版で旧 job state の移行を済ませた前提とし、現行 runtime は新形式への変換や fallback を行わない。
- 起動時に旧 `state/character_jobs` と移行時の退避先 `state/extraction_jobs/legacy_conflicts` の一括削除を best-effort で試みる。権限不整合などで削除できない場合は warning を記録して起動を継続し、現行 `state/extraction_jobs/index` を初期化できない場合だけ起動エラーとする。保持が必要な場合は新しい版を起動する前に退避する。
- job state の clear/reset は旧 `state/character_jobs` を参照せず、`state/extraction_jobs` 以下だけを対象とする。作品単位の抽出 state clear は現行の人物・用語 state も削除する。旧 character-only state との不整合がある場合は、抽出 state をクリアして人物・用語を再生成する。
- usage 履歴は `feature` 値だけでは除外せず汎用的に読み取る。旧 `character-summary` 行もその値を理由には除外しないが、旧 schema や metadata 形式の互換は保証しない。不要な履歴を初期化する場合も、`state/ai_usage.sqlite` は再生成不能な監査・利用履歴として先に退避する。
