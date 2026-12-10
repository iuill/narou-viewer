import type { ReaderTheme } from "./readerPreferences";

// Keep the key and accepted themes in sync with the pre-paint bootstrap in index.html.
const STORAGE_KEY = "narou-viewer.theme.v1";

export function readInitialAppTheme(): ReaderTheme {
  const theme = document.documentElement.dataset.theme;
  switch (theme) {
    case "paper":
    case "forest":
    case "ocean":
    case "midnight":
      return theme;
    default:
      return "classic";
  }
}

export function applyAppTheme(theme: ReaderTheme): (() => void) | undefined {
  const root = document.documentElement;
  root.dataset.theme = theme;
  try {
    localStorage.setItem(STORAGE_KEY, theme);
  } catch {
    // A blocked store must not prevent changing the current theme.
  }

  const syncThemeColor = () => {
    const pageColor = document.defaultView?.getComputedStyle(root).getPropertyValue("--reader-shell-bg-top").trim();
    if (pageColor) {
      document.querySelector<HTMLMetaElement>('meta[name="theme-color"]')?.setAttribute("content", pageColor);
    }
    return Boolean(pageColor);
  };
  // The production module can mount before its stylesheet is ready.
  if (!syncThemeColor() && document.readyState !== "complete") {
    window.addEventListener("load", syncThemeColor, { once: true });
    return () => window.removeEventListener("load", syncThemeColor);
  }
}
