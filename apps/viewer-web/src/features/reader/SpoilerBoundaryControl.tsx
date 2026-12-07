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
  return (
    <div className="reader-spoiler-boundary">
      <label className="reader-extraction-boundary-toggle">
        <input checked={includeCurrentEpisode} disabled={disabled} onChange={(event) => onChange(event.target.checked)} type="checkbox" />
        <span>現在話を含む</span>
      </label>
      <p aria-live={boundary.error ? undefined : "polite"} role={boundary.error ? "alert" : undefined}>{boundary.message}</p>
    </div>
  );
}
