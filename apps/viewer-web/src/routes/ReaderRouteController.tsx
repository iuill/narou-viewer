import { useEffect, useEffectEvent } from "react";

export type ReaderRouteControllerProps = {
  filteredNovels: Array<{ novelId: string }>;
  isInitialLoading: boolean;
  isMobileLibraryViewport: boolean;
  onClearSelection: () => void;
  onShowMobileLibraryPanel: () => void;
  selectedNovelId: string | null;
};

export function ReaderRouteController({
  filteredNovels,
  isInitialLoading,
  isMobileLibraryViewport,
  onClearSelection,
  onShowMobileLibraryPanel,
  selectedNovelId
}: ReaderRouteControllerProps) {
  const clearSelection = useEffectEvent(onClearSelection);
  const showMobileLibrary = useEffectEvent(onShowMobileLibraryPanel);

  useEffect(() => {
    if (isInitialLoading || filteredNovels.some((novel) => novel.novelId === selectedNovelId)) {
      return;
    }
    if (selectedNovelId !== null) {
      clearSelection();
    }
    if (isMobileLibraryViewport) {
      showMobileLibrary();
    }
  }, [filteredNovels, isInitialLoading, isMobileLibraryViewport, selectedNovelId]);

  return null;
}
