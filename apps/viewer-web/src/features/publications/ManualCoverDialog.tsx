import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useDialogBackdropDismiss } from "../../hooks/useDialogBackdropDismiss";
import { generateCoverArt } from "./api";
import { CoverLetteringEditor } from "./CoverLetteringEditor";
import { backgrounds, coverBackground, coverPNG, drawCover, initialLettering, type CoverTemplate, defaultTemplate, layouts, silhouettes } from "./coverArtwork";
import type { PublicationEntry, PublicationKind } from "./types";

export type SaveCover = (kind: PublicationKind, entryId: string, image: Blob | null) => Promise<boolean>;

type Props = {
  novel?: { novelId: string; title: string; displayTitle?: string; author?: string };
  kind: PublicationKind;
  entry?: PublicationEntry;
  onSave: SaveCover;
  onClose: () => void;
};

const formats = ["image/png", "image/jpeg", "image/webp", "image/gif"];

export function ManualCoverDialog({ novel, kind, entry, onSave, onClose }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const [image, setImage] = useState<Blob | null>(null);
  const [preview, setPreview] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [remove, setRemove] = useState(false);
  const [mode, setMode] = useState<"template" | "ai" | null>(null);
  const [template, setTemplate] = useState(defaultTemplate);
  const [aiBackground, setAiBackground] = useState<Blob>();
  const aiMode = mode === "ai";
  const [useOpening, setUseOpening] = useState(false);
  const [description, setDescription] = useState("");
  const [preferences, setPreferences] = useState("");
  const prompt = useOpening ? preferences : description;
  const [generating, setGenerating] = useState(false);
  const title = novel?.displayTitle || entry?.title || novel?.title || "";
  const author = entry?.authors?.join("・") || novel?.author || "";
  const [lettering, setLettering] = useState({ title, ...initialLettering });
  const [base, setBase] = useState<HTMLCanvasElement>();
  const [editing, setEditing] = useState(false);
  const manual = entry?.isManualCover;
  const label = kind === "novel" ? "小説版" : "コミック版";

  useEffect(() => {
    const element = dialog.current;
    element?.showModal();
    return () => element?.close();
  }, []);

  const backdrop = useDialogBackdropDismiss(() => { if (!busy) onClose(); });

  useEffect(() => {
    if (!image) return;
    const url = URL.createObjectURL(image);
    setPreview(url);
    return () => URL.revokeObjectURL(url);
  }, [image]);

  function select(file: Blob, options?: CoverTemplate, background?: Blob) {
    if (!options) setBase(undefined);
    setAiBackground(background);
    setMode(options && !background ? "template" : null);
    if (options) setTemplate(options);
    setError("");
    setRemove(false);
    if (!formats.includes(file.type) || file.size > 8 * 1024 * 1024) {
      setImage(null);
      setPreview("");
      setError("8 MiB以下のJPEG、PNG、WebP、GIFを選択してください。");
      return;
    }
    setImage(file);
  }

  async function generate(request: CoverTemplate | "ai", background?: Blob) {
    if (!novel || busy) return;
    setBusy(true);
    setGenerating(request === "ai");
    setError("");
    try {
      const options = request === "ai" ? template : request;
      const art = request === "ai" ? await generateCoverArt(novel.novelId, prompt.trim(), useOpening) : background;
      const backgroundCanvas = await coverBackground(title, author, art, options);
      const canvas = backgroundCanvas.cloneNode() as HTMLCanvasElement;
      drawCover(canvas, backgroundCanvas, lettering, author, options.layout, Boolean(art));
      const result = await coverPNG(canvas);
      setBase(backgroundCanvas);
      select(result, options, art);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "表紙を作成できませんでした。");
    } finally {
      setBusy(false);
      setGenerating(false);
    }
  }

  async function paste() {
    setBusy(true);
    try {
      const items = await navigator.clipboard.read();
      for (const item of items) {
        const type = item.types.find((value) => formats.includes(value));
        if (type) {
          select(await item.getType(type));
          return;
        }
      }
      setError("クリップボードに画像がありません。");
    } catch {
      setError("画像を読み取れません。貼り付けのショートカットかファイル選択をお試しください。");
    } finally {
      setBusy(false);
    }
  }

  async function submit() {
    if (busy || (!remove && !image)) return;
    setBusy(true);
    if (await onSave(kind, entry?.id ?? "", remove ? null : image)) {
      onClose();
    } else {
      setBusy(false);
      setError("保存できませんでした。画像の形式やサイズ、接続を確認してください。");
    }
  }

  return createPortal(
    <dialog
      aria-labelledby="manual-cover-title"
      className="overlay overlay--dialog cover-refresh-dialog manual-cover-dialog"
      {...backdrop}
      ref={dialog}
      onCancel={(event) => {
        // React also forwards the file picker's cancel event to the dialog.
        if (event.target !== event.currentTarget) return;
        event.preventDefault();
        if (!busy) onClose();
      }}
      onPaste={(event) => {
        const file = event.clipboardData.files[0];
        if (file && !busy && !editing) { event.preventDefault(); select(file); }
      }}
    >
      {editing && base ? (
        <CoverLetteringEditor background={base} title={title} author={author} layout={template.layout} ai={Boolean(aiBackground)}
          value={lettering} onBack={() => setEditing(false)}
          onApply={(text, file) => { setLettering(text); setImage(file); setEditing(false); }} />
      ) : (
      <div className="cover-refresh-form">
        <h2 id="manual-cover-title">{label}の表紙を{manual ? "編集" : "登録"}</h2>
        <p>{title || entry?.isbn13}</p>
        {remove ? (
          <p>{entry?.isbn13 ? "手動表紙を削除して、自動取得の表紙に戻します。未取得の場合は表紙なしになります。" : "表紙のみの登録を削除します。"}</p>
        ) : (
          <>
            {preview || entry?.imageUrl ? (
              <img
                className="manual-cover-preview"
                alt={preview ? "登録する表紙" : "現在の表紙"}
                src={preview || entry?.imageUrl}
                onError={() => { if (preview) { setError("画像を表示できません。"); setImage(null); setPreview(""); } }}
              />
            ) : null}
            {novel ? (
              <div className="cover-refresh-actions">
                <button type="button" className="btn btn--tonal" disabled={busy} aria-expanded={mode === "template"}
                  onClick={() => { if (mode === "template") setMode(null); else void generate(template); }}>
                  {mode === "template" ? "定型を閉じる" : "定型で作成"}
                </button>
                <button type="button" className="btn btn--tonal" disabled={busy} aria-expanded={aiMode} onClick={() => setMode(aiMode ? null : "ai")}>{aiMode ? "AIを閉じる" : "AIで作成"}</button>
              </div>
            ) : null}
            {mode === "template" || (!mode && aiBackground) ? (
              <div className="cover-template-fields">
                {mode === "template" ? <label>背景画
                  <select value={template.background} disabled={busy}
                    onChange={(event) => void generate({ ...template, background: event.target.value as CoverTemplate["background"] })}>
                    <optgroup label="少ない色の背景">
                      {Object.entries(silhouettes).map(([key, name]) => <option key={key} value={key}>{name}</option>)}
                    </optgroup>
                    <optgroup label="イラスト">
                      {Object.entries(backgrounds).map(([key, name]) => <option key={key} value={key}>{name}</option>)}
                    </optgroup>
                  </select>
                </label> : null}
                <label>文字の配置
                  <select value={template.layout} disabled={busy}
                    onChange={(event) => void generate({ ...template, layout: event.target.value as CoverTemplate["layout"] }, aiBackground)}>
                    {Object.entries(layouts).map(([key, name]) => <option key={key} value={key}>{name}</option>)}
                  </select>
                </label>
                {aiBackground ? <button type="button" className="btn btn--tonal" disabled={busy} onClick={() => setEditing(true)}>文字を調整</button> : null}
              </div>
            ) : null}
            {mode === "template" ? <button type="button" className="btn btn--tonal" disabled={busy} onClick={() => setEditing(true)}>文字を調整</button> : null}
            {aiMode ? (
              <>
                <label className="cover-opening">
                  <input type="checkbox" checked={useOpening} disabled={busy} onChange={(event) => setUseOpening(event.target.checked)} />
                  冒頭の最大5話から題材を選ぶ
                </label>
                <label className="cover-prompt-field">
                  {useOpening ? "画風・配色などの追加指定（任意）" : "表紙の背景の説明"}
                  <textarea className="cover-prompt" rows={2} maxLength={2000} value={prompt} disabled={busy}
                    placeholder={useOpening ? "例　アニメ風、明るめの配色、柔らかな光" : "例　星空と遠くの街を描いた縦長の水彩画。文字なし。"}
                    onChange={(event) => (useOpening ? setPreferences : setDescription)(event.target.value)} />
                </label>
                <p>{useOpening
                  ? "OpenRouter 経由で未読を含む冒頭最大5話の本文（各4,000文字まで）を文章モデルに送ります。追加指定は文章・画像の両モデルに送ります。"
                  : "入力した説明と構図の指定を OpenRouter に送ります。本文や抜粋を入力するとその内容も送信されます。"}保存しなくても生成ごとに料金がかかる場合があります。</p>
                <button className="btn btn--tonal" type="button" disabled={busy || (!useOpening && !prompt.trim())} onClick={() => void generate("ai")}>
                  {generating ? "生成中…" : useOpening ? "本文を送信して背景を生成" : "説明を送信して背景を生成"}
                </button>
              </>
            ) : null}
            {!mode ? <>
            <div className="cover-refresh-actions">
              <input
                ref={input}
                hidden
                type="file"
                accept={formats.join(",")}
                aria-label="表紙画像"
                onChange={(event) => {
                  const file = event.currentTarget.files?.[0];
                  if (file) select(file);
                  event.currentTarget.value = "";
                }}
              />
              <button type="button" className="btn btn--tonal" disabled={busy} onClick={() => input.current?.click()}>画像を選択</button>
              <button type="button" className="btn btn--tonal" disabled={busy} onClick={() => void paste()}>貼り付け</button>
            </div>
            <p>JPEG・PNG・WebP・GIF（8 MiB、1,600万画素まで）。利用権限のある画像を選んでください。</p>
            </> : null}
            <p>{aiBackground && !aiMode ? "文字の調整は追加料金なしで行えます。" : ""}保存すると詳細用と一覧用の画像を作成し、一括更新から除外します。</p>
            {manual && !mode ? <button type="button" className="btn btn--danger" disabled={busy} onClick={() => setRemove(true)}>手動表紙を削除…</button> : null}
          </>
        )}
        {error ? <p className="publication-warning" role="alert">{error}</p> : null}
        <div className="cover-refresh-actions">
          <button type="button" className="btn" disabled={busy} onClick={onClose}>キャンセル</button>
          <button type="button" className={remove ? "btn btn--danger" : "btn btn--primary"} disabled={busy || (!remove && !image)} onClick={() => void submit()}>
            {busy ? "処理中…" : remove ? "削除する" : "表紙を保存"}
          </button>
        </div>
      </div>
      )}
    </dialog>, document.body
  );
}
