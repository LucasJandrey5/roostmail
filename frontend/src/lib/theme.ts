export const THEME_STORAGE_KEY = "roostmail-theme";

// Apply a saved preference before paint. Without one, CSS follows the system.
export const themeInitializationScript = `try {
  const theme = localStorage.getItem(${JSON.stringify(THEME_STORAGE_KEY)}) ?? localStorage.getItem("team-inbox-theme");
  if (theme === "light" || theme === "dark") {
    document.documentElement.dataset.theme = theme;
    try {
      localStorage.setItem(${JSON.stringify(THEME_STORAGE_KEY)}, theme);
      localStorage.removeItem("team-inbox-theme");
    } catch {}
  }
} catch {}`;
