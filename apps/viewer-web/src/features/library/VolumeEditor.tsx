import { Fragment, useRef, useState } from "react";
import { ApiResponseError } from "../../api/errors";
import { mutateJson, requestJson } from "../../api/http";
import type { Volume } from "./EpubImport";

const endpoint = "/api/library/epub-imports/volumes";

export function VolumeEditor({ workId, onSaved }: { workId: string; onSaved: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [volumes, setVolumes] = useState<Volume[]>([]);
  const [index, setIndex] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [warning, setWarning] = useState("");
  const [remove, setRemove] = useState(false);
  const volume = volumes[index];

  async function open() {
    setVolumes([]);
    setBusy(true);
    setError("");
    setWarning("");
    setRemove(false);
    setIndex(0);
    dialog.current?.showModal();
    try {
      const data = await requestJson<{ volumes: Volume[] }>(endpoint, {}, "巻を読み込めません。");
      const series = data.volumes.filter((v) => String(v.workId) === workId);
      if (!series.length) throw new Error("巻が見つかりません。目次を再度開いてください。");
      setVolumes(series);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  async function save(form: HTMLFormElement) {
    if (!volume || busy) return;
    const fields = new FormData(form);
    setBusy(true);
    setError("");
    try {
      await mutateJson(endpoint, {
        siteWorkId: volume.siteWorkId, volumeId: volume.id, revision: volume.revision,
        order: volumes.map((v) => v.id), position: remove ? index + 1 : Number(fields.get("position")),
        title: fields.get("title"), label: fields.get("label"), date: fields.get("date"),
        delete: remove, confirm: Boolean(warning)
      }, "巻を変更できません。");
      dialog.current?.close();
      onSaved();
    } catch (e) {
      setWarning("");
      if (e instanceof ApiResponseError && e.code === "EPUB_CONFIRM") setWarning(e.message);
      else setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <button className="btn btn--tonal" type="button" onClick={() => void open()}>巻を管理</button>
      <dialog ref={dialog} className="epub-dialog" aria-label="巻を管理" onCancel={(e) => { if (busy) e.preventDefault(); }}>
        <form className="epub-form" onSubmit={(e) => { e.preventDefault(); void save(e.currentTarget); }}
          onChange={() => { setWarning(""); setError(""); }}>
          <h2>巻を管理</h2>
          {volume && (
            <>
              <label>対象の巻
                <select disabled={busy} value={index} onChange={(e) => { setIndex(Number(e.target.value)); setRemove(false); }}>
                  {volumes.map((v, i) => <option key={v.id} value={i}>{i+1}. {v.label} {v.title}</option>)}
                </select>
              </label>
              {!remove && (
                <Fragment key={volume.id}>
                  <label>巻の題名<input name="title" required defaultValue={volume.title} /></label>
                  <label>巻番号・表示名<input name="label" defaultValue={volume.label} /></label>
                  <label>発売日<input name="date" type="date" defaultValue={volume.date} /></label>
                  <label>目次での位置
                    <select name="position" defaultValue={index + 1}>
                      {volumes.map((v, i) => <option key={v.id} value={i+1}>{i+1} 番目</option>)}
                    </select>
                  </label>
                  <p>改訂版への差し替えは「EPUB を取り込む」からファイルを選び、取り込み先と差し替える巻を指定してください。</p>
                </Fragment>
              )}
              {volumes.length > 1
                ? <button type="button" className="btn" disabled={busy} onClick={() => { setRemove(!remove); setWarning(""); setError(""); }}>
                    {remove ? "編集に戻る" : "この巻を削除…"}
                  </button>
                : <p>最後の一巻は作品ごと削除してください。</p>}
            </>
          )}
          <div className="epub-footer">
            {busy && <p role="status">処理中…</p>}
            {(warning || error) && <p role="alert">{warning || error}</p>}
            <div className="epub-actions">
              <button className="btn" type="button" disabled={busy} onClick={() => dialog.current?.close()}>閉じる</button>
              {volume && <button className="btn btn--primary" type="submit" disabled={busy}>
                {remove ? (warning ? "削除を確定" : "削除内容を確認") : (warning ? "変更を確定" : "変更を保存")}
              </button>}
            </div>
          </div>
        </form>
      </dialog>
    </>
  );
}
