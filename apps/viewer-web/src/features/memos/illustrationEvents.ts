export const episodeIllustrationChangedEvent = "narou-viewer:episode-illustration-changed";

export function notifyEpisodeIllustrationChanged() {
  window.dispatchEvent(new Event(episodeIllustrationChangedEvent));
}
