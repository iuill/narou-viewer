import { useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useDialogBackdropDismiss } from "../../hooks/useDialogBackdropDismiss";
import type { NovelSummary } from "./types";

type Props = {
  novel: Pick<NovelSummary, "title" | "displayTitle">;
  onSave: (value: string) => Promise<boolean>;
  disabled: boolean;
};

export function DisplayTitleEditor({ novel, onSave, disabled }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [value, setValue] = useState("");
  const [error, setError] = useState(false);
  const backdrop = useDialogBackdropDismiss(() => { if (!disabled) dialog.current?.close(); });
  const normalized = value.trim();
  const reset = !normalized || normalized === novel.title;

  async function save() {
    if (disabled) return;
    setError(false);
    if (await onSave(reset ? "" : normalized)) dialog.current?.close();
    else setError(true);
  }

  return (
    <>
      <button type="button" className="icon-btn summary-action-button display-title-edit" aria-label="表示タイトルを編集" title="表示タイトルを編集" aria-haspopup="dialog" disabled={disabled} onClick={() => {
        setValue(novel.displayTitle || novel.title);
        setError(false);
        dialog.current?.showModal();
      }}>
        <svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
          <path d="m15 5 4 4M4 16 17 3a2 2 0 0 1 3 0l1 1a2 2 0 0 1 0 3L8 20l-5 1Z" />
        </svg>
      </button>
      {createPortal(
        <dialog className="overlay overlay--dialog cover-refresh-dialog" ref={dialog} aria-label="表示タイトルを編集" {...backdrop}
          onCancel={(event) => { if (disabled) event.preventDefault(); }}>
          <form className="cover-refresh-form" onSubmit={(event) => { event.preventDefault(); void save(); }}>
            <h2>表示タイトルを編集</h2>
            <p>元のタイトル　{novel.title}</p>
            <label className="cover-prompt-field">ライブラリの表示タイトル
              <textarea className="cover-prompt" rows={3} value={value} maxLength={500} disabled={disabled}
                onChange={(event) => setValue(event.target.value.replace(/[\r\n]+/g, " "))} />
            </label>
            <p>表紙作成にも使います。空欄で保存すると元のタイトルに戻ります。</p>
            {error ? <p role="alert">表示タイトルを保存できませんでした。</p> : null}
            <div className="cover-refresh-actions">
              <button className="btn" type="button" disabled={disabled} onClick={() => dialog.current?.close()}>キャンセル</button>
              <button className="btn btn--primary" type="submit" disabled={disabled}>{disabled ? "保存中…" : reset && novel.displayTitle ? "元に戻す" : "保存"}</button>
            </div>
          </form>
        </dialog>, document.body
      )}
    </>
  );
}
