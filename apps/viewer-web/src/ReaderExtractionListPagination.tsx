import type { ExtractionPageInfo } from "./features/extraction/listPage";

export function ReaderExtractionListPagination({
  page, pending, onPage
}: {
  page: ExtractionPageInfo;
  pending: boolean;
  onPage: (page: number) => void;
}) {
  const count = Math.ceil(page.filteredCount / page.limit);
  if (count < 2) return null;
  const current = Math.floor(page.offset / page.limit) + 1;
  return (
    <nav className="reader-actions" aria-label="一覧のページ">
      <button type="button" disabled={pending || current <= 1} onClick={() => onPage(current - 1)}>前の50件</button>
      <span aria-live="polite">{current} / {count}ページ</span>
      <button type="button" disabled={pending || current >= count} onClick={() => onPage(current + 1)}>次の50件</button>
    </nav>
  );
}
