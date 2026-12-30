import { type ComponentProps, type ReactNode, useEffect, useEffectEvent, useLayoutEffect, useRef, useState } from "react";
import { LibraryPanel } from "./LibraryPanel";
import { TocPanel } from "./TocPanel";

type LibraryScreenProps = {
  activeMobileLibraryPanel: "library" | "details";
  isInitialLoading: boolean;
  isMobileLibraryViewport: boolean;
  libraryPanelProps: ComponentProps<typeof LibraryPanel>;
  tocPanelProps: ComponentProps<typeof TocPanel> | null;
};

function DesktopLibrary({ libraryPanelProps, tocPanelProps }: Pick<LibraryScreenProps, "libraryPanelProps" | "tocPanelProps">) {
  const grid = useRef<HTMLDivElement>(null);
  const [directReadId, setDirectReadId] = useState<string | null>(null);
  const isOpeningReader = directReadId !== null && directReadId === libraryPanelProps.selectedNovelId && !tocPanelProps?.toc;
  const details = isOpeningReader ? null : tocPanelProps;
  const isOpen = Boolean(details);
  const [closingPanel, setClosingPanel] = useState<typeof tocPanelProps>(null);
  const panel = details ?? closingPanel;

  const detailId = details?.currentNovel?.novelId;
  useLayoutEffect(() => {
    if (detailId && document.activeElement?.matches(".library-card-primary-button:focus-visible")) {
      grid.current?.querySelector<HTMLElement>(".toc-panel")?.focus({ preventScroll: true });
    }
  }, [detailId]);

  // Keep the outgoing contents inert until the grid finishes sliding back.
  useLayoutEffect(() => {
    if (!closingPanel) return;
    const slide = grid.current?.getAnimations?.().find(
      (animation) => "transitionProperty" in animation && animation.transitionProperty === "grid-template-columns"
    );
    if (isOpen || !slide) {
      setClosingPanel(null);
      return;
    }
    const finish = () => setClosingPanel((current) => current === closingPanel ? null : current);
    void slide.finished.then(finish, finish);
  }, [closingPanel, isOpen]);

  function closeDetails() {
    grid.current?.querySelector<HTMLButtonElement>(".library-card.selected .library-card-primary-button")?.focus({ preventScroll: true });
    setClosingPanel(details);
    details?.onBackToLibrary();
  }

  const onEscape = useEffectEvent(closeDetails);
  useEffect(() => {
    if (!isOpen) return;
    function handleKeyDown(event: KeyboardEvent) {
      if (event.key !== "Escape" || event.defaultPrevented || event.isComposing) return;
      if (document.querySelector('dialog[open], [aria-modal="true"]') || document.activeElement?.matches('input[type="search"]')) return;
      event.preventDefault();
      onEscape();
    }
    document.addEventListener("keydown", handleKeyDown);
    return () => document.removeEventListener("keydown", handleKeyDown);
  }, [isOpen]);

  function selectNovel(novelId: string) {
    setDirectReadId(null);
    if (isOpen && novelId === libraryPanelProps.selectedNovelId) {
      closeDetails();
    } else {
      libraryPanelProps.onSelectNovel(novelId);
    }
  }

  return (
    <div className={`workspace-grid workspace-grid--split${isOpen ? " has-detail" : ""}`} ref={grid}>
      <LibraryPanel
        {...libraryPanelProps}
        selectedNovelId={isOpen ? libraryPanelProps.selectedNovelId : null}
        openingReaderId={isOpeningReader && tocPanelProps?.isNovelLoading ? directReadId : null}
        onSelectNovel={selectNovel}
        onOpenLastRead={(novelId) => {
          setDirectReadId(novelId);
          libraryPanelProps.onOpenLastRead(novelId);
        }}
      />
      {panel && <TocPanel {...panel} inert={!isOpen} onBackToLibrary={closeDetails} />}
    </div>
  );
}

export function LibraryScreen({
  activeMobileLibraryPanel,
  isInitialLoading,
  isMobileLibraryViewport,
  libraryPanelProps,
  tocPanelProps
}: LibraryScreenProps): ReactNode {
  if (isInitialLoading) {
    return <p className="message">初期データを読み込み中...</p>;
  }

  if (!isMobileLibraryViewport) {
    return <DesktopLibrary libraryPanelProps={libraryPanelProps} tocPanelProps={tocPanelProps} />;
  }

  return (
    <div className="mobile-home">
      <div className={`workspace-grid mobile-view-${activeMobileLibraryPanel}`}>
        {tocPanelProps ? <TocPanel {...tocPanelProps} /> : <LibraryPanel {...libraryPanelProps} />}
      </div>
    </div>
  );
}
