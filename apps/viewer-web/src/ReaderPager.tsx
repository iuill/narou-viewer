import { type CSSProperties, type MouseEvent, type RefObject, type TouchEvent, useEffect, useRef, useState } from "react";
import { READER_EDGE_TAP_MAX_DURATION_MS } from "./features/reader/gestureNavigation";
import type { EpisodeResponse } from "./features/reader/types";
import type { ReadingMode } from "./readerPreferences";

const READER_VERTICAL_INLINE_PADDING_PX = 24;
const SELECTION_TAP_SLOP_PX = 12;

type SelectionPoint = { clientX: number; clientY: number };

function getSelectedRange(viewport: HTMLDivElement): Range | null {
  const article = viewport.querySelector("article");
  const selection = window.getSelection();
  if (!article || !selection || selection.isCollapsed || selection.rangeCount !== 1) {
    return null;
  }
  const range = selection.getRangeAt(0);
  return article.contains(range.commonAncestorContainer) ? range : null;
}

function getSelectedText(range: Range | null, point?: SelectionPoint): string {
  if (!range) {
    return "";
  }
  if (point && !Array.from(range.getClientRects()).some(
    (rect) => point.clientX >= rect.left && point.clientX <= rect.right &&
      point.clientY >= rect.top && point.clientY <= rect.bottom
  )) {
    return "";
  }

  const contents = range.cloneContents();
  const annotations = contents.querySelectorAll("rt, rp");
  if (annotations.length === 0) {
    return window.getSelection()?.toString().trim() ?? "";
  }
  for (const annotation of annotations) {
    annotation.remove();
  }
  return contents.textContent?.trim() ?? "";
}

type ReaderPagerProps = {
  articleFontFamilyCss: string;
  articleFontWeight: number | null;
  displayedPageNumber: number;
  episode: EpisodeResponse | null;
  isEpisodeLoading: boolean;
  isFullscreen: boolean;
  isLoadingOverlayVisible: boolean;
  isTouchDevice: boolean;
  letterSpacingEm: number;
  loadingEpisodeTitle: string;
  loadingNovelTitle: string;
  pageIndicatorRef: RefObject<HTMLParagraphElement | null>;
  readerFontSizePx: number;
  readingMode: ReadingMode;
  renderedEpisodeHtml: string;
  totalPages: number;
  verticalLastPageReservePx: number;
  viewportRef: RefObject<HTMLDivElement | null>;
  onUseSelection: (text: string) => void;
  onViewportClick: (event: MouseEvent<HTMLDivElement>) => void;
  onViewportTouchCancel: (event: TouchEvent<HTMLDivElement>) => void;
  onViewportTouchEnd: (event: TouchEvent<HTMLDivElement>) => void;
  onViewportTouchStart: (event: TouchEvent<HTMLDivElement>) => void;
};

export function ReaderPager({
  articleFontFamilyCss,
  articleFontWeight,
  displayedPageNumber,
  episode,
  isEpisodeLoading,
  isFullscreen,
  isLoadingOverlayVisible,
  isTouchDevice,
  letterSpacingEm,
  loadingEpisodeTitle,
  loadingNovelTitle,
  pageIndicatorRef,
  readerFontSizePx,
  readingMode,
  renderedEpisodeHtml,
  totalPages,
  verticalLastPageReservePx,
  viewportRef,
  onUseSelection,
  onViewportClick,
  onViewportTouchCancel,
  onViewportTouchEnd,
  onViewportTouchStart
}: ReaderPagerProps) {
  const selectionTap = useRef<(SelectionPoint & { text: string; startedAt: number }) | null>(null);
  const [selectionAction, setSelectionAction] = useState<{
    text: string;
    episode: EpisodeResponse | null;
    page: number;
  } | null>(null);

  useEffect(() => {
    if (isTouchDevice) {
      return;
    }
    const viewport = viewportRef.current;
    if (!viewport) {
      return;
    }

    let selecting = false;
    const updateSelectionAction = () => {
      if (selecting) {
        return;
      }
      const text = getSelectedText(getSelectedRange(viewport));
      setSelectionAction(text ? { text, episode, page: displayedPageNumber } : null);
    };

    function startSelecting(event: PointerEvent) {
      if (event.pointerType === "mouse" && event.button === 0) {
        selecting = true;
        setSelectionAction(null);
      }
    }

    function finishSelecting() {
      if (selecting) {
        selecting = false;
        updateSelectionAction();
      }
    }

    document.addEventListener("selectionchange", updateSelectionAction);
    viewport.addEventListener("pointerdown", startSelecting);
    window.addEventListener("pointerup", finishSelecting);
    window.addEventListener("pointercancel", finishSelecting);
    return () => {
      document.removeEventListener("selectionchange", updateSelectionAction);
      viewport.removeEventListener("pointerdown", startSelecting);
      window.removeEventListener("pointerup", finishSelecting);
      window.removeEventListener("pointercancel", finishSelecting);
    };
  }, [displayedPageNumber, episode, isTouchDevice, viewportRef]);

  function startSelectionTap(viewport: HTMLDivElement, point: SelectionPoint) {
    const text = getSelectedText(getSelectedRange(viewport), point);
    selectionTap.current = text ? { clientX: point.clientX, clientY: point.clientY, text, startedAt: Date.now() } : null;
  }

  function finishSelectionTap(point: SelectionPoint) {
    const tap = selectionTap.current;
    selectionTap.current = null;
    if (
      !tap || Date.now() - tap.startedAt >= READER_EDGE_TAP_MAX_DURATION_MS ||
      Math.hypot(tap.clientX - point.clientX, tap.clientY - point.clientY) > SELECTION_TAP_SLOP_PX
    ) {
      return false;
    }
    window.getSelection()?.removeAllRanges();
    onUseSelection(tap.text);
    return true;
  }

  if (!episode && !isEpisodeLoading && !isLoadingOverlayVisible) {
    return <p className="message">本文を読み込めませんでした。</p>;
  }

  const articleStyle: CSSProperties = {
    fontFamily: articleFontFamilyCss,
    fontWeight: articleFontWeight ?? undefined,
    fontSize: `${readerFontSizePx}px`,
    letterSpacing: `${letterSpacingEm}em`,
    paddingLeft:
      readingMode === "vertical"
        ? `${READER_VERTICAL_INLINE_PADDING_PX + verticalLastPageReservePx}px`
        : undefined
  };

  return (
    <div className="reader-pager">
      {episode ? (
        <>
          <div
            aria-label="本文ページ操作領域"
            className={`reader-page-viewport ${readingMode}`}
            onPointerDownCapture={(event) => {
              selectionTap.current = null;
              if (event.isPrimary && event.button === 0) {
                startSelectionTap(event.currentTarget, event);
              }
            }}
            onClick={(event) => {
              if (event.detail > 0 && finishSelectionTap(event)) {
                event.preventDefault();
              } else if (!isTouchDevice) {
                onViewportClick(event);
              }
            }}
            onKeyDown={(event) => {
              if (event.key === "Enter" && event.target === event.currentTarget) {
                const text = getSelectedText(getSelectedRange(event.currentTarget));
                if (text) {
                  event.preventDefault();
                  window.getSelection()?.removeAllRanges();
                  onUseSelection(text);
                }
              }
            }}
            onTouchStart={isTouchDevice ? (event) => {
              const touch = event.touches[0];
              if (event.touches.length === 1 && touch && !selectionTap.current) {
                startSelectionTap(event.currentTarget, touch);
              } else if (event.touches.length !== 1) {
                selectionTap.current = null;
              }
              onViewportTouchStart(event);
            } : undefined}
            onTouchEnd={isTouchDevice ? (event) => {
              const touch = event.changedTouches[0];
              if (event.touches.length === 0 && touch && finishSelectionTap(touch)) {
                onViewportTouchCancel(event);
              } else {
                onViewportTouchEnd(event);
              }
            } : undefined}
            onTouchCancel={isTouchDevice ? (event) => {
              selectionTap.current = null;
              onViewportTouchCancel(event);
            } : undefined}
            ref={viewportRef}
            role="document"
            tabIndex={isTouchDevice ? undefined : 0}
          >
            <article
              className={`reader-prose reader-prose-paged ${readingMode} ${isFullscreen ? "fullscreen" : ""}`}
              // biome-ignore lint/security/noDangerouslySetInnerHtml: renderedEpisodeHtml is structured reader HTML produced by readerDocument.
              dangerouslySetInnerHTML={{ __html: renderedEpisodeHtml }}
              style={articleStyle}
            />
          </div>
          {!isTouchDevice && selectionAction?.episode === episode && selectionAction.page === displayedPageNumber ? (
            <button
              className="reader-selection-action"
              onClick={() => {
                window.getSelection()?.removeAllRanges();
                setSelectionAction(null);
                onUseSelection(selectionAction.text);
              }}
              onMouseDown={(event) => event.preventDefault()}
              type="button"
            >
              人物・用語／読書AI
            </button>
          ) : null}
          <p className="reader-page-indicator" ref={pageIndicatorRef}>
            {displayedPageNumber} / {totalPages}
          </p>
        </>
      ) : null}
      {isEpisodeLoading || isLoadingOverlayVisible ? (
        <div aria-live="polite" className="reader-loading-overlay" role="status">
          <div className="reader-loading-overlay-card">
            <span aria-hidden="true" className="reader-loading-logo">
              <span className="reader-loading-book">
                <span className="reader-loading-book-page reader-loading-book-page-left" />
                <span className="reader-loading-book-page reader-loading-book-page-right" />
                <span className="reader-loading-book-bookmark" />
              </span>
              <span className="reader-loading-logo-line" />
            </span>
            <strong>本文を読み込み中</strong>
            <span className="reader-loading-title">
              <span>{loadingNovelTitle}</span>
              <span>{loadingEpisodeTitle}</span>
            </span>
          </div>
        </div>
      ) : null}
    </div>
  );
}
