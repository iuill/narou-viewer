import { buildEpisodeLabel, type EpisodeLike } from "./features/reader/episodeLabels";
import { resolveSpoilerBoundary, SpoilerBoundaryControl } from "./features/reader/SpoilerBoundaryControl";
import type { ExtractionGenerationStrategy } from "./features/extraction/types";

type Props = {
  canClear: boolean;
  canGenerate: boolean;
  volume?: import("./features/reader/SpoilerBoundaryControl").VolumeBoundary;
  boundaryEpisode?: EpisodeLike;
  defaultUpToEpisodeOrder: string | null;
  isClearing: boolean;
  isSubmitting: boolean;
  includeCurrentEpisode: boolean;
  onClear: () => void | Promise<void>;
  onIncludeCurrentEpisodeChange: (include: boolean) => void;
  onRequestedGenerationStrategyChange: (strategy: ExtractionGenerationStrategy) => void;
  onRequestedUpToEpisodeIndexChange: (episodeIndex: string) => void;
  onSubmit: () => void | Promise<void>;
  requestedGenerationStrategy: ExtractionGenerationStrategy;
  requestedUpToEpisodeIndex: string;
};

export const EXTRACTION_GENERATION_STRATEGY_LABELS: Record<ExtractionGenerationStrategy, string> = {
  discovery_parallel_correction: "事前発見 + 並列抽出 + 補正",
  parallel_identity: "並列抽出 + 人物・用語統合",
  serial: "順次抽出"
};

export function ReaderExtractionControls({
  canClear,
  canGenerate,
  volume,
  boundaryEpisode,
  defaultUpToEpisodeOrder,
  isClearing,
  isSubmitting,
  includeCurrentEpisode,
  onClear,
  onIncludeCurrentEpisodeChange,
  onRequestedGenerationStrategyChange,
  onRequestedUpToEpisodeIndexChange,
  onSubmit,
  requestedGenerationStrategy,
  requestedUpToEpisodeIndex
}: Props) {
  const boundary = boundaryEpisode?.volumeId
    ? { canSubmit: true, message: `${buildEpisodeLabel(boundaryEpisode)}までを参照します。` }
    : resolveSpoilerBoundary(defaultUpToEpisodeOrder, !includeCurrentEpisode && defaultUpToEpisodeOrder === null);
  return (
    <form
      className="reader-panel-card reader-panel-card--compact reader-character-form"
      onSubmit={(event) => {
        event.preventDefault();
        void onSubmit();
      }}
    >
      <SpoilerBoundaryControl
        boundary={boundary}
        disabled={isSubmitting}
        volume={volume}
        includeCurrentEpisode={includeCurrentEpisode}
        onChange={onIncludeCurrentEpisodeChange}
      />
      <label className="reader-character-field">
        <span>生成対象話数{volume && "（通算）"}</span>
        <input
          disabled={defaultUpToEpisodeOrder === null}
          inputMode="numeric"
          max={defaultUpToEpisodeOrder ?? undefined}
          min={1}
          onChange={(event) => onRequestedUpToEpisodeIndexChange(event.target.value)}
          type="number"
          value={requestedUpToEpisodeIndex}
        />
      </label>
      <label className="reader-character-field">
        <span>抽出方式</span>
        <select
          disabled={defaultUpToEpisodeOrder === null || isSubmitting}
          onChange={(event) => onRequestedGenerationStrategyChange(event.target.value as ExtractionGenerationStrategy)}
          value={requestedGenerationStrategy}
        >
          <option value="parallel_identity">{EXTRACTION_GENERATION_STRATEGY_LABELS.parallel_identity}</option>
          <option value="discovery_parallel_correction">
            {EXTRACTION_GENERATION_STRATEGY_LABELS.discovery_parallel_correction}
          </option>
          <option value="serial">{EXTRACTION_GENERATION_STRATEGY_LABELS.serial}</option>
        </select>
      </label>
      <div className="reader-character-actions">
        <button
          aria-busy={isClearing}
          className="btn btn--danger"
          disabled={!canClear || isClearing || isSubmitting}
          onClick={() => {
            if (window.confirm("保存済みの人物・用語の抽出データと履歴をクリアします。よろしいですか？")) {
              void onClear();
            }
          }}
          type="button"
        >
          {isClearing ? "クリア中..." : "生成データをクリア"}
        </button>
        <button className="btn btn--primary" aria-busy={isSubmitting} disabled={!boundary.canSubmit || !canGenerate || isSubmitting} type="submit">
          {isSubmitting ? "登録中..." : "人物と用語を抽出"}
        </button>
      </div>
    </form>
  );
}
