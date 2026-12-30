import { Fragment, type ReactNode, useState } from "react";
import { TocDisclosure } from "../../shared/TocDisclosure";
import type { TocEpisode } from "./types";

type Props = {
  episodes: TocEpisode[];
  visible: TocEpisode[];
  current: string | null;
  library?: boolean;
  children: (episode: TocEpisode) => ReactNode;
};

export function VolumeEpisodes({ episodes, visible, current, library = false, children }: Props) {
  const [expanded, setExpanded] = useState<Record<number, boolean>>({});
  if (!visible.some((entry) => entry.volumeId)) return visible.map(children);
  const readThrough = episodes.findIndex((entry) => entry.episodeIndex === current);
  const read = new Set(episodes.slice(0, Math.max(1, readThrough + 1)).map((entry) => entry.volumeId));
  const counts = new Map<number, number>();
  if (library) {
    for (const { volumeId } of episodes) {
      if (volumeId) counts.set(volumeId, (counts.get(volumeId) ?? 0) + 1);
    }
  }
  const rows: ReactNode[] = [];
  for (let i = 0; i < visible.length;) {
    const episode = visible[i++];
    const id = episode.volumeId;
    if (!id) {
      rows.push(children(episode));
      continue;
    }
    const start = i - 1;
    while (visible[i]?.volumeId === id) i++;
    const open = expanded[id] ?? read.has(id);
    const toggle = () => setExpanded((value) => ({ ...value, [id]: !open }));
    const items = open && visible.slice(start, i).map(children);
    if (library) {
      rows.push(
        <TocDisclosure key={episode.episodeIndex} title={episode.chapter || "巻名未設定"}
          meta={`全${counts.get(id)}話`} open={open} onToggle={toggle}>
          {open && <div className="toc-volume-episodes">{items}</div>}
        </TocDisclosure>
      );
    } else {
      rows.push(
        <Fragment key={episode.episodeIndex}>
          <button type="button" className="btn btn--tonal" aria-expanded={open} onClick={toggle}>
            {open ? "▾" : "▸"} {episode.chapter}
          </button>
          {items}
        </Fragment>
      );
    }
  }
  return rows;
}
