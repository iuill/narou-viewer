import type { RefObject } from "react";

type Props = {
  label: string;
  ariaLabel?: string;
  currentPage: number;
  totalPages: number;
  totalItems: number;
  startItemNumber: number;
  endItemNumber: number;
  navRef?: RefObject<HTMLElement | null>;
  returnFocusTo?: RefObject<HTMLElement | null>;
  onPageChange: (page: number) => void;
};

export function ListPaginationControls({
  label,
  ariaLabel,
  currentPage,
  totalPages,
  totalItems,
  startItemNumber,
  endItemNumber,
  navRef,
  returnFocusTo,
  onPageChange
}: Props) {
  if (totalItems === 0) {
    return null;
  }

  function changePage(page: number) {
    onPageChange(page);
    returnFocusTo?.current?.focus({ preventScroll: true });
    returnFocusTo?.current?.scrollIntoView({ block: "start" });
  }

  return (
    <nav aria-label={ariaLabel ?? `${label}ページ切り替え`} className="list-pagination" ref={navRef} tabIndex={navRef ? -1 : undefined}>
      <p className="list-pagination-summary">
        {startItemNumber}-{endItemNumber} / {totalItems} 件
      </p>
      <div className="list-pagination-controls">
        <button className="btn list-pagination-prev" disabled={currentPage <= 1} onClick={() => changePage(currentPage - 1)} type="button">
          前へ
        </button>
        <span>
          {currentPage} / {totalPages} ページ
        </span>
        <button className="btn list-pagination-next" disabled={currentPage >= totalPages} onClick={() => changePage(currentPage + 1)} type="button">
          次へ
        </button>
      </div>
    </nav>
  );
}
