import type { RefObject } from "react";
import type { ReaderControlAction } from "./ReaderBottomControls";
import { ReaderFloatingPanel } from "./ReaderFloatingPanel";

type Props = {
  actions: ReaderControlAction[];
  bookmarkDisabled: boolean;
  novelTitle: string;
  novelSiteName: string | null;
  novelAuthor: string | null;
  episodeOrder: number | null;
  totalEpisodes: number | null;
  episodeTitle: string;
  notice: string | null;
  pageLabel: string;
  sourceUrl: string | null;
  panelRef: RefObject<HTMLElement | null>;
  onClose: () => void;
  onCreateBookmark: () => void;
};

export function ReaderCenterMenu({
  actions, bookmarkDisabled, novelTitle, novelSiteName, novelAuthor, episodeOrder, totalEpisodes, episodeTitle, notice, pageLabel, sourceUrl,
  panelRef, onClose, onCreateBookmark
}: Props) {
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
          {iconOnly ? null : <span>{action.label}</span>}
        </button>
      );
    });
  }

  const infoAction = actions.find(({ id }) => id === "info");
  const episodeProgress = episodeOrder !== null
    ? (totalEpisodes === null ? `${episodeOrder}話目` : `全${totalEpisodes}話中 ${episodeOrder}話目`)
    : (totalEpisodes === null ? null : `全${totalEpisodes}話`);
  const navigationIds = actions
    .filter(({ id }) => id === "home" || id === "episode-previous" || id === "episode-next")
    .map(({ id }) => id);

  return (
    <ReaderFloatingPanel
      className="reader-overlay-panel--center-menu"
      headerActions={
        <section aria-label="表示設定" className="reader-center-menu-tools">
          {renderActions(["settings", "experimental-font", "fullscreen"], true)}
        </section>
      }
      onClose={onClose}
      ref={panelRef}
      title="読書メニュー"
    >
      <section aria-label="読書の進み具合" className="reader-panel-card reader-panel-card--compact reader-center-menu-summary">
        <strong>{novelTitle}</strong>
        <div className="reader-center-menu-meta">
          <p>{novelSiteName ?? "掲載サイト未取得"} <span aria-hidden="true">·</span> {novelAuthor ? `作者 ${novelAuthor}` : "作者未設定"}</p>
          {infoAction ? (
            <button className="reader-panel-link reader-panel-link-button" onClick={infoAction.onClick} type="button">
              作品情報
            </button>
          ) : null}
        </div>
        <div className="reader-center-menu-episode">
          <p>{episodeTitle}</p>
          {episodeProgress ? <span className="reader-panel-chip">{episodeProgress}</span> : null}
        </div>
        <div className="reader-panel-chip-row">
          <span className="reader-panel-chip">{pageLabel} ページ</span>
          <button
            className="reader-panel-link reader-panel-link-button reader-center-menu-bookmark"
            disabled={bookmarkDisabled}
            onClick={onCreateBookmark}
            type="button"
          >
            ここに栞を追加
          </button>
          {sourceUrl ? <a className="reader-panel-link" href={sourceUrl} rel="noreferrer" target="_blank">元の作品</a> : null}
        </div>
        <div aria-live="polite" className="reader-center-menu-notice">{notice}</div>
      </section>
      <section aria-label="移動" className="reader-center-menu-navigation">
        {renderActions(navigationIds)}
      </section>
      <section aria-label="読書ツール" className="reader-center-menu-actions">
        {renderActions(["toc", "bookmark", "characters", "memo", "reader-ai", "illustration", "speech"])}
      </section>
    </ReaderFloatingPanel>
  );
}
