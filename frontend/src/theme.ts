// The color theme of the window: violet, or green or amber, the phosphor colors of old
// terminals. It is a preference of this window only, kept in the webview's local storage;
// when that storage cannot be used, the window starts in violet.

export const themes = ["violet", "green", "amber"] as const;

export type Theme = (typeof themes)[number];

const storageKey = "hopdeck.theme";

/** The theme picked last on this computer, or violet. */
export function savedTheme(): Theme {
  try {
    const value = window.localStorage.getItem(storageKey);
    return themes.find((theme) => theme === value) ?? "violet";
  } catch {
    return "violet";
  }
}

/** Paints the window in the theme; styles.css holds the colors of each one. */
export function showTheme(theme: Theme): void {
  if (theme === "violet") {
    delete document.documentElement.dataset.theme;
  } else {
    document.documentElement.dataset.theme = theme;
  }
}

/** Paints the window in the theme and keeps it for the next start. */
export function saveTheme(theme: Theme): void {
  showTheme(theme);
  try {
    window.localStorage.setItem(storageKey, theme);
  } catch {
    // The theme still changes for this session.
  }
}

/** The theme after this one, in a loop. */
export function nextTheme(theme: Theme): Theme {
  return themes[(themes.indexOf(theme) + 1) % themes.length];
}
