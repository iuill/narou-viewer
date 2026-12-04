import Markdown, { defaultUrlTransform } from "react-markdown";
import { type ImageViewerState, extractImageViewerState } from "../reader/imageViewer";
import { memoAssetUrl } from "./api";

export function resolveMemoImage(novelId: string, body: string, url: string): string {
  const id = /^memo-asset:([a-f0-9]{64}\.(?:png|jpg|webp|gif))$/.exec(url)?.[1];
  return id && body.includes(id) ? memoAssetUrl(novelId, id) : "";
}

export function MemoMarkdown({
  novelId,
  body,
  onOpenImage
}: {
  novelId: string;
  body: string;
  onOpenImage: (image: ImageViewerState) => void;
}) {
  return (
    <div className="memo-markdown">
      <Markdown
        skipHtml
        urlTransform={(url, key) => key === "src" ? resolveMemoImage(novelId, body, url) : defaultUrlTransform(url)}
        components={{
          img: ({ src, alt }) =>
            src ? (
              <button
                className="memo-image-button"
                type="button"
                onClick={(event) => {
                  event.preventDefault();
                  const image = event.currentTarget.querySelector("img");
                  const state = image && extractImageViewerState(image);
                  if (state) onOpenImage(state);
                }}
              >
                <img src={src} alt={alt || "メモ画像を拡大"} loading="lazy" />
              </button>
            ) : null
        }}
      >
        {body}
      </Markdown>
    </div>
  );
}
