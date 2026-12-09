import type { TocEpisode } from "./types";

export function isTocEpisodeFetched(episode: TocEpisode | null | undefined): episode is TocEpisode {
  return Boolean(episode && (!episode.bodyStatus || episode.bodyStatus === "complete"));
}
