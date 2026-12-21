import { createContext, useContext } from "react";
import type { TocEpisode } from "./types";

export function previousVolumeEnd(episodes: TocEpisode[], current: number): number {
  const id = episodes[current]?.volumeId;
  if (!id) return -1;
  return episodes.findIndex((episode) => episode.volumeId === id) - 1;
}

export const VolumeBoundaryContext = createContext<{
  selected: boolean;
  available: boolean;
  select: (previous: boolean) => void;
  label: (index: string) => string;
  boundary: string | null;
} | null>(null);

export function resolveSpoilerBoundary(
  episodeLabel: string | null,
  needsCurrentEpisode: boolean,
  unavailable?: { message: string; error?: boolean }
) {
  return {
    canSubmit: episodeLabel !== null,
    message: episodeLabel !== null
      ? `第${episodeLabel}話までを参照します。`
      : needsCurrentEpisode
        ? "第1話では「現在話を含む」を有効にしてください。"
        : unavailable?.message ?? "参照できる話を確認できません。",
    ...(episodeLabel === null && !needsCurrentEpisode && unavailable?.error ? { error: true } : {})
  };
}

export function SpoilerBoundaryControl({
  boundary, disabled, includeCurrentEpisode, onChange
}: {
  boundary: ReturnType<typeof resolveSpoilerBoundary>;
  disabled?: boolean;
  includeCurrentEpisode: boolean;
  onChange: (include: boolean) => void;
}) {
  const volume = useContext(VolumeBoundaryContext);
  return (
    <div className="reader-spoiler-boundary">
      {volume ? (
        <label className="reader-character-field">
          <span>参照範囲</span>
          <select disabled={disabled} value={includeCurrentEpisode ? "current" : volume.selected ? "volume" : "previous"}
            onChange={(event) => {
              const mode = event.target.value;
              onChange(mode === "current");
              volume.select(mode === "volume");
            }}>
            <option value="previous">前話まで</option>
            <option value="volume" disabled={!volume.available}>前巻まで</option>
            <option value="current">現在話を含む</option>
          </select>
        </label>
      ) : (
      <label className="reader-extraction-boundary-toggle">
        <input checked={includeCurrentEpisode} disabled={disabled} onChange={(event) => onChange(event.target.checked)} type="checkbox" />
        <span>現在話を含む</span>
      </label>
      )}
      <p aria-live={boundary.error ? undefined : "polite"} role={boundary.error ? "alert" : undefined}>{volume?.boundary && boundary.canSubmit ? `${volume.label(volume.boundary)}までを参照します。` : boundary.message}</p>
    </div>
  );
}
