import { BookmarkActions } from "./BookmarkActions";
import { useTabs } from "./shared/ui";
import { TocDisclosure } from "./shared/TocDisclosure";
import { isTocEpisodeFetched } from "./features/reader/tocEpisodeAvailability";
import { MemoDialog } from "./features/memos/MemoDialog";
import { DisplayTitleEditor } from "./features/library/DisplayTitleEditor";
import { normalizeStoryText } from "./features/library/text";
import { VolumeEditor } from "./features/library/VolumeEditor";
import { VolumeEpisodes } from "./features/reader/VolumeEpisodes";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { formatDate } from "./shared/date";
import { ListPaginationControls } from "./ListPaginationControls";
import { PublicationPanel } from "./PublicationPanel";
import { formatBookmarkLocation } from "./features/library/bookmarkSummary";
import type { NovelSummary } from "./features/library/types";
import { buildEpisodeLabel, formatEpisodeIndexLabel, formatEpisodeReferenceLabel } from "./features/reader/episodeLabels";
import type { EpisodeDisplayReference } from "./features/reader/episodeLabels";
import type { Bookmark, TocEpisode, TocResponse } from "./features/reader/types";
import type { PublicationEntry, PublicationKind } from "./features/publications/types";

const dateOnly = new Intl.DateTimeFormat("ja-JP", { dateStyle: "medium" });

function tocDate(value: string | null) {
  if (!value) return formatDate(value);
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : <time dateTime={value} title={formatDate(value)}>{dateOnly.format(date)}</time>;
}

type Pagination = {
  currentPage: number;
  endItemNumber: number;
  startItemNumber: number;
  totalItems: number;
  totalPages: number;
};

type CurrentNovel = Pick<
  NovelSummary,
  "novelId" | "title" | "displayTitle" | "author" | "fetcherWorkId" | "fetchStatus" | "savedEpisodes" | "totalEpisodes" | "resumeEpisodeId" | "lastReadEpisodeIndex"
>;

type TocSection = "episodes" | "bookmarks" | "memos" | "info";

function StorySection({ story, onCollapse }: { story: string; onCollapse: () => void }) {
  const [open, setOpen] = useState(false);
  function toggle() {
    if (open) onCollapse();
    setOpen(!open);
  }
  return (
    <TocDisclosure title="あらすじ" meta={open ? "閉じる" : undefined} open={open} onToggle={toggle}>
      {open && <p className="novel-summary-story">{normalizeStoryText(story) || "あらすじはありません。"}</p>}
    </TocDisclosure>
  );
}

function InfoSection({ title, meta, children }: { title: string; meta?: string; children: ReactNode }) {
  const [open, setOpen] = useState(false);
  return (
    <TocDisclosure title={title} meta={meta} open={open} onToggle={() => setOpen((value) => !value)}>
      {children}
    </TocDisclosure>
  );
}

type Props = {
  currentNovel: CurrentNovel | null;
  inert?: boolean;
  isMobileLibraryViewport: boolean;
  isNovelLoading: boolean;
  publicationProps: {
    displayCoverEntryId: string;
    entries: PublicationEntry[];
    isLoading: boolean;
    savingEntryId: string | null;
    onCreateISBN: (kind: PublicationKind, isbn13: string) => Promise<boolean>;
    onSaveISBN: (entryId: string, isbn13: string) => void | Promise<void>;
    onClear: (entry: PublicationEntry) => void | Promise<void>;
    onDisable: (entry: PublicationEntry) => void | Promise<void>;
    onRedisplay: (entry: PublicationEntry) => void | Promise<void>;
    onSaveDisplayTitle?: (title: string) => Promise<boolean>;
    onSaveCover?: import("./features/publications/ManualCoverDialog").SaveCover;
    onSetDisplayCover: (entryId: string) => void | Promise<void>;
  };
  toc: TocResponse | null;
  novelsCount: number;
  latestBookmark: Bookmark | null;
  isNovelActionSubmitting: boolean;
  isResumeSubmitting: boolean;
  bookmarks: Bookmark[];
  visibleBookmarks: Bookmark[];
  pendingBookmarkId: string | null;
  isShowingAllBookmarks: boolean;
  visibleTocEpisodes: TocEpisode[];
  tocPagination: Pagination;
  episodeDisplayLookup: Map<string, EpisodeDisplayReference>;
  preferFriendlyEpisodeLabels: boolean;
  onBackToLibrary: () => void;
  onOpenEpisode: (episodeIndex: string) => void;
  onOpenLastRead: (novelId: string) => void;
  onOpenBookmark: (bookmark: Bookmark) => void;
  onResumeNovel: (novelId: string) => void | Promise<void>;
  onUpdateNovel: () => void | Promise<void>;
  onRemoveNovel: () => void | Promise<void>;
  onDeleteBookmark: (bookmarkId: string) => void | Promise<void>;
  onToggleShowingAllBookmarks: () => void;
  onVolumesChanged?: () => void;
  onTocPageChange: (page: number) => void;
};

export function TocPanel({
  currentNovel,
  inert,
  isMobileLibraryViewport,
  isNovelLoading,
  publicationProps,
  toc,
  novelsCount,
  latestBookmark,
  isNovelActionSubmitting,
  isResumeSubmitting,
  bookmarks,
  visibleBookmarks,
  pendingBookmarkId,
  isShowingAllBookmarks,
  visibleTocEpisodes,
  tocPagination,
  episodeDisplayLookup,
  preferFriendlyEpisodeLabels,
  onBackToLibrary,
  onOpenEpisode,
  onOpenLastRead,
  onOpenBookmark,
  onResumeNovel,
  onUpdateNovel,
  onRemoveNovel,
  onDeleteBookmark,
  onToggleShowingAllBookmarks,
  onVolumesChanged,
  onTocPageChange
}: Props) {
  const hasVisibleUnfetchedEpisode = visibleTocEpisodes.some(
    (tocEpisode) => tocEpisode.bodyStatus && tocEpisode.bodyStatus !== "complete"
  );
  const hasIncompleteFetchStatus = Boolean(currentNovel?.fetchStatus && currentNovel.fetchStatus !== "complete");
  const hasUnsavedEpisodes =
    typeof currentNovel?.savedEpisodes === "number" && currentNovel.savedEpisodes < currentNovel.totalEpisodes;
  const canResumeCurrentNovel = Boolean(
    currentNovel?.fetcherWorkId &&
      (currentNovel.resumeEpisodeId || hasVisibleUnfetchedEpisode || hasIncompleteFetchStatus || hasUnsavedEpisodes)
  );
  const [activeSection, setActiveSection] = useState<TocSection>("episodes");
  const tabs = useTabs(activeSection);
  const panelRef = useRef<HTMLElement>(null);
  const sectionTabsRef = useRef<HTMLDivElement>(null);
  const tocPagerTopRef = useRef<HTMLElement>(null);
  const tocPagerProps = { ...tocPagination, label: "話一覧", onPageChange: onTocPageChange };
  const currentNovelId = currentNovel?.novelId ?? null;
  const lastReadEpisodeIndex = currentNovel?.lastReadEpisodeIndex ?? null;
  const lastReadLabel = lastReadEpisodeIndex !== null
    ? formatEpisodeReferenceLabel(lastReadEpisodeIndex, episodeDisplayLookup, preferFriendlyEpisodeLabels)
    : "未読";
  const bookmarkLabel = latestBookmark
    ? formatBookmarkLocation(latestBookmark, episodeDisplayLookup, preferFriendlyEpisodeLabels)
    : "なし";
  const publicationCount = publicationProps.entries.filter(
    (entry) => entry.status !== "unknown" && entry.status !== "disabled"
  ).length;

  useEffect(() => {
    if (currentNovelId) setActiveSection("episodes");
    if (panelRef.current) panelRef.current.scrollTop = 0;
  }, [currentNovelId]);

  const titleEditor = currentNovel && publicationProps.onSaveDisplayTitle ? (
    <DisplayTitleEditor key={currentNovel.novelId} novel={currentNovel} onSave={publicationProps.onSaveDisplayTitle}
      disabled={publicationProps.isLoading || publicationProps.savingEntryId !== null} />
  ) : null;

  function renderActions() {
    if (!toc) return null;
    const volumes = toc.site === "epub" && onVolumesChanged && (
      <VolumeEditor key={toc.novelId} workId={toc.fetcherWorkId} onSaved={onVolumesChanged} />
    );
    const download = toc.site !== "epub" && (
      <>
        {canResumeCurrentNovel && (
          <button
            className="btn summary-action-button"
            disabled={isResumeSubmitting}
            onClick={() => {
              if (currentNovel) void onResumeNovel(currentNovel.novelId);
            }}
            title="保存済みの話は再取得せず、未取得または失敗した話から取得を再開します。"
            type="button"
          >
            {isResumeSubmitting ? "再開中..." : "取得を再開"}
          </button>
        )}
        <button
          className="btn summary-action-button"
          disabled={isNovelActionSubmitting || !currentNovel?.fetcherWorkId}
          onClick={() => void onUpdateNovel()}
          type="button"
        >
          {isNovelActionSubmitting ? "処理中..." : "更新"}
        </button>
      </>
    );
    const remove = (
      <button
        className="btn btn--danger summary-action-button danger"
        disabled={isNovelActionSubmitting || !currentNovel?.fetcherWorkId}
        onClick={() => void onRemoveNovel()}
        type="button"
      >
        削除
      </button>
    );

    return (
      <div className="toc-management">
        {titleEditor && (
          <div>
            <div><strong>表示タイトル</strong><p>原題　{currentNovel?.title}</p></div>
            {titleEditor}
          </div>
        )}
        {volumes && (
          <div>
            <div><strong>EPUB</strong><p>巻名や発売日、巻の順序を変更できます。</p></div>
            {volumes}
          </div>
        )}
        {download && (
          <div>
            <div><strong>ダウンロード</strong><p>新しい話と変更のあった話を取得します。</p></div>
            {download}
          </div>
        )}
        <div>
          <div><strong>作品の削除</strong><p>保存した本文や栞、作品メモも削除されます。</p></div>
          {remove}
        </div>
      </div>
    );
  }

  function sectionTab(section: TocSection, label: string, count?: number, unit = "件") {
    return (
      <button
        aria-controls={`toc-section-${section}`}
        {...tabs.tabProps(section)}
        id={`toc-section-tab-${section}`}
        onClick={() => setActiveSection(section)}
        type="button"
      >
        {label}
        {count !== undefined && <span>{count} {unit}</span>}
      </button>
    );
  }

  const publications = (
    <PublicationPanel novel={currentNovel ?? undefined} key={currentNovelId} {...publicationProps} />
  );

  return (
    <section
      className="panel toc-panel"
      ref={panelRef}
      aria-label="作品詳細"
      tabIndex={isMobileLibraryViewport ? undefined : -1}
      inert={inert}
    >
      <div className="panel-header">
        <div>
          <h2>{currentNovel?.displayTitle || currentNovel?.title || "目次"}</h2>
          <p>{currentNovel?.author || "著者未設定"}</p>
        </div>
        {isMobileLibraryViewport ? (
          <button className="btn toc-back-button" onClick={onBackToLibrary} type="button">
            ライブラリへ
          </button>
        ) : (
          <button className="icon-btn icon-btn--close toc-close-button" type="button" aria-label="作品詳細を閉じる"
            title="作品詳細を閉じる" onClick={onBackToLibrary}>×</button>
        )}
      </div>

      {toc ? (
        <div className="toc-panel-content">
          <div className="novel-summary">
            <dl>
              <div>
                <dt>最終既読</dt>
                <dd>
                  {lastReadEpisodeIndex === null ? (
                    lastReadLabel
                  ) : (
                    <button
                      aria-label={`最終既読 ${lastReadLabel}`}
                      className="summary-link-button"
                      data-episode-index={lastReadEpisodeIndex}
                      disabled={isNovelLoading || currentNovelId !== toc.novelId}
                      onClick={() => onOpenLastRead(toc.novelId)}
                      title={lastReadLabel}
                      type="button"
                    >
                      <span>{lastReadLabel}</span>
                    </button>
                  )}
                </dd>
              </div>
              <div>
                <dt>最新栞</dt>
                <dd>
                  {latestBookmark === null ? (
                    bookmarkLabel
                  ) : (
                    <button
                      aria-label={`最新栞 ${bookmarkLabel}`}
                      className="summary-link-button"
                      data-episode-index={latestBookmark.episodeIndex}
                      onClick={() => onOpenBookmark(latestBookmark)}
                      title={bookmarkLabel}
                      type="button"
                    >
                      <span>{bookmarkLabel}</span>
                    </button>
                  )}
                </dd>
              </div>
              <div>
                <dt>最終更新</dt>
                <dd>{tocDate(toc.updatedAt)}</dd>
              </div>
            </dl>
          </div>

          <div aria-label="作品詳細セクション" className="tabs toc-section-tabs" role="tablist" ref={sectionTabsRef} {...tabs.listProps}>
            {sectionTab("episodes", "目次", tocPagination.totalItems, "話")}
            {sectionTab("bookmarks", "栞", bookmarks.length)}
            {sectionTab("memos", "作品メモ")}
            {sectionTab("info", "作品情報")}
          </div>

          {activeSection === "memos" && (
            <section aria-labelledby="toc-section-tab-memos" id="toc-section-memos" role="tabpanel">
              <MemoDialog inline episodes={toc.episodes} lastReadEpisodeIndex={lastReadEpisodeIndex}
                key={toc.novelId} novelId={toc.novelId} onClose={() => setActiveSection("episodes")} />
            </section>
          )}

          {activeSection === "episodes" ? (
          <section
            aria-labelledby="toc-section-tab-episodes"
            className="episode-block"
            id="toc-section-episodes"
            role="tabpanel"
          >
            {tocPagination.totalPages > 1 && (
              <ListPaginationControls {...tocPagerProps} navRef={tocPagerTopRef} />
            )}
            {tocPagination.totalItems === 0 ? (
              <p className="message">話データがありません。</p>
            ) : (
              <div className="toc-list">
                <VolumeEpisodes library key={toc.novelId} episodes={toc.episodes} visible={visibleTocEpisodes} current={lastReadEpisodeIndex}>
                {(tocEpisode) => {
                  const isFetched = isTocEpisodeFetched(tocEpisode);
                  const lastRead = tocEpisode.episodeIndex === lastReadEpisodeIndex;
                  const statusLabel = !isFetched
                    ? "未取得"
                    : lastRead
                      ? "最終既読"
                      : tocEpisode.updatedAt
                        ? tocDate(tocEpisode.updatedAt)
                        : "更新日未取得";

                  return (
                      <button
                        data-episode-index={tocEpisode.episodeIndex}
                        key={`${tocEpisode.episodeIndex}-${tocEpisode.contentEtag}`}
                        className={`toc-item ${lastRead ? "selected" : ""} ${isFetched ? "" : "unfetched"}`}
                        disabled={!isFetched}
                        onClick={() => onOpenEpisode(tocEpisode.episodeIndex)}
                        type="button"
                      >
                        <span className="toc-index">
                          {formatEpisodeIndexLabel(tocEpisode.episodeIndex, episodeDisplayLookup, preferFriendlyEpisodeLabels)}
                        </span>
                        <strong className="toc-title">{tocEpisode.volumeId ? tocEpisode.title : buildEpisodeLabel(tocEpisode)}</strong>
                        <span className="toc-status" title={lastRead && isFetched ? formatDate(tocEpisode.updatedAt) : undefined}>{statusLabel}</span>
                      </button>
                  );
                }}
                </VolumeEpisodes>
              </div>
            )}
            {tocPagination.totalPages > 1 ? (
              <ListPaginationControls
                {...tocPagerProps}
                ariaLabel="話一覧ページ切り替え（下部）"
                returnFocusTo={tocPagerTopRef}
              />
            ) : null}
          </section>
          ) : null}

          {activeSection === "info" && (
            <section aria-labelledby="toc-section-tab-info" className="toc-info" id="toc-section-info" key={toc.novelId} role="tabpanel">
              <StorySection story={toc.story ?? ""} onCollapse={() => sectionTabsRef.current?.scrollIntoView?.({ block: "nearest" })} />
              <InfoSection title="書籍情報" meta={`${publicationCount} 件`}>{publications}</InfoSection>
              <InfoSection title="作品管理">{renderActions()}</InfoSection>
            </section>
          )}

          {activeSection === "bookmarks" ? (
          <section
            aria-labelledby="toc-section-tab-bookmarks"
            className="bookmark-block"
            id="toc-section-bookmarks"
            role="tabpanel"
          >
            <div className="panel-header compact">
              <h3>栞</h3>
              <p>{bookmarks.length} 件</p>
            </div>
            {bookmarks.length === 0 ? (
              <p className="message">まだ栞はありません。</p>
            ) : (
              <>
                <div className="bookmark-list reader-bookmarks">
                  {visibleBookmarks.map((bookmark) => (
                    <div className="bookmark-item" data-episode-index={bookmark.episodeIndex} key={bookmark.id}>
                      <span>
                        {formatBookmarkLocation(bookmark, episodeDisplayLookup, preferFriendlyEpisodeLabels)}
                        {bookmark.label ? ` - ${bookmark.label}` : ""}
                        {` (${formatDate(bookmark.createdAt)})`}
                      </span>
                      <BookmarkActions
                        deleting={pendingBookmarkId === bookmark.id}
                        onDelete={() => void onDeleteBookmark(bookmark.id)}
                        onOpen={() => onOpenBookmark(bookmark)}
                      />
                    </div>
                  ))}
                </div>
                {bookmarks.length > 3 ? (
                  <button
                    aria-expanded={isShowingAllBookmarks}
                    className="btn btn--quiet summary-link-button bookmark-list-toggle"
                    onClick={onToggleShowingAllBookmarks}
                    type="button"
                  >
                    {isShowingAllBookmarks ? "折りたたみ" : "すべて表示"}
                  </button>
                ) : null}
              </>
            )}
          </section>
          ) : null}
        </div>
      ) : isNovelLoading ? (
        <p className="message" role="status">目次を読み込んでいます…</p>
      ) : (
        <p className="message">
          {novelsCount === 0 ? "ライブラリに作品を追加すると、ここに目次が表示されます。" : "作品を選択すると目次が表示されます。"}
        </p>
      )}
    </section>
  );
}
