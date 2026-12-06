import { useEffect, type RefObject } from "react";
import type { ReaderControlAction } from "./ReaderBottomControls";
import { ReaderFloatingPanel } from "./ReaderFloatingPanel";

type Props = {
  actions: ReaderControlAction[];
  novelTitle: string;
  episodeReferenceLabel: string;
  episodeTitle: string;
  pageLabel: string;
  sourceUrl: string | null;
  panelRef: RefObject<HTMLElement | null>;
  onClose: () => void;
};

export function ReaderCenterMenu({
  actions, novelTitle, episodeReferenceLabel, episodeTitle, pageLabel, sourceUrl, panelRef, onClose
}: Props) {
  useEffect(() => {
    panelRef.current?.querySelector<HTMLButtonElement>(".reader-panel-close")?.focus({ preventScroll: true });
  }, [panelRef]);

  function renderActions(ids: ReaderControlAction["id"][], iconOnly = false) {
    return ids.map((id) => {
      const action = actions.find((candidate) => candidate.id === id);
      if (!action) {
        return null;
      }

      return (
        <button
          aria-expanded={action.ariaExpanded}
          aria-label={iconOnly ? action.label : undefined}
          className="reader-overflow-item"
          disabled={action.disabled}
          key={id}
          onClick={action.onClick}
          title={action.title}
          type="button"
        >
          <span className="reader-overflow-item-icon">{action.icon}</span>
          {iconOnly ? null : <span>{id === "episode-previous" ? "前の話" : id === "episode-next" ? "次の話" : action.label}</span>}
        </button>
      );
    });
  }

  const navigationIds = actions
    .filter(({ id }) => id === "home" || id === "episode-previous" || id === "episode-next")
    .map(({ id }) => id);

  return (
    <>
      <button
        aria-hidden="true"
        className="reader-center-menu-backdrop"
        data-reader-panel-interactive
        onClick={onClose}
        tabIndex={-1}
        type="button"
      />
      <ReaderFloatingPanel
        className="reader-overlay-panel--center-menu"
        onClose={onClose}
        ref={panelRef}
        title="読書メニュー"
      >
        <div className="reader-center-menu-top">
          <section aria-label="読書の進み具合" className="reader-panel-card reader-panel-card--compact reader-center-menu-summary">
            <strong>{novelTitle}</strong>
            <p>{episodeReferenceLabel} {episodeTitle}</p>
            <div className="reader-panel-chip-row">
              <span className="reader-panel-chip">{pageLabel} ページ</span>
              {sourceUrl ? <a className="reader-panel-link" href={sourceUrl} rel="noreferrer" target="_blank">元の作品</a> : null}
            </div>
          </section>
          <section aria-label="表示設定" className="reader-center-menu-tools">
            {renderActions(["settings", "experimental-font", "fullscreen"], true)}
          </section>
        </div>
        <section aria-label="読書ツール" className="reader-center-menu-actions">
          {renderActions(["toc", "bookmark", "characters", "memo", "reader-ai", "illustration", "speech"])}
        </section>
        <section aria-label="移動" className="reader-center-menu-navigation">
          {renderActions(navigationIds)}
        </section>
      </ReaderFloatingPanel>
    </>
  );
}
