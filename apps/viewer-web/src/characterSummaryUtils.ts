export type CharacterJobStatus = "queued" | "running" | "pausing" | "paused" | "interrupted" | "canceled" | "completed" | "failed" | "incompatible";

function compareEpisodeOrder(left: string, right: string): number {
  return Number.parseInt(left, 10) - Number.parseInt(right, 10);
}

export function resolveCharacterSummaryRefreshTarget(input: {
  defaultUpToEpisodeOrder: string | null;
  requestedUpToEpisodeOrder: string | null;
}): string | null {
  if (input.defaultUpToEpisodeOrder === null) {
    return null;
  }

  if (input.requestedUpToEpisodeOrder === null) {
    return input.defaultUpToEpisodeOrder;
  }

  return compareEpisodeOrder(input.requestedUpToEpisodeOrder, input.defaultUpToEpisodeOrder) <= 0
    ? input.requestedUpToEpisodeOrder
    : input.defaultUpToEpisodeOrder;
}

export function isCharacterSummaryRequestAllowed(input: {
  defaultUpToEpisodeOrder: string | null;
  requestedUpToEpisodeOrder: string | null;
}): boolean {
  return (
    input.defaultUpToEpisodeOrder !== null &&
    input.requestedUpToEpisodeOrder !== null &&
    compareEpisodeOrder(input.requestedUpToEpisodeOrder, "1") >= 0 &&
    compareEpisodeOrder(input.requestedUpToEpisodeOrder, input.defaultUpToEpisodeOrder) <= 0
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
