import type { RefObject } from "react";
import type { ReaderControlAction } from "./ReaderBottomControls";
import { ReaderFloatingPanel } from "./ReaderFloatingPanel";
import { READER_MENU_AI_BUTTONS, READER_MENU_DISPLAY_BUTTONS, READER_MENU_READING_BUTTONS } from "./features/reader/bottomButtons";

type Props = {
  actions: ReaderControlAction[];
  animateEntrance: boolean;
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
};

export function ReaderCenterMenu({
  actions, animateEntrance, novelTitle, novelSiteName, novelAuthor, episodeOrder, totalEpisodes, episodeTitle, notice, pageLabel, sourceUrl,
  panelRef, onClose
}: Props) {
  function renderActions(ids: readonly ReaderControlAction["id"][], iconOnly = false) {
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

  const aiGroupLabel = "AIで知る・作る";
  const episodeProgress = episodeOrder !== null
    ? (totalEpisodes === null ? `${episodeOrder}話目` : `全${totalEpisodes}話中 ${episodeOrder}話目`)
    : (totalEpisodes === null ? null : `全${totalEpisodes}話`);
  const navigationIds = actions
    .filter(({ id }) => id === "home" || id === "episode-previous" || id === "episode-next")
    .map(({ id }) => id);

  return (
    <ReaderFloatingPanel
      className={`reader-overlay-panel--center-menu${animateEntrance ? " reader-center-menu-entering" : ""}`}
      onClose={onClose}
      ref={panelRef}
      title="読書メニュー"
    >
      <section aria-label="読書の進み具合" className="reader-panel-card reader-panel-card--compact reader-center-menu-summary">
        <strong className="reader-center-menu-novel-title">{novelTitle}</strong>
        <p className="reader-center-menu-meta">{novelSiteName ?? "掲載サイト未取得"} <span aria-hidden="true">·</span> {novelAuthor ? `作者 ${novelAuthor}` : "作者未設定"}</p>
        <p className="reader-center-menu-episode">{episodeTitle}</p>
        <p className="reader-center-menu-progress">
          {episodeProgress ? <><span>{episodeProgress}</span> <span aria-hidden="true">·</span>{" "}</> : null}
          <span>{pageLabel} ページ</span>
        </p>
        {sourceUrl ? <a className="reader-panel-link reader-center-menu-source" href={sourceUrl} rel="noreferrer" target="_blank">{sourceUrl}</a> : null}
        <div aria-live="polite" className="reader-center-menu-notice">{notice}</div>
      </section>
      <section aria-label="表示設定" className="reader-center-menu-tools">
        {renderActions(READER_MENU_DISPLAY_BUTTONS, true)}
      </section>
      <section aria-label="移動" className="reader-center-menu-navigation">
        {renderActions(navigationIds)}
      </section>
      <section aria-label="読書ツール" className="reader-center-menu-action-groups">
        <section aria-label="読書操作" className="reader-center-menu-actions reader-center-menu-actions--reading">
          <h3 className="reader-panel-section-label reader-center-menu-group-heading">読書操作</h3>
          {renderActions(READER_MENU_READING_BUTTONS)}
        </section>
        <section aria-label={aiGroupLabel} className="reader-center-menu-actions">
          <h3 className="reader-panel-section-label reader-center-menu-group-heading">{aiGroupLabel}</h3>
          {renderActions(READER_MENU_AI_BUTTONS)}
        </section>
      </section>
    </ReaderFloatingPanel>
  );
}
