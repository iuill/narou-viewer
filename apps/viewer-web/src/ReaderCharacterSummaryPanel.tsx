import { ReaderExtractionControls } from "./ReaderExtractionControls";
import { ReaderExtractionListPagination } from "./ReaderExtractionListPagination";
import { ReaderExtractionJobs } from "./ReaderExtractionJobs";
import type { CharacterSummaryEntry, CharacterSummaryResponsePage } from "./features/characters/types";
import type { ExtractionListControls } from "./features/extraction/listPage";
import type { ExtractionGenerationStrategy, ExtractionJobSummary } from "./features/extraction/types";

type CharacterImportanceCategory = NonNullable<CharacterSummaryEntry["importance"]>["category"];

type CharacterSummaryResponsePageLike = Pick<
  CharacterSummaryResponsePage,
  "status" | "upToEpisodeIndex" | "processedUpToEpisodeIndex" | "characters" | "page"
>;

type Props = {
  volume?: import("./features/reader/SpoilerBoundaryControl").VolumeBoundary;
  boundaryEpisode?: import("./features/reader/episodeLabels").EpisodeLike;
  formatBoundaryLabel?: (episodeIndex: string) => string;
  defaultUpToEpisodeOrder: string | null;
  error: string | null;
  notice: string | null;
  formatEpisodeOrderLabel: (episodeIndex: string) => string;
  isLoading: boolean;
  requestedGenerationStrategy: ExtractionGenerationStrategy;
  requestedUpToEpisodeIndex: string;
  canGenerate: boolean;
  canClear: boolean;
  isSubmitting: boolean;
  isClearing: boolean;
  includeCurrentEpisode: boolean;
  data: CharacterSummaryResponsePageLike | null;
  listControls: ExtractionListControls;
  activeJobs: ExtractionJobSummary[];
  completedJobs: ExtractionJobSummary[];
  controllingJobId: string | null;
  onClear: () => void | Promise<void>;
  onControlJob: (jobId: string, action: "pause" | "resume" | "cancel") => void | Promise<void>;
  onIncludeCurrentEpisodeChange: (include: boolean) => void;
  onRequestedGenerationStrategyChange: (strategy: ExtractionGenerationStrategy) => void;
  onRequestedUpToEpisodeIndexChange: (episodeIndex: string) => void;
  onSubmit: () => void | Promise<void>;
};

const CHARACTER_CATEGORY_LABELS: Record<CharacterImportanceCategory, string> = {
  main: "メインキャラ",
  regular: "レギュラーキャラ",
  "semi-regular": "准レギュラーキャラ"
};
const CHARACTER_CATEGORY_ORDER: CharacterImportanceCategory[] = ["main", "regular", "semi-regular"];
export function ReaderCharacterSummaryPanel({
  volume,
  boundaryEpisode,
  formatBoundaryLabel,
  defaultUpToEpisodeOrder,
  error,
  notice,
  formatEpisodeOrderLabel,
  isLoading,
  requestedGenerationStrategy,
  requestedUpToEpisodeIndex,
  canGenerate,
  canClear,
  isSubmitting,
  isClearing,
  includeCurrentEpisode,
  data,
  listControls,
  activeJobs,
  completedJobs,
  controllingJobId,
  onClear,
  onControlJob,
  onIncludeCurrentEpisodeChange,
  onRequestedGenerationStrategyChange,
  onRequestedUpToEpisodeIndexChange,
  onSubmit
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
        <p role="status" className="reader-panel-card reader-panel-card--compact">人物一覧を読み込み中…</p>
      ) : null}
      {data?.status === "ready" || data?.status === "partial" ? (
        data.page.totalCount > 0 ? (
          <section className="reader-character-list">
            <div className="panel-header compact reader-extraction-list-header">
              <div>
                <h3>一覧</h3>
                <p className="reader-extraction-list-summary">
                  <span>{boundaryLabel(displayedBoundary ?? data.upToEpisodeIndex)}時点</span>
                  {!pending ? <span>人物 {data.page.filteredCount} of {data.page.totalCount}</span> : null}
                  {!pending && data.page.filteredCount > data.page.limit ? <span>{data.page.offset + 1}〜{data.page.offset + data.characters.length}件を表示</span> : null}
                </p>
              </div>
              <label className="reader-extraction-filter">
                <span>カテゴリ</span>
                <select
                  onChange={(event) => changeCategory(event.target.value)}
                  value={selectedCategory}
                >
                  <option value="all">すべて</option>
                  {CHARACTER_CATEGORY_ORDER.map((category) => (
                    <option key={category} value={category}>
                      {CHARACTER_CATEGORY_LABELS[category]}
                    </option>
                  ))}
                </select>
              </label>
            </div>
            <ReaderExtractionListPagination page={data.page} pending={pending} onPage={changePage} />
            {pending ? null : data.characters.length > 0 ? (
              <div className="reader-character-cards">
                {data.characters.map((character) => (
                  <article className="reader-panel-card reader-character-card" key={character.characterId}>
                    <header>
                      <div className="reader-character-title">
                        <strong>{character.canonicalName}</strong>
                        <span>
                          {character.fullName ?? "フルネーム未確定"}
                          {character.gender ? ` / ${character.gender}` : ""}
                        </span>
                      </div>
                      <span
                        className={`reader-panel-chip reader-character-category${
                          character.importance ? ` is-${character.importance.category}` : ""
                        }`}
                      >
                        {character.importance ? CHARACTER_CATEGORY_LABELS[character.importance.category] : "未分類"}
                      </span>
                    </header>
                    <dl>
                      <div>
                        <dt>初登場</dt>
                        <dd>{boundaryLabel(character.firstAppearanceEpisodeIndex)}</dd>
                      </div>
                      <div>
                        <dt>別名</dt>
                        <dd>{character.aliases.length > 0 ? character.aliases.join(" / ") : "なし"}</dd>
                      </div>
                      <div>
                        <dt>重要度</dt>
                        <dd>
                          {character.importance
                            ? `${CHARACTER_CATEGORY_LABELS[character.importance.category]} (${character.importance.score.toFixed(3)})`
                            : "未分類"}
                        </dd>
                      </div>
                      <div>
                        <dt>概要</dt>
                        <dd>{character.summary ?? "未取得"}</dd>
                      </div>
                      <div>
                        <dt>容姿</dt>
                        <dd>{character.appearance ?? "未取得"}</dd>
                      </div>
                      <div>
                        <dt>性格</dt>
                        <dd>{character.personality ?? "未取得"}</dd>
                      </div>
                    </dl>
                  </article>
                ))}
              </div>
            ) : (
              <>
                <p className="message">{selectedCategory === "main"
                  ? "この範囲にメインキャラとして分類された人物はいません。"
                  : "このカテゴリに一致するキャラクターはいません。"}</p>
                <div className="reader-actions">
                  <button type="button" onClick={() => changeCategory("all")}>すべての人物を表示</button>
                </div>
              </>
            )}
          </section>
        ) : (
          <p className="message">キャラクターは抽出されませんでした。必要なら対象話数を変えて再生成できます。</p>
        )
      ) : !isLoading && defaultUpToEpisodeOrder !== null && data?.status === "not_generated" ? (
        <p className="reader-panel-card reader-panel-card--compact">
          人物一覧はまだ生成されていません。
        </p>
      ) : null}
    </>
  );
}
