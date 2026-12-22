import { getReaderVisiblePositionRange } from "../../readerPosition";
import type { IllustrationPosition } from "./api";

// Older cached responses have only the display ETag from EpisodeResponseETag.
export function illustrationContentEtag(episode: { sourceContentEtag?: string; contentEtag: string }): string {
  return episode.sourceContentEtag ?? episode.contentEtag.replace(/-reader-corrections-q[01]h[01]p[01]a[01]t[01]d[01](?:-r[0-9a-f]{16})?$/, "");
}

export type IllustrationTarget = {
  position: IllustrationPosition;
  continues: boolean;
};

export function getIllustrationTarget(
  viewport: HTMLDivElement | null,
  contentEtag: string,
  mode: "horizontal" | "vertical"
): IllustrationTarget | null {
  if (!viewport || !contentEtag) return null;
  const visible = getReaderVisiblePositionRange(viewport, { mode });
  if (!visible) return null;
  for (const paragraph of viewport.querySelectorAll<HTMLElement>(".reader-prose-paged .reader-section-body > p[data-reader-block-index]")) {
    const parts = paragraph.querySelectorAll<HTMLElement>("[data-reader-position-start]");
    let breaks = Number(paragraph.dataset.readerBreakOffset ?? 0);
    let start = Infinity;
    let end = 0;
    let hasText = false;
    for (let i = 0; i <= parts.length; i++) {
      const part = parts[i];
      if (part && part.tagName !== "BR") {
        start = Math.min(start, Number(part.dataset.readerPositionStart));
        end = Number(part.dataset.readerPositionEnd);
        if (part.textContent?.trim() || part.querySelector("img[alt]")) hasText = true;
        continue;
      }
      if (hasText && start < visible.end && end > visible.start) {
        const position: IllustrationPosition = { afterBlock: Number(paragraph.dataset.readerBlockIndex), contentEtag };
        if (part) position.beforeBreak = breaks + 1;
        return { position, continues: end > visible.end };
      }
      breaks++;
      start = Infinity;
      end = 0;
      hasText = false;
    }
  }
  return null;
}
