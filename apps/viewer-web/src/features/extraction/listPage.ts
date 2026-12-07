export type ExtractionListRequest = {
  category: string;
  page: number;
};

export type ExtractionPageInfo = {
  totalCount: number;
  filteredCount: number;
  offset: number;
  limit: number;
};

export type ExtractionListControls = {
  category: string;
  pending: boolean;
  changeCategory: (category: string) => void;
  changePage: (page: number) => void;
};
