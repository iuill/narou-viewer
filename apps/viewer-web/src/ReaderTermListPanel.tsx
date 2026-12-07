import { useMemo, useState } from "react";
import { ReaderExtractionControls } from "./ReaderExtractionControls";
import { ReaderExtractionListPagination, useExtractionListPage } from "./ReaderExtractionListPagination";
import { ReaderExtractionJobs } from "./ReaderExtractionJobs";
import type { ExtractionGenerationStrategy, ExtractionJobSummary } from "./features/extraction/types";
import type { TermCategory, TermsResponse } from "./features/terms/types";

type Props = {
  initialCategory?: "all" | "place";
  activeJobs: ExtractionJobSummary[];
  canClear: boolean;
  canGenerate: boolean;
  completedJobs: ExtractionJobSummary[];
  controllingJobId: string | null;
  data: TermsResponse | null;
  defaultUpToEpisodeIndex: string | null;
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
  initialCategory = "all",
  canClear,
  canGenerate,
  completedJobs,
  controllingJobId,
  data,
  defaultUpToEpisodeIndex,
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
  const [selectedCategory, setSelectedCategory] = useState<"all" | TermCategory>(initialCategory);
  const displayedBoundary =
    data?.status === "partial"
      ? (data.processedUpToEpisodeIndex ?? data.upToEpisodeIndex)
      : (data?.upToEpisodeIndex ?? null);
  const visibleTerms = useMemo(() => {
    if (data?.status !== "ready" && data?.status !== "partial") {
      return [];
    }
    return data.terms.filter((term) => selectedCategory === "all" || term.category === selectedCategory);
  }, [data, selectedCategory]);
  const page = useExtractionListPage(visibleTerms.length, `${displayedBoundary ?? ""}:${selectedCategory}`);
  return (
    <>
      <p className="message">{displayedBoundary
          ? `第${formatEpisodeOrderLabel(displayedBoundary)}話時点の用語です。`
          : defaultUpToEpisodeIndex === null && !includeCurrentEpisode
            ? "第1話より前には生成対象がありません。"
          : "抽出済みの用語を表示します。"}</p>
      {error ? <p className="message error">{error}</p> : null}
      {notice ? <p className="message">{notice}</p> : null}
      <ReaderExtractionControls
        canClear={canClear}
        canGenerate={canGenerate}
        defaultUpToEpisodeIndex={defaultUpToEpisodeIndex}
        isClearing={isClearing}
        isSubmitting={isSubmitting}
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
        data.terms.length > 0 ? (
          <section className="reader-term-list">
            <div className="panel-header compact reader-extraction-list-header">
              <div>
                <h3>一覧</h3>
                <p className="reader-extraction-list-summary">
                  <span>第{formatEpisodeOrderLabel(displayedBoundary ?? data.upToEpisodeIndex)}話時点</span>
                  <span>用語 {visibleTerms.length} of {data.terms.length}</span>
                  {page.count > 1 ? <span>{page.start + 1}〜{page.end}件を表示</span> : null}
                </p>
              </div>
              <label className="reader-extraction-filter">
                <span>カテゴリ</span>
                <select
                  onChange={(event) => setSelectedCategory(event.target.value as "all" | TermCategory)}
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
            <ReaderExtractionListPagination page={page} />
            {visibleTerms.length > 0 ? (
              <div className="reader-term-cards">
                {visibleTerms.slice(page.start, page.end).map((term) => (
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
      ) : !isLoading && (defaultUpToEpisodeIndex === null || data?.status === "not_generated") ? (
        <p className="reader-panel-card reader-panel-card--compact">
          {defaultUpToEpisodeIndex === null && !includeCurrentEpisode
            ? "「現在話を含む」を有効にすると第1話を生成できます。"
            : "用語一覧はまだ生成されていません。"}
        </p>
      ) : null}
    </>
  );
}
