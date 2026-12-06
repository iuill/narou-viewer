import { createContext } from "react";

/** Only tool views opened in the reader share this navigation. Standalone dialogs keep their own frame. */
export const ReaderPanelWorkspaceContext = createContext<{
  isHome: boolean;
  showMenu: () => void;
} | null>(null);
