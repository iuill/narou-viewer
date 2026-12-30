import { useId, useState } from "react";
import type { LibraryOptions } from "./search";

const sortLabels: Record<LibraryOptions["sort"], string> = {
  activity: "標準",
  "read-desc": "最終既読 新→古",
  "read-asc": "最終既読 古→新",
  "title-asc": "作品名（昇順）",
  "title-desc": "作品名（降順）"
};
const readingLabels = { all: "すべて", unread: "未読", read: "既読" };

export type LibraryControls = {
  options: LibraryOptions;
  sites: string[];
  authors: string[];
  onChange: (options: LibraryOptions) => void;
};

type Props = LibraryControls & {
  total: number;
  count: number;
  query: string;
  onQueryChange: (value: string) => void;
  onClear: () => void;
};

export function LibraryListHeader({ total, count, query, onQueryChange, onClear, options, sites, authors, onChange }: Props) {
  const [open, setOpen] = useState(false);
  const controlsId = useId();
  const { sort, site, author, reading } = options;
  const filtered = Boolean(query.trim() || site || author || reading !== "all");
  const summary = [
    sort !== "activity" && sortLabels[sort],
    site,
    author,
    reading !== "all" && readingLabels[reading]
  ].filter(Boolean).join(" ／ ");

  return (
    <div className="library-list-header">
      <div className="panel-header">
        <h2>Library</h2>
        <p>{filtered ? `${count} / ${total} 作品` : `${total} 作品`}</p>
      </div>
      <label className="library-filter-field">
        <input
          aria-label="ライブラリ絞り込み"
          onChange={(event) => onQueryChange(event.target.value)}
          placeholder="作品名・作者など"
          title="作品名・作者名・サイト名で検索"
          type="search"
          value={query}
        />
      </label>
      <button
        className="btn library-options-button"
        type="button"
        aria-controls={controlsId}
        aria-expanded={open}
        aria-label="並び替え・絞り込み"
        title="並び替え・絞り込み"
        onClick={() => setOpen(!open)}
      >
        <svg aria-hidden="true" viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor"
          strokeWidth="1.8" strokeLinecap="round">
          <path d="M3 5h11M3 11h8M3 17h5M18 5v15m-4-4 4 4 4-4" />
        </svg>
        <span>並び替え・絞り込み</span>
      </button>
      <div className="library-options" id={controlsId} hidden={!open}>
        {open && (
          <>
            <label>並び順
              <select className="select-field" value={sort}
                onChange={(event) => onChange({ ...options, sort: event.target.value as LibraryOptions["sort"] })}>
                {Object.entries(sortLabels).map(([value, label]) => <option value={value} key={value}>{label}</option>)}
              </select>
            </label>
            <label>サイト
              <select className="select-field" value={site} onChange={(event) => onChange({ ...options, site: event.target.value })}>
                <option value="">すべて</option>
                {sites.map((name) => <option value={name} key={name}>{name}</option>)}
              </select>
            </label>
            <label>作者
              <select className="select-field" value={author} onChange={(event) => onChange({ ...options, author: event.target.value })}>
                <option value="">すべて</option>
                {authors.map((name) => <option value={name} key={name}>{name}</option>)}
              </select>
            </label>
            <label>読書状態
              <select className="select-field" value={reading}
                onChange={(event) => onChange({ ...options, reading: event.target.value as LibraryOptions["reading"] })}>
                {Object.entries(readingLabels).map(([value, label]) => <option value={value} key={value}>{label}</option>)}
              </select>
            </label>
          </>
        )}
      </div>
      {(filtered || (!open && summary)) && (
        <div className="library-options-summary">
          {!open && summary && <span>{summary}</span>}
          {filtered && <button className="btn btn--quiet filter-clear-button" onClick={onClear} type="button">絞り込みを解除</button>}
        </div>
      )}
    </div>
  );
}
