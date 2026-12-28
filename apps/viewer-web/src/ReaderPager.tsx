import { type CSSProperties, type MouseEvent, type RefObject, type TouchEvent, useEffect, useEffectEvent, useId, useRef } from "react";
import type { EpisodeResponse } from "./features/reader/types";
import type { ReadingMode } from "./readerPreferences";

const READER_VERTICAL_INLINE_PADDING_PX = 24;
const WINDOW_ACTIVATION_MS = 100;
const SELECTION_SETTLE_MS = 250;

function getSelectedRange(viewport: HTMLDivElement | null): Range | null {
  const article = viewport?.querySelector("article");
  const selection = window.getSelection();
  if (!article || !selection || selection.isCollapsed || selection.rangeCount !== 1) {
    return null;
  }
  const range = selection.getRangeAt(0);
  return article.contains(range.commonAncestorContainer) ? range : null;
}

function getSelectedText(range: Range | null): string {
  if (!range) {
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
  const paperGradientId = useId();
  const noteDialog = useRef<HTMLDialogElement>(null);
  const noteBody = useRef<HTMLParagraphElement>(null);
  const selectionWasActive = useRef(false);
  const showSelection = useEffectEvent(onUseSelection);

  const activationClick = useRef(false);
  useEffect(() => {
    let inactive = !document.hasFocus();
    let focusTime = -Infinity;

    function blur() {
      inactive = true;
    }

    function focus() {
      // Some browsers focus the window just before delivering pointerdown.
      if (inactive) focusTime = performance.now();
      inactive = false;
    }

    function pointerDown(event: PointerEvent) {
      activationClick.current = event.pointerType === "mouse" && event.button === 0 &&
        (inactive || performance.now() - focusTime <= WINDOW_ACTIVATION_MS);
      inactive = false;
      focusTime = -Infinity;
    }

    window.addEventListener("blur", blur);
    window.addEventListener("focus", focus);
    window.addEventListener("pointerdown", pointerDown, true);
    return () => {
      window.removeEventListener("blur", blur);
      window.removeEventListener("focus", focus);
      window.removeEventListener("pointerdown", pointerDown, true);
    };
  }, []);

  // biome-ignore lint/correctness/useExhaustiveDependencies: pending selection belongs to the current page.
  useEffect(() => {
    const viewport = viewportRef.current;
    if (!episode || !viewport) {
      return;
    }

    let mouseSelecting = false;
    let lastText = "";
    let timer: number | undefined;

    function scheduleSelection() {
      window.clearTimeout(timer);
      if (!mouseSelecting) {
        timer = window.setTimeout(() => {
          const text = getSelectedText(getSelectedRange(viewport));
          if (text && text !== lastText) {
            showSelection(text);
          }
          lastText = text;
        }, SELECTION_SETTLE_MS);
      }
    }

    function handleSelectionChange() {
      if (!getSelectedRange(viewport)) {
        lastText = "";
      }
      scheduleSelection();
    }

    function startSelecting(event: PointerEvent) {
      if (event.pointerType === "mouse" && event.button === 0) {
        mouseSelecting = true;
        window.clearTimeout(timer);
      }
    }

    function finishSelecting() {
      if (mouseSelecting) {
        mouseSelecting = false;
        scheduleSelection();
      }
    }

    document.addEventListener("selectionchange", handleSelectionChange);
    viewport.addEventListener("pointerdown", startSelecting);
    window.addEventListener("pointerup", finishSelecting);
    window.addEventListener("pointercancel", finishSelecting);
    return () => {
      window.clearTimeout(timer);
      document.removeEventListener("selectionchange", handleSelectionChange);
      viewport.removeEventListener("pointerdown", startSelecting);
      window.removeEventListener("pointerup", finishSelecting);
      window.removeEventListener("pointercancel", finishSelecting);
    };
  }, [displayedPageNumber, episode, viewportRef]);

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
          {/* biome-ignore lint/a11y/useKeyWithClickEvents: reader keyboard navigation is handled by useReaderCommands. */}
          <div
            aria-label="本文ページ操作領域"
            className={`reader-page-viewport ${readingMode}`}
            onPointerDownCapture={(event) => {
              selectionWasActive.current = getSelectedRange(event.currentTarget) !== null;
            }}
            onClickCapture={(event) => {
              if (!activationClick.current || event.detail === 0) return;
              activationClick.current = false;
              // Stop before the article's native image handler and the viewport's page actions.
              event.stopPropagation();
              if (event.target instanceof HTMLImageElement) event.preventDefault();
            }}
            onClick={(event) => {
              const note = event.target instanceof HTMLElement && event.target.closest<HTMLElement>("[data-reader-note]")?.dataset.readerNote;
              if (note && noteBody.current && noteDialog.current) {
                noteBody.current.textContent = note;
                noteDialog.current.showModal();
                selectionWasActive.current = false;
                return;
              }
              if (!isTouchDevice && !(event.detail > 0 && selectionWasActive.current)) {
                onViewportClick(event);
              }
              selectionWasActive.current = false;
            }}
            onTouchStart={isTouchDevice ? (event) => {
              if (!(event.target instanceof HTMLElement && event.target.closest("[data-reader-note]"))) onViewportTouchStart(event);
            } : undefined}
            onTouchEnd={isTouchDevice ? onViewportTouchEnd : undefined}
            onTouchCancel={isTouchDevice ? onViewportTouchCancel : undefined}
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
          <dialog aria-label="脚注" className="overlay overlay--dialog memo-dialog reader-footnote" ref={noteDialog}>
            <div className="reader-panel-card">
              <strong>脚注</strong>
              <p ref={noteBody} />
              <button type="button" onClick={() => noteDialog.current?.close()}>閉じる</button>
            </div>
          </dialog>
          <p className="reader-page-indicator" ref={pageIndicatorRef}>
            {displayedPageNumber} / {totalPages}
          </p>
        </>
      ) : null}
      {isEpisodeLoading || isLoadingOverlayVisible ? (
        <div aria-live="polite" className="reader-loading-overlay" role="status">
          <div className="reader-loading-overlay-card">
            <span aria-hidden="true" className="reader-loading-logo">
              <svg aria-hidden="true" className="reader-loading-book" viewBox="0 0 68 48" fill="currentColor">
                <defs>
                  <linearGradient id={paperGradientId}>
                    <stop stopColor="color-mix(in srgb, currentColor 12%, white)" />
                    <stop offset="18%" stopColor="white" />
                    <stop offset="36%" stopColor="white" />
                    <stop offset="50%" stopColor="color-mix(in srgb, currentColor 32%, white)" />
                    <stop offset="64%" stopColor="white" />
                    <stop offset="82%" stopColor="white" />
                    <stop offset="100%" stopColor="color-mix(in srgb, currentColor 12%, white)" />
                  </linearGradient>
                </defs>
                <path d="M4 7Q1 7 1 9.8V41.6Q1 44.4 3.8 44.1C13 43.1 24.5 42.9 30.6 45.6Q34 47.4 37.4 45.6C43.5 42.9 55 43.1 64.2 44.1Q67 44.4 67 41.6V9.8Q67 7 64 7L34 14Z" />
                <path
                  className="reader-loading-page"
                  fill={`url(#${paperGradientId}) white`}
                  d="M34 8.6C38.8 5 45.6 3.4 53 3.4C56.2 3.4 59 3.6 61.8 4.1Q64 4.5 64 6.7V36.8Q64 39.6 61.2 39.3C58.8 39 56 38.8 53 38.8C45.6 38.8 38.8 40 34 43.4C29.2 40 22.4 38.8 15 38.8C12 38.8 9.2 39 6.8 39.3Q4 39.6 4 36.8V6.7Q4 4.5 6.2 4.1C9 3.6 11.8 3.4 15 3.4C22.4 3.4 29.2 5 34 8.6V43.4"
                />
                <path d="M5 41.8C16 40.6 27.4 41.2 32.6 44.9M63 41.8C52 40.6 40.6 41.2 35.4 44.9" fill="none" stroke="white" strokeLinecap="round" strokeOpacity="0.65" />
                <path className="reader-loading-lines" d="M10 13.6C16.5 13.1 22.5 13.5 28 14.7M10 20.6C16.5 20.1 22.5 20.5 28 21.7M10 27.6C14.2 27.3 18.2 27.3 22 27.8M40 14.7C42.6 14.1 45.2 13.7 48 13.5M40 21.7C45.5 20.5 51.5 20.1 58 20.6M40 28.7C44.4 27.8 49 27.3 54 27.4" />
                <path d="M52.4 3.4H58.6V16.2L55.5 13.7L52.4 16.2Z" stroke="currentColor" strokeLinejoin="round" strokeWidth="0.8" />
              </svg>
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
