import { useState } from "react";
import type { Memo } from "./api";
import { displayMemoTitle, type memoTimeline } from "./model";

export function useMemoList(items: Memo[], timeline: ReturnType<typeof memoTimeline>, current: string | null) {
  const [state, setState] = useState<{ current: string | null; groups: string[] }>({ current, groups: [] });
  const expanded = state.current === current ? state.groups : [];
  function toggle(group: string) {
    setState({ current, groups: expanded.includes(group) ? expanded.filter((id) => id !== group) : [...expanded, group] });
  }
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
  const shown = [...visible, ...Array.from(timeline.groups.keys()).flatMap(
    (group) => expanded.includes(group) ? groups.get(group) ?? [] : []
  )];
  const all = [...visible, ...Array.from(timeline.groups.keys()).flatMap((group) => groups.get(group) ?? [])];
  return { visible, groups, all, shown, expanded, toggle, timeline };
}

export function MemoList({ list, disabled, append, onRemove, onSelect }: {
  list: ReturnType<typeof useMemoList>;
  disabled: boolean;
  append?: boolean;
  onRemove?: (items: Memo[]) => Promise<boolean>;
  onSelect: (memo: Memo) => void;
}) {
  const { visible, groups, shown, expanded, toggle, timeline } = list;
  const [selected, setSelected] = useState<string[] | null>(null);
  const chosen = shown.filter((item) => selected?.includes(item.id));

  function row(item: Memo) {
    const title = displayMemoTitle(timeline.titleFor(item));
    if (selected) {
      return (
        <label className="reader-panel-card reader-panel-card--compact memo-choice" key={item.id}>
          <input type="checkbox" disabled={disabled} checked={selected.includes(item.id)}
            onChange={(event) => setSelected(event.target.checked
              ? [...selected, item.id] : selected.filter((id) => id !== item.id))} />
          {title}
        </label>
      );
    }
    return (
      <div className="reader-panel-card reader-panel-card--compact memo-list-item" key={item.id}>
        <button className="reader-panel-link" type="button" disabled={disabled} onClick={() => onSelect(item)}>
          {title}{append ? "に追記" : ""}
        </button>
      </div>
    );
  }
  return (
    <>
      {onRemove && list.all.length > 0 && (
        <div className="reader-actions">
          {selected ? (
            <>
              <button type="button" disabled={disabled || !shown.length} onClick={() => setSelected(
                chosen.length === shown.length ? [] : shown.map(({ id }) => id)
              )}>{shown.length > 0 && chosen.length === shown.length ? "全解除" : "全選択"}</button>
              <button className="btn btn--danger" type="button" disabled={disabled || !chosen.length} onClick={async () => { if (await onRemove(chosen)) setSelected(null); }}>
                {chosen.length}件を削除
              </button>
              <button type="button" disabled={disabled} onClick={() => setSelected(null)}>キャンセル</button>
            </>
          ) : (
            <button type="button" disabled={disabled} onClick={() => setSelected([])}>複数選択</button>
          )}
        </div>
      )}
      {visible.map(row)}
      {Array.from(timeline.groups, ([group, label]) => {
        const memos = groups.get(group);
        if (!memos) return null;
        return (
          <div key={group} className="reader-panel-card reader-panel-card--compact memo-list-item">
            <button className="btn btn--tonal" type="button" aria-expanded={expanded.includes(group)} disabled={disabled}
              onClick={() => {
                if (selected && expanded.includes(group)) {
                  setSelected(selected.filter((id) => !memos.some((item) => item.id === id)));
                }
                toggle(group);
              }}>
              {expanded.includes(group) ? "▾" : "▸"} {label} {memos.length}件
            </button>
            {expanded.includes(group) && memos.map(row)}
          </div>
        );
      })}
    </>
  );
}
