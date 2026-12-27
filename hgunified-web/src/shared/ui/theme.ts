import { readonly, ref } from "vue";

export type ThemeMode = "light" | "dark";

const STORAGE_KEY = "hg_unified_theme";
const currentTheme = ref<ThemeMode>("light");
let initialized = false;

function readSavedTheme(): ThemeMode | null {
  try {
    const raw = globalThis.localStorage?.getItem(STORAGE_KEY);
    if (raw === "dark" || raw === "light") return raw;
  } catch {
    // Ignore storage errors in restricted environments.
  }
  return null;
}

function detectSystemTheme(): ThemeMode {
  if (typeof globalThis.matchMedia === "function") {
    return globalThis.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
  }
  return "light";
}

function applyThemeToDocument(mode: ThemeMode) {
  if (typeof document !== "undefined") {
    document.documentElement.classList.toggle("dark", mode === "dark");
  }
}

function setTheme(mode: ThemeMode) {
  currentTheme.value = mode;
  applyThemeToDocument(mode);
  try {
    globalThis.localStorage?.setItem(STORAGE_KEY, mode);
  } catch {
    // Ignore storage errors.
  }
}

function initTheme(): ThemeMode {
  if (!initialized) {
    const initial = readSavedTheme() ?? detectSystemTheme();
    currentTheme.value = initial;
    applyThemeToDocument(initial);
    initialized = true;
  }
  return currentTheme.value;
}

function toggleTheme() {
  setTheme(currentTheme.value === "dark" ? "light" : "dark");
}

function resetThemeForTests() {
  initialized = false;
  currentTheme.value = "light";
  applyThemeToDocument("light");
}

export function useTheme() {
  return {
    theme: readonly(currentTheme),
    initTheme,
    setTheme,
    toggleTheme,
    resetThemeForTests,
  };
}
