import { getReaderVisiblePositionRange } from "../../readerPosition";
import type { IllustrationPosition } from "./api";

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
    const start = Number(parts[0]?.dataset.readerPositionStart);
    const end = Number(parts[parts.length - 1]?.dataset.readerPositionEnd);
    if (start < visible.end && end > visible.start && paragraph.textContent?.trim()) {
      return {
        position: { afterBlock: Number(paragraph.dataset.readerBlockIndex), contentEtag },
        continues: end > visible.end
      };
    }
  }
  return null;
}
