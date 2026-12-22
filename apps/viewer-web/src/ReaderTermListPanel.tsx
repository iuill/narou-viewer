import { ReaderExtractionControls } from "./ReaderExtractionControls";
import { ReaderExtractionListPagination } from "./ReaderExtractionListPagination";
import { ReaderExtractionJobs } from "./ReaderExtractionJobs";
import type { ExtractionListControls } from "./features/extraction/listPage";
import type { ExtractionGenerationStrategy, ExtractionJobSummary } from "./features/extraction/types";
import type { TermCategory, TermsResponsePage } from "./features/terms/types";

type Props = {
  listControls: ExtractionListControls;
  activeJobs: ExtractionJobSummary[];
  canClear: boolean;
  canGenerate: boolean;
  completedJobs: ExtractionJobSummary[];
  controllingJobId: string | null;
  data: TermsResponsePage | null;
  volume?: import("./features/reader/SpoilerBoundaryControl").VolumeBoundary;
  boundaryEpisode?: import("./features/reader/episodeLabels").EpisodeLike;
  formatBoundaryLabel?: (episodeIndex: string) => string;
  defaultUpToEpisodeOrder: string | null;
  error: string | null;
  formatEpisodeOrderLabel: (episodeIndex: string) => string;
  isClearing: boolean;
  includeCurrentEpisode: boolean;
  isLoading: boolean;
  isSubmitting: boolean;
  notice: string | null;
  onClear: () => void | Promise<void>;
  onControlJob: (jobId: string, action: "pause" | "resume" | "cancel") => void | Promise<void>;
  onIncludeCurrentEpisodeChange: (include: boolean) => void;
  onRequestedGenerationStrategyChange: (strategy: ExtractionGenerationStrategy) => void;
  onRequestedUpToEpisodeIndexChange: (episodeIndex: string) => void;
  onSubmit: () => void | Promise<void>;
  requestedGenerationStrategy: ExtractionGenerationStrategy;
  requestedUpToEpisodeIndex: string;
};

const CATEGORY_LABELS: Record<TermCategory, string> = {
  organization: "組織",
  place: "場所",
  item: "物品",
  skill: "技能",
  race: "種族",
  event: "出来事",
  other: "その他",
};
const CATEGORY_ORDER: TermCategory[] = ["organization", "place", "item", "skill", "race", "event", "other"];

export function ReaderTermListPanel({
  activeJobs,
  listControls,
  canClear,
  canGenerate,
  completedJobs,
  controllingJobId,
  data,
  volume,
  boundaryEpisode,
  formatBoundaryLabel,
  defaultUpToEpisodeOrder,
  error,
  formatEpisodeOrderLabel,
  isClearing,
  includeCurrentEpisode,
  isLoading,
  isSubmitting,
  notice,
  onClear,
  onControlJob,
  onIncludeCurrentEpisodeChange,
  onRequestedGenerationStrategyChange,
  onRequestedUpToEpisodeIndexChange,
  onSubmit,
  requestedGenerationStrategy,
  requestedUpToEpisodeIndex,
}: Props) {
  const { category: selectedCategory, pending, changeCategory, changePage } = listControls;
  const boundaryLabel = formatBoundaryLabel ?? ((index: string) => `第${formatEpisodeOrderLabel(index)}話`);
  const displayedBoundary =
    data?.status === "partial"
      ? (data.processedUpToEpisodeIndex ?? data.upToEpisodeIndex)
      : (data?.upToEpisodeIndex ?? null);
  return (
    <>
      {error ? <p className="message error">{error}</p> : null}
      {notice ? <p className="message">{notice}</p> : null}
      <ReaderExtractionControls
        canClear={canClear}
        canGenerate={canGenerate}
        boundaryEpisode={boundaryEpisode}
        defaultUpToEpisodeOrder={defaultUpToEpisodeOrder}
        isClearing={isClearing}
        isSubmitting={isSubmitting}
        volume={volume}
        includeCurrentEpisode={includeCurrentEpisode}
        onClear={onClear}
        onIncludeCurrentEpisodeChange={onIncludeCurrentEpisodeChange}
        onRequestedGenerationStrategyChange={onRequestedGenerationStrategyChange}
        onRequestedUpToEpisodeIndexChange={onRequestedUpToEpisodeIndexChange}
        onSubmit={onSubmit}
        requestedGenerationStrategy={requestedGenerationStrategy}
        requestedUpToEpisodeIndex={requestedUpToEpisodeIndex}
      />
      <ReaderExtractionJobs
        activeJobs={activeJobs}
        completedJobs={completedJobs}
        controllingJobId={controllingJobId}
        formatEpisodeOrderLabel={formatEpisodeOrderLabel}
        onControlJob={onControlJob}
      />
      {isLoading ? (
        <p role="status" className="reader-panel-card reader-panel-card--compact">用語一覧を読み込み中…</p>
      ) : null}
      {data?.status === "ready" || data?.status === "partial" ? (
        data.page.totalCount > 0 ? (
          <section className="reader-term-list">
            <div className="panel-header compact reader-extraction-list-header">
              <div>
                <h3>一覧</h3>
                <p className="reader-extraction-list-summary">
                  <span>{boundaryLabel(displayedBoundary ?? data.upToEpisodeIndex)}時点</span>
                  {!pending ? <span>用語 {data.page.filteredCount} of {data.page.totalCount}</span> : null}
                  {!pending && data.page.filteredCount > data.page.limit ? <span>{data.page.offset + 1}〜{data.page.offset + data.terms.length}件を表示</span> : null}
                </p>
              </div>
              <label className="reader-extraction-filter">
                <span>カテゴリ</span>
                <select
                  onChange={(event) => changeCategory(event.target.value)}
                  value={selectedCategory}
                >
                  <option value="all">すべて</option>
                  {CATEGORY_ORDER.map((category) => (
                    <option key={category} value={category}>
                      {CATEGORY_LABELS[category]}
                    </option>
                  ))}
                </select>
              </label>
            </div>
            <ReaderExtractionListPagination page={data.page} pending={pending} onPage={changePage} />
            {pending ? null : data.terms.length > 0 ? (
              <div className="reader-term-cards">
                {data.terms.map((term) => (
                  <article
                    className="reader-panel-card reader-term-card"
                    key={term.term}
                  >
                    <header>
                      <div className="reader-term-title">
                        <strong>{term.term}</strong>
                        {term.reading ? <span>{term.reading}</span> : null}
                      </div>
                      <span
                        className={`reader-panel-chip reader-term-category is-${term.category}`}
                      >
                        {CATEGORY_LABELS[term.category]}
                      </span>
                    </header>
                    <p>{term.description}</p>
                  </article>
                ))}
              </div>
            ) : (
              <p className="message">このカテゴリに一致する用語はありません。</p>
            )}
          </section>
        ) : (
          <p className="reader-panel-card reader-panel-card--compact">
            この話数までに表示できる固有用語はありません。
          </p>
        )
      ) : !isLoading && defaultUpToEpisodeOrder !== null && data?.status === "not_generated" ? (
        <p className="reader-panel-card reader-panel-card--compact">
          用語一覧はまだ生成されていません。
        </p>
      ) : null}
    </>
  );
}
