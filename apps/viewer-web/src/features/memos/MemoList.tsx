import { useState } from "react";
import type { Memo } from "./api";
import { displayMemoTitle, type memoTimeline } from "./model";

export function MemoList({ items, timeline, disabled, append, onSelect }: {
  items: Memo[];
  timeline: ReturnType<typeof memoTimeline>;
  disabled: boolean;
  append?: boolean;
  onSelect: (memo: Memo) => void;
}) {
  const visible: Memo[] = [];
  const groups = new Map<string, Memo[]>();
  for (const item of items) {
    const group = timeline.hiddenGroup(item);
    if (!group) visible.push(item);
    else {
      const list = groups.get(group) ?? [];
      list.push(item);
      groups.set(group, list);
    }
  }
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});
  function row(item: Memo) {
    return (
      <div className="reader-panel-card reader-panel-card--compact memo-list-item" key={item.id}>
        <button className="reader-panel-link" type="button" disabled={disabled} onClick={() => onSelect(item)}>
          {displayMemoTitle(timeline.titleFor(item))}{append ? "に追記" : ""}
        </button>
      </div>
    );
  }
  return (
    <>
      {visible.map(row)}
      {Array.from(timeline.groups, ([group, label]) => {
        const memos = groups.get(group);
        if (!memos) return null;
        return (
          <div key={group} className="reader-panel-card reader-panel-card--compact memo-list-item">
            <button className="btn btn--tonal" type="button" aria-expanded={!!expanded[group]} disabled={disabled}
              onClick={() => setExpanded((state) => ({ ...state, [group]: !state[group] }))}>
              {expanded[group] ? "▾" : "▸"} {label} {memos.length}件
            </button>
            {expanded[group] && memos.map(row)}
          </div>
        );
      })}
    </>
  );
}
