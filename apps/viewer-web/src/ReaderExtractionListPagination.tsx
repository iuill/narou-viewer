import { useState } from "react";

const PAGE_SIZE = 50;

export function useExtractionListPage(total: number, scope: string) {
  const [selection, setSelection] = useState({ scope, index: 0 });
  const count = Math.ceil(total / PAGE_SIZE);
  const index = selection.scope === scope ? Math.min(selection.index, Math.max(0, count - 1)) : 0;
  return {
    index,
    count,
    start: index * PAGE_SIZE,
    end: Math.min(total, (index + 1) * PAGE_SIZE),
    change: (next: number) => setSelection({ scope, index: next })
  };
}

export function ReaderExtractionListPagination({ page }: { page: ReturnType<typeof useExtractionListPage> }) {
  if (page.count < 2) return null;
  return (
    <nav className="reader-actions" aria-label="一覧のページ">
      <button type="button" disabled={page.index === 0} onClick={() => page.change(page.index - 1)}>前の50件</button>
      <span aria-live="polite">{page.index + 1} / {page.count}ページ</span>
      <button type="button" disabled={page.index + 1 >= page.count} onClick={() => page.change(page.index + 1)}>次の50件</button>
    </nav>
  );
}
