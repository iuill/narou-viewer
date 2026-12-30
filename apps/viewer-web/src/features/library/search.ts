import type { NovelSummary } from "./types";

export type LibraryOptions = {
  sort: "activity" | "read-desc" | "read-asc" | "title-asc" | "title-desc";
  site: string;
  author: string;
  reading: "all" | "read" | "unread";
};

export const defaultLibraryOptions: LibraryOptions = {
  sort: "activity",
  site: "",
  author: "",
  reading: "all"
};

const japaneseOrder = new Intl.Collator("ja-JP", { numeric: true });

function librarySiteName(novel: Pick<NovelSummary, "site" | "siteName">): string {
  const site = novel.site?.trim().toLowerCase();
  if (site === "epub") return "EPUB";
  const name = novel.siteName?.trim() ?? "";
  const label = !name || name === "novel-fetcher" ? site || name : name;
  switch (label.toLowerCase()) {
    case "syosetu":
    case "narou": return "小説家になろう";
    case "kakuyomu": return "カクヨム";
    case "epub": return "EPUB";
    default: return label;
  }
}

export function libraryFilterChoices(novels: NovelSummary[]) {
  const sites = new Set<string>();
  const authors = new Set<string>();
  for (const novel of novels) {
    const site = librarySiteName(novel);
    const author = novel.author?.trim();
    if (site) sites.add(site);
    if (author) authors.add(author);
  }
  return {
    librarySites: [...sites].sort(japaneseOrder.compare),
    libraryAuthors: [...authors].sort(japaneseOrder.compare)
  };
}

function normalizeSearchText(value: string): string {
  return value.normalize("NFKC").toLocaleLowerCase("ja-JP").replace(/\s+/g, " ").trim();
}

export function filterNovelsByQuery<
  TNovel extends Pick<NovelSummary, "title" | "displayTitle" | "author" | "site" | "siteName" | "tocUrl">
>(novels: TNovel[], query: string): TNovel[] {
  const keywords = normalizeSearchText(query)
    .split(" ")
    .filter((keyword) => keyword.length > 0);

  if (keywords.length === 0) {
    return novels;
  }

  return novels.filter((novel) => {
    const haystack = normalizeSearchText([
      novel.title, novel.displayTitle, novel.author, novel.siteName, librarySiteName(novel), novel.tocUrl
    ].join(" "));
    return keywords.every((keyword) => haystack.includes(keyword));
  });
}

export function selectLibraryNovels(novels: NovelSummary[], query: string, options: LibraryOptions): NovelSummary[] {
  const author = options.author.trim();
  const matches = filterNovelsByQuery(novels, query);
  const filtered = options.site || author || options.reading !== "all" ? matches.filter((novel) => {
    if (options.site && librarySiteName(novel) !== options.site) return false;
    if (author && novel.author?.trim() !== author) return false;
    const unread = (novel.lastReadEpisodeIndex ?? null) === null;
    return options.reading === "all" || (options.reading === "unread" ? unread : !unread);
  }) : matches;

  // 一覧 API と読書位置同期が保つ活動順は、同順位の作品の順序にも使う。
  if (options.sort === "activity") return filtered;
  if (options.sort === "title-asc" || options.sort === "title-desc") {
    const direction = options.sort === "title-asc" ? 1 : -1;
    return [...filtered].sort((left, right) =>
      direction * japaneseOrder.compare(left.displayTitle || left.title, right.displayTitle || right.title)
    );
  }

  const direction = options.sort === "read-asc" ? 1 : -1;
  return filtered
    .map((novel) => ({ novel, time: Date.parse(novel.lastReadAt ?? "") }))
    .sort((left, right) => {
      if (Number.isNaN(left.time)) return Number.isNaN(right.time) ? 0 : 1;
      if (Number.isNaN(right.time)) return -1;
      return direction * (left.time - right.time);
    })
    .map(({ novel }) => novel);
}
