import { describe, expect, it } from "vitest";
import { defaultLibraryOptions, libraryFilterChoices, selectLibraryNovels } from "../src/features/library/search";
import type { NovelSummary } from "../src/features/library/types";

function novel(id: string, fields: Partial<NovelSummary> = {}): NovelSummary {
  return {
    novelId: id, fetcherWorkId: id, title: `夜の列車${id}`, author: "作者2",
    site: "syosetu", siteName: "小説家になろう", tocUrl: null, updatedAt: null,
    lastReadEpisodeIndex: null, lastReadEpisodeTitle: null, latestBookmarkEpisodeIndex: null,
    totalEpisodes: 1, bookmarkCount: 0, ...fields
  };
}

describe("ライブラリの絞り込みと並び順", () => {
  it("サイト・作者の候補を全作品からまとめ、キーワードと各絞り込みをすべて適用する", () => {
    const novels = [
      novel("1", { author: "　作者2 ", displayTitle: "旅のあと", siteName: "narou" }),
      novel("2", { author: "作者20", displayTitle: "旅のあと" }),
      novel("3", { site: "epub", siteName: "取り込み", displayTitle: "旅のあと" }),
      novel("4", { site: "kakuyomu", siteName: "カクヨム", author: "" }),
      novel("5", { displayTitle: "旅のあと", lastReadEpisodeIndex: "1" }),
      novel("6", { siteName: "syosetu" })
    ];
    const { librarySites, libraryAuthors } = libraryFilterChoices(novels);
    expect(new Set(librarySites)).toEqual(new Set(["小説家になろう", "カクヨム", "EPUB"]));
    expect(libraryAuthors).toEqual(["作者2", "作者20"]);
    const options = { ...defaultLibraryOptions, site: "小説家になろう", author: " 作者2 " };
    expect(selectLibraryNovels(novels, "旅　列車", { ...options, reading: "unread" })).toEqual([novels[0]]);
    expect(selectLibraryNovels(novels, "旅　列車", { ...options, reading: "read" })).toEqual([novels[4]]);
    expect(selectLibraryNovels(novels, "epub", { ...options, site: "EPUB" })).toEqual([novels[2]]);
    expect(selectLibraryNovels(novels, "", { ...options, site: "なろう" })).toEqual([]);
  });

  it("表示タイトルを優先して数字を自然順に並べ、元の活動順を維持する", () => {
    const novels = [novel("10"), novel("2"), novel("30", { displayTitle: "夜の列車1" })];
    const ids = (sort: "activity" | "title-asc" | "title-desc") =>
      selectLibraryNovels(novels, "", { ...defaultLibraryOptions, sort }).map((item) => item.novelId);
    expect(ids("title-asc")).toEqual(["30", "2", "10"]);
    expect(ids("title-desc")).toEqual(["10", "2", "30"]);
    expect(ids("activity")).toEqual(["10", "2", "30"]);
  });

  it("最終既読日はダウンロード日時と区別し、昇降どちらでも日時のない作品を元の順序で末尾に置く", () => {
    const novels = [
      novel("1", { lastReadAt: null, lastActivityAt: "2026-03-01T00:00:00Z" }),
      novel("2", { lastReadEpisodeIndex: "1", lastReadAt: "2026-02-02T08:00:00+09:00" }),
      novel("3", { lastReadEpisodeIndex: "1", lastReadAt: "invalid" }),
      novel("4", { lastReadEpisodeIndex: "1", lastReadAt: "2026-02-02T00:00:00Z" }),
      novel("5", { lastReadEpisodeIndex: "1" })
    ];
    expect(selectLibraryNovels(novels, "", { ...defaultLibraryOptions, sort: "read-desc" }))
      .toEqual([novels[3], novels[1], novels[0], novels[2], novels[4]]);
    expect(selectLibraryNovels(novels, "", { ...defaultLibraryOptions, sort: "read-asc" }))
      .toEqual([novels[1], novels[3], novels[0], novels[2], novels[4]]);
  });
});
