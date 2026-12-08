import { useState } from "react";
import { extractImageViewerState, type ImageViewerState } from "../reader/imageViewer";

export function EpisodeReferenceCard({ imageUrl, sourceUrl, saved, disabled, onOpen, onSave }: {
  imageUrl: string;
  sourceUrl: string;
  saved: boolean;
  disabled: boolean;
  onOpen: (image: ImageViewerState) => void;
  onSave: () => void;
}) {
  const [imageStatus, setImageStatus] = useState<"loading" | "ready" | "failed">("loading");
  return (
    <div className="reader-panel-card reader-panel-card--compact">
      {imageStatus === "failed" ? <p>プレビューできる画像がありません。</p> : (
        <button
          className="memo-image-button"
          disabled={imageStatus !== "ready"}
          type="button"
          onClick={(event) => {
            const image = event.currentTarget.querySelector("img");
            const state = image && extractImageViewerState(image);
            if (state) onOpen(state);
          }}
        >
          <img
            alt="資料画像を拡大"
            data-reader-image-original-href={sourceUrl}
            loading="lazy"
            onError={() => setImageStatus("failed")}
            onLoad={() => setImageStatus("ready")}
            src={imageUrl}
          />
        </button>
      )}
      <div className="reader-actions">
        <a className="reader-panel-link" href={sourceUrl} target="_blank" rel="noreferrer">出典を開く</a>
        {imageStatus === "ready" ? (
          <button disabled={disabled || saved} type="button" onClick={onSave}>{saved ? "メモに保存済み" : "メモに貼る"}</button>
        ) : null}
      </div>
    </div>
  );
}
