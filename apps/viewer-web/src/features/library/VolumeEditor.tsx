import { useRef, useState } from "react";
import { ApiResponseError } from "../../api/errors";
import { mutateJson, requestJson } from "../../api/http";
import type { Volume } from "./EpubImport";

const endpoint = "/api/library/epub-imports/volumes";

export function VolumeEditor({ workId, onSaved }: { workId: string; onSaved: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [original, setOriginal] = useState<Volume[]>([]);
  const [volumes, setVolumes] = useState<Volume[]>([]);
  const [series, setSeries] = useState("");
  const [editing, setEditing] = useState(0);
  const [dragging, setDragging] = useState(0);
  const [target, setTarget] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [warning, setWarning] = useState("");
  const [remove, setRemove] = useState(false);
  const volume = volumes.find((v) => v.id === editing);
  const dirty = series !== original[0]?.series || volumes.some((v, i) => {
    const before = original[i];
    return v.id !== before.id || v.title !== before.title || v.date !== before.date || v.label !== before.label;
  });

  function resetNotice() {
    setWarning("");
    setError("");
  }

  async function open() {
    setVolumes([]);
    setBusy(true);
    resetNotice();
    setRemove(false);
    setEditing(0);
    setDragging(0);
    setTarget(0);
    dialog.current?.showModal();
    try {
      const data = await requestJson<{ volumes: Volume[] }>(endpoint, {}, "巻を読み込めません。");
      const rows = data.volumes.filter((v) => String(v.workId) === workId);
      if (!rows.length) throw new Error("巻が見つかりません。目次を再度開いてください。");
      setOriginal(rows);
      setVolumes(rows);
      setSeries(rows[0].series);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  function move(id: number, to: number) {
    const from = volumes.findIndex((v) => v.id === id);
    if (busy || from < 0 || from === to || to < 0 || to >= volumes.length) return;
    const next = [...volumes];
    next.splice(to, 0, ...next.splice(from, 1));
    setVolumes(next);
    resetNotice();
  }

  function update(id: number, fields: Partial<Volume>) {
    setVolumes(volumes.map((v) => v.id === id ? { ...v, ...fields } : v));
  }

  async function save() {
    if (!volumes.length || busy) return;
    const order = original.map((v) => v.id);
    const change = remove && volume
      ? { volumeId: volume.id, revision: volume.revision, delete: true }
      : { series, originalSeries: original[0].series, volumes: volumes.map(({ id, revision, title, label, date }) => ({ id, revision, title, label, date })) };
    setBusy(true);
    setError("");
    try {
      await mutateJson(endpoint, {
        siteWorkId: original[0].siteWorkId, order, ...change, confirm: Boolean(warning)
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
      <dialog ref={dialog} className="overlay overlay--dialog epub-dialog" aria-label="巻を管理" onCancel={(e) => { if (busy) e.preventDefault(); }}>
        <form className="epub-form" onSubmit={(e) => { e.preventDefault(); void save(); }} onChange={resetNotice}>
          <h2>巻を管理</h2>
          {remove && volume ? (
            <>
              <p>「{volume.label} {volume.title}」を削除します。</p>
              <button type="button" className="btn" disabled={busy} onClick={() => { setRemove(false); resetNotice(); }}>編集に戻る</button>
            </>
          ) : volumes.length > 0 && (
            <>
              <label>シリーズ名<input required disabled={busy} value={series} onChange={(e) => setSeries(e.target.value)} /></label>
              <p>巻名を押すと編集できます。左のつまみをドラッグするか、上下の矢印で並べ替えます。</p>
              <ol className="epub-volumes">
                {volumes.map((v, i) => (
                  <li key={v.id} data-target={target === v.id}
                    onDragStart={(e) => {
                      if (!(e.target instanceof HTMLElement) || !e.target.matches(".epub-grip")) return;
                      e.dataTransfer.effectAllowed = "move";
                      e.dataTransfer.setData("text/plain", String(v.id));
                      setDragging(v.id);
                    }}
                    onDragEnd={() => { setDragging(0); setTarget(0); }}
                    onDragOver={(e) => {
                      if (!dragging) return;
                      e.preventDefault();
                      setTarget(v.id);
                    }}
                    onDrop={(e) => {
                      e.preventDefault();
                      move(dragging, i);
                      setDragging(0);
                      setTarget(0);
                    }}>
                    <div className="epub-volume-row">
                      <span className="epub-grip" aria-hidden="true" draggable={!busy && volumes.length > 1}>⠿</span>
                      <button type="button" className="btn btn--tonal" disabled={busy} aria-expanded={editing === v.id}
                        onClick={() => setEditing(editing === v.id ? 0 : v.id)}>
                        <strong>{i + 1}. {v.label} {v.title}</strong>
                        <small>{v.sourceName || "ファイル名の記録なし"}</small>
                      </button>
                      <button type="button" className="icon-btn icon-btn--step" aria-label={`${v.title}を上へ`} disabled={busy || i === 0} onClick={() => move(v.id, i - 1)}>↑</button>
                      <button type="button" className="icon-btn icon-btn--step" aria-label={`${v.title}を下へ`} disabled={busy || i === volumes.length - 1} onClick={() => move(v.id, i + 1)}>↓</button>
                    </div>
                    {editing === v.id && (
                      <fieldset disabled={busy} className="epub-form">
                        <label>巻の題名<input required value={v.title} onChange={(e) => update(v.id, { title: e.target.value })} /></label>
                        <label>巻番号・表示名<input value={v.label} onChange={(e) => update(v.id, { label: e.target.value })} /></label>
                        <label>発売日<input type="date" value={v.date} onChange={(e) => update(v.id, { date: e.target.value })} /></label>
                        {volumes.length > 1
                          ? <button type="button" className="btn" disabled={dirty} onClick={() => { setRemove(true); resetNotice(); }}>この巻を削除…</button>
                          : <p>最後の一巻は作品ごと削除してください。</p>}
                        {dirty && volumes.length > 1 && <p>削除の前に変更を保存してください。</p>}
                      </fieldset>
                    )}
                  </li>
                ))}
              </ol>
              <p>改訂版への差し替えは「EPUB を取り込む」から行えます。</p>
            </>
          )}
          <div className="epub-footer">
            {busy && <p role="status">処理中…</p>}
            {(warning || error) && <p role="alert">{warning || error}</p>}
            <div className="epub-actions">
              <button className="btn" type="button" disabled={busy} onClick={() => dialog.current?.close()}>閉じる</button>
              {volumes.length > 0 && <button className="btn btn--primary" type="submit"
                disabled={busy || (!remove && (!dirty || !series.trim() || volumes.some((v) => !v.title.trim())))}>
                {remove ? (warning ? "削除を確定" : "削除内容を確認") : (warning ? "変更を確定" : "変更を保存")}
              </button>}
            </div>
          </div>
        </form>
      </dialog>
    </>
  );
}
