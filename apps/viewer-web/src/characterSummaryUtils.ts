export type EpisodeIndex = string;
export type CharacterJobStatus = "queued" | "running" | "pausing" | "paused" | "interrupted" | "canceled" | "completed" | "failed" | "incompatible";

function compareEpisodeIndex(left: EpisodeIndex, right: EpisodeIndex): number {
  return Number.parseInt(left, 10) - Number.parseInt(right, 10);
}

export function resolveCharacterSummaryRefreshTarget(input: {
  defaultUpToEpisodeOrder: string | null;
  requestedUpToEpisodeIndex: EpisodeIndex | null;
}): EpisodeIndex | null {
  if (input.defaultUpToEpisodeOrder === null) {
    return null;
  }

  if (input.requestedUpToEpisodeIndex === null) {
    return input.defaultUpToEpisodeOrder;
  }

  return compareEpisodeIndex(input.requestedUpToEpisodeIndex, input.defaultUpToEpisodeOrder) <= 0
    ? input.requestedUpToEpisodeIndex
    : input.defaultUpToEpisodeOrder;
}

export function isCharacterSummaryRequestAllowed(input: {
  defaultUpToEpisodeOrder: string | null;
  requestedUpToEpisodeIndex: EpisodeIndex | null;
}): boolean {
  return (
    input.defaultUpToEpisodeOrder !== null &&
    input.requestedUpToEpisodeIndex !== null &&
    compareEpisodeIndex(input.requestedUpToEpisodeIndex, "1") >= 0 &&
    compareEpisodeIndex(input.requestedUpToEpisodeIndex, input.defaultUpToEpisodeOrder) <= 0
  );
}

export function isCharacterSummaryActiveJob(status: CharacterJobStatus): boolean {
  return isCharacterSummaryProcessingJob(status) || status === "paused" || status === "interrupted";
}

export function isCharacterSummaryProcessingJob(status: CharacterJobStatus): boolean {
  return status === "queued" || status === "running" || status === "pausing";
}

export function isCharacterSummaryCompletedJob(status: CharacterJobStatus): boolean {
  return status === "completed" || status === "failed" || status === "canceled" || status === "incompatible";
}
