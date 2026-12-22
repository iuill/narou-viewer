import { Fragment, type ReactNode, useState } from "react";
import type { TocEpisode } from "./types";

type Props = {
  episodes: TocEpisode[];
  visible: TocEpisode[];
  current: string | null;
  children: (episode: TocEpisode) => ReactNode;
};

export function VolumeEpisodes({ episodes, visible, current, children }: Props) {
  const [expanded, setExpanded] = useState<Record<number, boolean>>({});
  if (!visible.some((entry) => entry.volumeId)) return visible.map(children);
  const readThrough = episodes.findIndex((entry) => entry.episodeIndex === current);
  const read = new Set(episodes.slice(0, Math.max(1, readThrough + 1)).map((entry) => entry.volumeId));
  return visible.map((episode, i) => {
    const id = episode.volumeId;
    if (!id) return children(episode);
    const open = expanded[id] ?? read.has(id);
    return (
      <Fragment key={episode.episodeIndex}>
        {visible[i - 1]?.volumeId !== id && (
          <button type="button" className="btn btn--tonal" aria-expanded={open}
            onClick={() => setExpanded((value) => ({ ...value, [id]: !open }))}>
            {open ? "▾" : "▸"} {episode.chapter}
          </button>
        )}
        {open && children(episode)}
      </Fragment>
    );
  });
}
