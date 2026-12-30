import { useState } from "react";
import { filterNovelsByQuery } from "./search";
import type { NovelSummary } from "./types";

type Props = {
  novels: NovelSummary[];
  busyIds: Set<string>;
  onUpdate: (novelIds: string[]) => Promise<boolean>;
};

export function SavedNovelUpdates({ novels, busyIds, onUpdate }: Props) {
  const [query, setQuery] = useState("");
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const visible = filterNovelsByQuery(novels, query);
  const available = visible.filter((novel) => !busyIds.has(novel.novelId)).map((novel) => novel.novelId);
  const chosen = available.filter((id) => selected.has(id));
  const allSelected = available.length > 0 && chosen.length === available.length;

  function changeFilter(value: string) {
    setQuery(value);
    setSelected(new Set());
  }

  function toggle(id: string) {
    const next = new Set(selected);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    setSelected(next);
  }

  async function update(ids: string[]) {
    if (await onUpdate(ids)) {
      setSelected((current) => {
        const next = new Set(current);
        for (const id of ids) next.delete(id);
        return next;
      });
    }
  }

  return (
    <section className="library-maintenance-section">
      <h3>保存済み作品の更新</h3>
      {novels.length === 0 ? <p>更新できる作品はありません。</p> : (
        <>
          <p>追加話や目次の変更を確認します。変更のない話はスキップします。</p>
          <div className="library-filter-bar">
            <label className="library-filter-field">
              <span>絞り込み（{query.trim() ? `${visible.length} / ` : ""}{novels.length} 作品）</span>
              <input
                aria-label="更新する作品を絞り込む"
                type="search"
                placeholder="作品名・作者名・サイト名で絞り込み"
                value={query}
                onInput={(event) => changeFilter(event.currentTarget.value)}
              />
            </label>
            {query && <button className="btn btn--quiet" type="button" onClick={() => changeFilter("")}>絞り込みを解除</button>}
          </div>
          <div className="library-maintenance-actions">
            <button
              className="btn"
              type="button"
              disabled={!available.length}
              onClick={() => setSelected(new Set(allSelected ? [] : available))}
            >
              {allSelected ? "全解除" : "全選択"}
            </button>
            <span role="status">{chosen.length} 作品を選択中</span>
            <button className="btn btn--primary" type="button" disabled={!chosen.length} onClick={() => void update(chosen)}>
              選択した作品を更新
            </button>
          </div>
          {visible.length === 0 && <p>条件に一致する作品がありません。</p>}
          <div className="library-maintenance-list scroll-area">
            {visible.map(({ novelId, title, displayTitle, author, totalEpisodes }) => {
              const busy = busyIds.has(novelId);
              return (
                <article className="library-maintenance-row" key={novelId}>
                  <label>
                    <input
                      aria-label={`${displayTitle || title} を選択`}
                      type="checkbox"
                      checked={!busy && selected.has(novelId)}
                      disabled={busy}
                      onChange={() => toggle(novelId)}
                    />
                    <span className="library-maintenance-title">
                      <strong>{displayTitle || title}</strong>
                      <span>{author && `${author} ・ `}全{totalEpisodes}話</span>
                    </span>
                  </label>
                  <button className="btn" disabled={busy} onClick={() => void update([novelId])} type="button">
                    {busy ? "更新中..." : "更新"}
                  </button>
                </article>
              );
            })}
          </div>
        </>
      )}
    </section>
  );
}
