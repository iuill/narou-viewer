# 既存画面の移行

[UI デザインガイドラインに戻る](../ui-design-guidelines.md)

## 実装と移行

- テーマはルート要素の `data-theme` で切り替えます。本文画面の設定をトップにも適用し、テーマの選択場所は従来どおり読書設定です。
- 初回描画には保存済みのブラウザ内キャッシュ（`narou-viewer.theme.v1`）を使い、取得できたサーバー設定で最終的に揃えます。キャッシュがない場合はクラシックで始めます。ブラウザの `theme-color` はテーマに合わせ、PWA manifest の起動色は従来どおりです。
- 操作、入力欄、状態通知の共通スタイルは [`common-controls.css`](../../apps/viewer-web/src/styles/common-controls.css) を参照してください。通常の実行ボタンは `btn` を基本にし、必要な種類を追加します。アイコン専用、タブ、選択部品にはそれぞれのクラスを使います。親のセレクターだけで強弱を指定しません。
- [共通 CSS](../../apps/viewer-web/src/styles/ui.css) と [StatusTag・タブ操作](../../apps/viewer-web/src/shared/ui.tsx) を使います。以下は移行先です。配置やテスト用の旧クラスは併用できます。既存のモーダルの開閉や確認処理、外部のエラー文と対応する「生成データをクリア」は既存仕様を維持します。

| 既存のクラス | 移行先 |
| --- | --- |
| `summary-action-button`、`library-add-button`、`library-export-button`、`toc-back-button`、`queue-detail-button`、`reader-settings-reset`、`download-cancel-button` | `btn` と役割に合う種類 |
| `queue-task-action-button`、`queue-task-cancel-button`、`reader-character-actions` 内のボタン | `btn`、`btn--danger` |
| `summary-link-button`、ボタンに付けた `reader-panel-link` | 操作なら `btn--quiet`、移動ならリンク |
| `reader-panel-close`、`reader-next-episode-confirm-close`、`reader-settings-step-button` | `icon-btn` |
| `toc-section-tabs`、`reader-extraction-tabs`、`ai-workspace-tabs` | `tabs` |
| `ai-job-filter` | `filter-chip` |
| 設定内の `mode-toggle` | `segmented` |
| `queue-task-badge`、`status-badge`、`queue-chip`、`library-card-chip`、`reader-panel-chip` | `tag`（属性または状態） |
| `queue-inline-progress-bar`、`library-queue-progress-bar` | `progress` |
| `status-popover`、`queue-popover`、`library-management-popover`、`library-download-composer--popover`、`reader-overflow-panel` | 共通の面 `overlay` とメニューまたはポップオーバーの派生 |
| `epub-dialog`、`cover-refresh-dialog`、`memo-dialog`、`publication-cover-dialog`、`storage-usage-popover`、`client-update-required`、`reader-next-episode-confirm`、`reader-sync-conflict` | 共通の面 `overlay` とダイアログの派生 |

- 既存の部品を触るときは、その変更範囲から重複した指定を共通化します。本文の組版、画像ビューア内の表示、操作に必要な端末別寸法まで一律に置き換える必要はありません。
