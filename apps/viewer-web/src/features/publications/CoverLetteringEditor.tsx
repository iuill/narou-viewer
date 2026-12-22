import { useLayoutEffect, useRef, useState } from "react";
import { coverPNG, drawCover, initialLettering, type CoverTemplate, type Lettering } from "./coverArtwork";

type Props = {
  background: HTMLCanvasElement;
  title: string;
  author: string;
  layout: CoverTemplate["layout"];
  ai: boolean;
  value: Lettering;
  onApply: (text: Lettering, image: Blob) => void;
  onBack: () => void;
};

export function CoverLetteringEditor({ background, title, author, layout, ai, value, onApply, onBack }: Props) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const [text, setText] = useState(value);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useLayoutEffect(() => {
    if (canvas.current) drawCover(canvas.current, background, text, author, layout, ai);
  }, [background, text, author, layout, ai]);

  async function apply() {
    if (!canvas.current || busy) return;
    setBusy(true);
    try {
      onApply(text, await coverPNG(canvas.current));
    } catch {
      setError("表紙を作成できませんでした。");
      setBusy(false);
    }
  }

  function slider(key: "size" | "titleOffset" | "authorOffset", label: string) {
    const offset = key !== "size";
    return (
      <label>
        <span>{label} <output>{offset && text[key] > 0 ? "+" : ""}{text[key]}%</output></span>
        <input type="range" aria-label={label} min={offset ? -80 : 50} max={offset ? 80 : 125}
          disabled={busy} value={text[key]} onChange={(event) => setText({ ...text, [key]: event.target.valueAsNumber })} />
      </label>
    );
  }

  return (
    <div className="cover-refresh-form">
      <h2 id="manual-cover-title">表紙の文字を調整</h2>
      <canvas ref={canvas} className="manual-cover-preview" width={640} height={960} aria-label="文字調整プレビュー" />
      <div className="cover-lettering">
        <label>表紙用タイトル（改行可）
          <textarea className="cover-prompt" rows={2} value={text.title} disabled={busy}
            onChange={(event) => setText({ ...text, title: event.target.value })} />
        </label>
        {slider("size", "タイトルの文字サイズ")}
        {slider("titleOffset", "タイトルの上下位置")}
        {author ? slider("authorOffset", "作者名の上下位置") : null}
      </div>
      <p>作品名は変わりません。上下位置は左に動かすと上へ、右に動かすと下へ移動します。</p>
      {error ? <p role="alert">{error}</p> : null}
      <div className="cover-refresh-actions">
        <button type="button" className="btn" disabled={busy} onClick={onBack}>戻る</button>
        <button type="button" className="btn" disabled={busy} onClick={() => setText({ title, ...initialLettering })}>初期値に戻す</button>
        <button type="button" className="btn btn--primary" disabled={busy || !text.title.trim()} onClick={() => void apply()}>適用</button>
      </div>
    </div>
  );
}
