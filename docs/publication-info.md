# 書籍情報とカバー画像表示

## 目的

各小説について、書籍版・コミック版などの書籍情報とカバー画像を viewer から確認できるようにする。

ISBN13 を手動登録すると、NDL サーチで書誌を確認し、Open Library に ISBN を送って表紙を取得する。Google Books は任意の補完先とする。

現実の書籍化は小説版 / コミック版がそれぞれ 1 系統とは限らない。部ごとの分冊シリーズ、出版社違い、コミカライズ担当変更による再始動、同一作品の新装版などがあり得る。そのため保存モデルは `novel` / `comic` の種別ごとに複数 entry を持てる形にし、ライブラリ一覧で使う代表カバーも entry 単位で選べるようにする。

## ライブラリの表示タイトル

作品詳細の「作品情報」タブで「作品管理」を開き、「表示タイトルを編集」を選ぶ。書籍や ISBN がなくても一覧と詳細の表示タイトルを指定できる。空欄で保存すると取得元のタイトルに戻る。取得元を更新しても表示タイトルは維持する。検索は両方が対象。保存容量の表示にも表示タイトルを使い、作品の削除確認には原題を併記する。表示タイトルは定型・AI 表紙のタイトル初期値として書誌名より優先する。保存済み画像は変更しない。

`PUT /api/library/novels/{novelId}/publications/display-title` は `{"displayTitle":"表示タイトル"}`（空文字を含む500文字以内の1行）を受け取り、更新後の書籍情報を返す。一覧と書籍情報の `displayTitle` は未設定時に省略する。元の `title` は維持する。書籍情報の YAML v1 に作品単位の任意項目 `display_title` として保存する。

## Provider 方針

- Primary: NDL サーチ
  - 現行実装では ISBN lookup を行う。
  - 将来の自動探索では、タイトル検索、ISBN 候補抽出、書誌正本寄りの candidate source とする。
  - 自動確定の主 evidence は NDL 由来に寄せる。
- 表紙の第一候補は [Open Library Covers API](https://openlibrary.org/dev/docs/api/covers)。キーは不要。ISBN ごとに M サイズを取得し、書籍情報から Open Library にリンクする。
- Google Books API は既定無効。従来のキーだけでは接続しない。`PUBLICATION_PROVIDER_GOOGLE_BOOKS_ENABLED=1` で有効にすると既存の Google 表紙を表示し、ISBN 登録時に Open Library で表紙を取得できなかった場合だけ次の処理を行う。
  - ISBN lookup から表紙画像と補助書誌を補完する。
  - Google Books API key は Web UI の AI 設定に保存した shared provider key を優先し、`GOOGLE_BOOKS_API_KEY` を環境変数 fallback として使う。
  - NDL 候補が出ない場合だけ title search fallback を検討する。
  - Google Books 由来の情報を UI に出す場合は、source 表示、Google Books へのリンク、attribution を表示する。
- Avoid: 楽天ブックス API / openBD
  - 現行実装では採用しない。

## 実装範囲

- `data/state/publications.yaml` に作品ごとの `entries` と `display_cover_entry_id` を保存する。
- `kind` は `novel` と `comic` の 2 種類に限定する。ただし同じ `kind` の entry は複数持てる。
- 作品詳細の「書籍情報」では、小説版 / コミック版ごとに複数カードを表示する。
- ISBN13 を手動登録すると、サーバー側で NDL サーチ OpenSearch の ISBN lookup を行い、取得できた title / creator / publisher / issued / detail link を書誌情報として保存する。
- Google Books による補完時は `q=isbn:<isbn13>` lookup を行い、imageLinks と Google Books link、NDL で不足した補助書誌を保存する。
- 各提供元の一時障害で手動 ISBN 登録自体を失敗させない。外部補完失敗は entry の warning として保存し、取得できた provider metadata だけを表示する。
- NDL の ISBN lookup では、返却 item の ISBN identifier が入力 ISBN と一致する場合だけ NDL 書誌として採用する。
- YAML には画像 URL のみ保存する。Google Books の画像は従来どおり直接参照する。
- `PUBLICATION_PROVIDER_NDL_ENABLED=0` の場合は NDL lookup を行わない。
- Web UI 保存値と `GOOGLE_BOOKS_API_KEY` の両方が未設定の場合は Google Books へ通信せず、Google Books 補完は warning として扱う。
- Google Books API key 未設定かつ Google Books provider 有効時は `/api/system/status` でも warning を返し、トップ画面の「管理」→「動作状況」に警告を表示する。
- `PUBLICATION_PROVIDER_OPEN_LIBRARY_ENABLED=0` で Open Library の取得・表示・一括更新を無効にできる。無効な提供元の既存画像 URL は YAML に残し、API の表示用 URL から除外する。
- `NDL_SEARCH_API_BASE_URL` と `GOOGLE_BOOKS_API_BASE_URL` はテストや検証で endpoint を差し替える場合だけ使う。
- 書籍情報内の表紙を押すと、同じ画像を画面に収まる大きさで表示する。右上の「×」、外側のクリック・タップ、Esc で戻る。
- UI では、NDLサーチ API を用いた metadata であることを明記し、Google Books 由来の表紙・書誌情報には Google Books へのリンク付き attribution を表示する。
- ライブラリ一覧では Google Books attribution は一覧単位にまとめ、Google Books 由来の各カバーには出典リンク一覧から個別の Google Books link を持たせる。
- ライブラリ一覧に表示するカバーは、ユーザーが `displayCoverEntryId` として選択できる。未選択時は表紙ありの entry から小説版、コミック版の順に deterministic fallback する。
- 同じページに表紙のある作品とない作品が混在するときは、表紙のない作品に本のアイコンを表示してタイトルの位置を揃える。どの作品にも表紙がないページでは表紙欄を省く。
- 画面幅が 1000px を超える場合は作品名、1000px 以下の場合は作品の右側にある「目次」を選んで作品詳細を開く。「作品情報」タブであらすじの下にある「書籍情報」の行を押すと、その場で書籍情報を開閉できる。
- ISBN 追加後も「書籍情報」を開いたまま、追加されたカードの表紙欄を表示し、ライブラリ一覧の代表カバーはバックグラウンドで更新する。

## 手動表紙と表紙の作成

- 「書籍情報」から既存の書籍の「表紙を手動登録」を選ぶ。ISBN なしで「小説版の表紙だけ追加」「コミック版の表紙だけ追加」も選べる。画像を確認して「表紙を保存」すると、手動表紙が自動取得の表紙に優先する。一覧での固定は既存の一覧表紙ボタンを使う。処理中を除き、ダイアログ外のクリック・タップ、Esc、キャンセルで未保存の内容を破棄する。
- ファイル選択、貼り付けボタン、端末の貼り付け操作に対応する。クリップボードの読み取りにはブラウザの許可や HTTPS が必要な場合がある。利用権限のある JPEG・PNG・WebP・GIF が対象。8 MiB、1,600万画素、各辺16,384pxまで。アニメーションは先頭の画像のみ使う。
- 「定型で作成」はタイトルと著者名を使い端末で描画する。背景画（夕暮れの山・霧の森・夕映えの街・帆船と海・光のしずく・月夜の海・星の軌道・森の遺跡・雲上の城・古い図書館）と文字の配置（上下に分ける・左揃え・中央の帯・縦書き）を独立して選べる。背景はすべて640×960。「少ない色の背景」の5種類は Canvas 描画、それ以外は同梱の生成画像で、外部 AI への送信はない。選択のたびにプレビューを更新し、保存時は完成画像だけを送る。ファイル選択をキャンセルしても登録画面とプレビューは維持する。
- 定型・AI 作成後の「文字を調整」では、表紙用タイトルを改行付きで編集できる。タイトルの文字サイズと、タイトル・作者名それぞれの上下位置をプレビューで確認し、「適用」してから「表紙を保存」で確定する。変更は作品名や書誌に反映せず、編集した文字は AI に送らない。
- 「AIで作成」は挿絵と同じ AI 設定を使う。API キー、テキストモデル、画像生成モデルの設定が必要。「説明を送信して背景を生成」で入力した説明と構図の指定を OpenRouter に送信する。本文・抜粋・要約を入力すればその内容も送信される。「冒頭の最大5話から題材を選ぶ」（初期オフ）で生成すると、目次の先頭最大5話のうち取得できた本文（未読を含む。各4,000文字を超える場合は先頭・末尾各2,000文字）を OpenRouter の文章モデルに送り、情景案を画像モデルに送る。画風・配色などの追加指定は任意で、入力した場合は文章モデルと画像モデルの両方に送る。画像モデルには情景案より追加指定を優先するよう伝える。通常の背景説明と追加指定は登録画面を開いている間だけ別々に保持する。本文がなければ送信しない。両モデルの呼び出しをそれぞれ利用統計に記録する。どちらの生成方法でも、上部35%に余白を取り、顔や主題を中央から下に置くよう画像モデルに指定する。生成後は定型作成と同じ4種類の文字配置を選べる。配置の変更は端末内で生成済みの背景にタイトルと著者名を合成し直すため、追加の AI 呼び出しはない。保存するのは合成後の画像だけで、保存後に開き直した表紙の文字配置は変更できない。保存しない場合や通信を中断した場合も課金の可能性がある。自動再試行は行わず、利用統計の機能名は「AI表紙」とする。
- AI 表紙の生成は全体で最大170秒、冒頭から情景案を作る処理はそのうち最大45秒。期限切れでも外部サービスの料金が発生する場合がある。
- JPEG は EXIF の向きに合わせて回転・反転し、GIF は先頭フレームを元の表示領域に配置する。保存時に元の比率を保ち、詳細用（最大768×1152px）と一覧用（最大192×288px）の JPEG を作る。原本は保存しない。手動表紙は一括更新から除外する。「手動表紙を編集」から変更・削除でき、削除すると元の提供元の表紙に戻る。ISBN なしで表紙だけ追加した項目は削除する。
- スキーマ v1 の任意項目 `manual_cover_id` は作品・書籍・画像内容から作る識別子。未設定の既存データも読める。`data/state/publication_covers/{id}.jpg` と `{id}.thumb.jpg` を先に書き、YAML を原子的に更新してから参照が外れた画像を削除する。異常終了時は未参照画像が残る場合がある。バックアップ・復元時はこのディレクトリと YAML を一緒に扱う。

## 一括更新とキャッシュ

- トップ画面の「管理」を押し、「ライブラリ管理」タブ（狭い画面では「管理」）で「表紙を一括更新」を開く。対象数を確認し、「更新を開始」を押す。非表示と手動表紙を除く登録済み ISBN を重複なく順に Open Library に送る。表紙未登録の書籍も含む。Google Books と NDL には問い合わせない。
- 取得できた場合だけ同じ ISBN の有効な書籍の表紙と出典・確認日時を更新する。書誌と一覧の選択は維持する。未収録や失敗時は元のデータを保持する。途中停止しても更新済みの分は残る。処理中は画面を開いておく。
- 既存の Google 表紙は自動移行しない。Google Books 無効時は未移行分が表示されず、該当する書籍情報に一括更新への案内（警告コード `google_books_cover_disabled`）を表示する。更新に成功すると元の表紙 URL は置き換わる。
- 個人用サーバー向け。登録時・表示時・一括更新時で同じメモリキャッシュを使い、有効期限内は再利用する。public の応答は max-age（未指定時は Expires）と Date・Age を考慮して最長3時間保持する。404 は最長10分で、Cache-Control・Expires・Vary・Age のない404もサーバー内で10分保持する。上限128件、1画像256 KiB。再起動時に消える。ブラウザには残り時間以内の private キャッシュを指定する。
- 一括更新は1件ずつ、開始間隔は最低3.5秒。全体でプロセスあたり5分90件までとし、超過時は取得失敗として扱う。複数インスタンスで同じ送信元 IP を共有する場合は [利用制限](https://openlibrary.org/dev/docs/api/covers) に注意する。

## データモデル

`publications.yaml` の owner、schema version、未知 version、prune、backup / restore の横断方針は [`state-schema-policy.md`](state-schema-policy.md) を参照する。この文書では書籍情報としての field の意味と UI / API 挙動を定める。

```yaml
novels:
  - novel_id: example
    display_cover_entry_id: novel-9784040000008
    entries:
      - id: novel-9784040000008
        kind: novel
        status: manual
        override: isbn
        isbn13: "9784040000008"
        title: 書籍版タイトル
        image_url: https://example.test/cover.jpg
      - id: comic-9784040000009
        kind: comic
        status: manual
        override: isbn
        isbn13: "9784040000009"
```

entry の `id` は API 操作用の安定 ID として扱う。未登録の小説版 / コミック版枠は保存データには持たず、UI の追加フォームとして表現する。登録時は `kind-isbn13` を起点に ID を生成し、同じ種別の entry を複数保存できる。

## API

```text
PUT /api/library/novels/{novelId}/publications/manual-cover?kind={kind}&entryId={entryId}
GET /api/library/novels/{novelId}/publications/manual-cover?id={id}&size=thumbnail
DELETE /api/library/novels/{novelId}/publications/manual-cover?entryId={entryId}
POST /api/library/novels/{novelId}/publications/cover-preview
GET /api/library/publication-covers
POST /api/library/publication-covers
GET /api/library/novels/{novelId}/publications/cover?isbn={isbn13}
GET /api/library/novels/{novelId}/publications
POST /api/library/novels/{novelId}/publications/entries
PUT /api/library/novels/{novelId}/publications/entries/{entryId}
PUT /api/library/novels/{novelId}/publications/display-cover
```

手動表紙の書籍にはレスポンスの任意項目 `isManualCover: true` を付ける。手動表紙同士の ISBN 統合は両方を保護するため HTTP 409 で拒否する。

`manual-cover` の PUT は画像バイナリを受け、entryId が空の場合は新規追加する。PUT・DELETE は更新後の書籍一覧を返す。GET は size 省略時に詳細用を返す。`cover-preview` は `{"prompt":"背景の説明"}`（1〜2,000文字）で AI 画像を1枚生成し、未保存の画像バイナリを返す。任意の `useOpening` が `true` の場合のみ冒頭の本文を使い、説明を省略できる。

`publication-covers` の GET は `{"isbns":[...]}`、POST は `{"isbn13":"..."}` を受けて `{"updated":件数}` を返す。0 は未収録。未登録は404、提供元無効時は409。表紙の GET は登録済みの有効な Open Library 表紙だけ JPEG で返す。一覧や詳細の画像 URL はこの同一オリジンの相対パスになる。

`POST entries` body:

```json
{
  "kind": "novel",
  "mode": "isbn",
  "isbn13": "9784040000008"
}
```

`PUT entries/{entryId}` body:

```json
{
  "kind": "novel",
  "mode": "isbn",
  "isbn13": "9784040000008"
}
```

解除または無効化:

```json
{
  "kind": "novel",
  "mode": "none"
}
```

```json
{
  "kind": "novel",
  "mode": "disabled"
}
```

非表示から再表示:

```json
{
  "kind": "novel",
  "mode": "visible"
}
```

一覧用カバー選択:

```json
{
  "entryId": "novel-9784040000008"
}
```

空文字を送ると明示選択を解除し、fallback に戻す。

## 将来拡張

- シリーズ単位の title / creator / publisher / source と、巻単位の ISBN / cover / provider metadata を分けて扱う。
- NDL サーチのタイトル検索を追加し、タイトル候補から ISBN を抽出する。
- ISBN13 を正本 key とした candidate merger / scorer を追加する。
- 自動確定閾値は、小説版よりコミック版を厳しめにする。
- Google Books title search fallback は既定無効にし、必要になったら `PUBLICATION_GOOGLE_BOOKS_TITLE_SEARCH_ENABLED=1` で有効化する。
- 候補 UI で Google Books title search 結果を出す場合は、NDL 候補と混ぜず provider ブロックを分け、Google attribution と Google Books link を表示する。
