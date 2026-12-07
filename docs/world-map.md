# ワールドマップ

## 地図用プロンプト

![作品ガイドの地図タブとネタバレ境界・地図生成の設定](assets/reader-world-map-desktop.png)

読書メニューまたは下部ボタンから「作品ガイド」を開き、「地図」タブを選ぶと、地名や位置関係の整理と、地図画像を作るためのプロンプト生成を開始できます。既定では前話までを対象にします。第1話で使う場合は「現在話を含む」を選択してください。この設定は同じ作品を開いている間、読書AIと作品ガイドの各タブで共有されます。用語抽出が指定範囲に達していない場合は、「用語タブを開く」で同じ作品ガイドの「用語」タブに切り替えるか、本文検索だけで生成するかを選びます。

実行すると、境界内の用語と、ツールで取得した本文の一部が、読書AIと同じ設定先の AI provider に送られます。本文検索と抜粋の取得は、合わせて最大20回です。地理情報の JSON を読み取れないか、境界が一致しない場合は、取得済みの検索結果と前の回答を使い、一度だけ回答の修正を依頼します。境界外の根拠や不明な参照を含む項目は取り除きます。地域と地名がどちらも残らなかった場合は、プロンプト生成へ進みません。モデルの知識により、境界外の情報が生成結果に混ざる可能性があります。地理情報とプロンプト生成の token 数と provider が返した料金を個別に記録します。

結果は目次上のネタバレ境界と一緒に保存されます。現在の境界より先の生成履歴を選んだ場合や、境界を確認できていない場合は、結果を開く前に確認が出ます。地名・地域の根拠は目次の先頭を第1話とした連番です。プロンプトは編集して新しい版に保存するか、外部の画像生成サービスにコピーできます。未保存のプロンプトがある場合は、タブの切り替えやパネルを閉じる前に破棄の確認が出ます。生成中に画面を閉じても処理は続きます。サーバー再起動で中断された生成は履歴に表示され、新たな生成は利用者の操作で開始します。

### 地図画像の生成と採用

AI 生成設定のプロファイルに OpenRouter Images API 対応のモデル ID を「画像生成モデル」として設定すると、「地図画像まで生成」が使えます。既定は4枚で、1回に1〜4枚、1セッションで最大40枚までです。生成前に、境界内の本文の一部と用語は設定済みの AI プロバイダーへ、画像生成に使う地図用プロンプトは OpenRouter へ送ることと、生成する枚数を確認できます。すべての配信先が画像単位の定額を公表している場合は画像料金の目安も表示します。地理情報とプロンプトのテキスト生成料金はこの目安に含みません。

![地図画像生成前に送信内容・送信先・目安料金を確認する表示](assets/reader-world-map-send-confirmation.png)

「画像生成モデル（任意）」には、たとえば次のモデル ID を指定できます。モデルごとの品質や解像度の追加パラメーターは送らず、OpenRouter の既定値で1回に1枚を生成します。複数枚を選ぶと1枚ずつリクエストします。

| モデル | モデル ID |
| --- | --- |
| [GPT Image 2.6 Sunburst](https://openrouter.ai/openai/gpt-image-2.6-sunburst) | `openai/gpt-image-2.6-sunburst` |
| [GPT Image 2.6 Flare](https://openrouter.ai/openai/gpt-image-2.6-flare) | `openai/gpt-image-2.6-flare` |
| [Nano Banana 2.1](https://openrouter.ai/google/gemini-nano-banana-2.1) | `google/gemini-nano-banana-2.1` |
| [MAI-Image-2.7](https://openrouter.ai/microsoft/mai-image-2.7) | `microsoft/mai-image-2.7` |

候補は1枚ずつ保存します。途中で失敗しても生成済みの候補を開けます。保存済みのプロンプトを使って、本文の再検索をせずに候補を追加生成できます。「生成を停止」は後続のリクエストを止めます。すでに送信した生成に料金がかかることがあります。停止前に OpenRouter から受け取った利用情報は台帳に残ります。再起動で中断された処理は再送しません。

候補の「メモに追加」から、新規メモか既存メモへの追記を選べます。境界の話数と生成時のモデル・日付をキャプションに記載し、地名一覧も任意で追加できます。採用した画像は作品メモの添付先にコピーされ、生成履歴を削除しても残ります。作品メモは読んでいる話に関わらず表示されます。

## ワールドマップの API

以下は `/api/library/novels/{novelId}/world-maps` からの相対パスです。話 ID は目次の数字文字列です。

| メソッド | パス | 内容 |
| --- | --- | --- |
| GET | `/preview` | `currentEpisodeIndex` と任意の `spoilerBoundaryEpisodeIndex` から境界、用語抽出状況、利用できるテキスト・画像モデルと画像料金の目安を確認 |
| POST | `/sessions` | 同じ境界指定、`stylePreset`、`mode` を送り 202 とセッションを受け取る。画像付きは `mode: "full"` と `candidateCount`、プロンプトのみは `mode: "prompt_only"`。本文検索だけで続ける場合は `searchOnly: true` |
| GET | `/sessions` | 作品の生成履歴 |
| GET | `/sessions/{sessionId}` | ステータス、地理情報、プロンプトの各版、画像候補 |
| PUT | `/sessions/{sessionId}/prompt` | `prompt` と `expectedVersion` を指定して新しい版を保存 |
| POST | `/sessions/{sessionId}/candidates` | `count` と `promptVersion` で候補を追加生成し、202 を受け取る |
| GET | `/sessions/{sessionId}/candidates/{candidateId}/image` | 保存済みの候補画像を取得 |
| POST | `/sessions/{sessionId}/candidates/{candidateId}/adopt` | 候補を新規メモに追加。既存メモへの追記は `memoId` と `expectedVersion`、地名一覧を含める場合は `includePlaces: true` を指定 |
| POST | `/sessions/{sessionId}/cancel` | 実行中の生成を停止 |
| DELETE | `/sessions/{sessionId}` | 停止中または完了済みのセッションと候補を削除 |

セッションの YAML と候補画像は `state/world_map_sessions/<novelId>/<sessionId>/` に保存します。YAML に地理情報、プロンプトの各版、候補の状態を保存し、画像ファイルは `candidates/` に置きます。作品削除時と、生成・編集・採用などの最終更新から30日を過ぎたときに、セッションと候補を削除します。画像生成の利用台帳にはリクエスト1枚につき1件を記録し、モデル・成功状態・token 数・返却された料金で確認できます。地図用プロンプトや画像本体を利用台帳には保存しません。
