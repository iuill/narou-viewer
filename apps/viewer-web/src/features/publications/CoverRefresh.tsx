import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { fetchCoverISBNs, refreshCover } from "./api";

export function CoverRefresh({ onUpdated }: { onUpdated?: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const stopped = useRef(false);
  const [isbns, setISBNs] = useState<string[]>([]);
  const [running, setRunning] = useState(false);
  const [message, setMessage] = useState("");
  const [finished, setFinished] = useState(false);

  useEffect(() => () => { stopped.current = true; }, []);

  async function open() {
    setFinished(false);
    setISBNs([]);
    setMessage("登録済みのISBNを確認中…");
    dialog.current?.showModal();
    try {
      const { isbns } = await fetchCoverISBNs();
      setISBNs(isbns);
      setMessage(isbns.length ? `対象のISBNは${isbns.length}件です。` : "対象のISBNはありません。");
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "対象を確認できませんでした。");
    }
  }

  async function run() {
    stopped.current = false;
    setRunning(true);
    let updated = 0;
    let missing = 0;
    let failed = 0;
    for (const isbn of isbns) {
      if (stopped.current) break;
      const start = Date.now();
      setMessage(`取得中　${updated + missing + failed + 1} / ${isbns.length} 件`);
      try {
        const result = await refreshCover(isbn);
        if (result.updated > 0) updated++;
        else missing++;
      } catch {
        failed++;
      }
      if (!stopped.current && updated + missing + failed < isbns.length) {
        await new Promise((resolve) => window.setTimeout(resolve, Math.max(0, 3500 - (Date.now() - start))));
      }
    }
    setMessage(`${stopped.current ? "中止" : "完了"}　更新 ${updated} 件・未収録 ${missing} 件・失敗 ${failed} 件`);
    setRunning(false);
    setFinished(true);
    if (updated) onUpdated?.();
  }

  function stop() {
    stopped.current = true;
    setMessage("処理中の1件が終わり次第、中止します。");
  }

  return (
    <>
      <button type="button" className="btn library-export-button" onClick={() => void open()}>表紙を一括更新</button>
      {typeof document !== "undefined" && createPortal(
        <dialog className="overlay overlay--dialog cover-refresh-dialog" ref={dialog} aria-labelledby="cover-refresh-title"
          onCancel={(event) => { if (running) { event.preventDefault(); stop(); } }}>
          <div className="cover-refresh-form">
            <h2 id="cover-refresh-title">表紙を一括更新</h2>
            <p>手動表紙と非表示の書籍を除き、登録済みのISBNを Open Library に順番に送信します。表紙が見つかった場合だけ差し替えます。</p>
            <p>書誌情報と一覧表紙の選択は変わりません。Google Books には接続しません。</p>
            <p role="status">{message}</p>
            <div className="cover-refresh-actions">
              {running ? <button type="button" className="btn btn--danger" onClick={stop}>中止</button> : (
                <>
                  <button type="button" className="btn" onClick={() => dialog.current?.close()}>閉じる</button>
                  {!finished && isbns.length > 0 ? <button type="button" className="btn btn--primary" onClick={() => void run()}>更新を開始</button> : null}
                </>
              )}
            </div>
          </div>
        </dialog>, document.body)}
    </>
  );
}
