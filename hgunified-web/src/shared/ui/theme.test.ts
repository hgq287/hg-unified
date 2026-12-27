import { beforeEach, describe, expect, it } from "vitest";
import { useTheme } from "./theme";

describe("useTheme", () => {
  beforeEach(() => {
    useTheme().resetThemeForTests();
    const store = new Map<string, string>();
    Object.defineProperty(globalThis, "localStorage", {
      value: {
        getItem: (k: string) => store.get(k) ?? null,
        setItem: (k: string, v: string) => store.set(k, v),
        removeItem: (k: string) => store.delete(k),
      },
      configurable: true,
    });
  });

  it("toggles between light and dark and saves to localStorage", () => {
    const { theme, initTheme, toggleTheme } = useTheme();
    expect(initTheme()).toBe("light");
    expect(theme.value).toBe("light");

    toggleTheme();
    expect(theme.value).toBe("dark");
    expect(globalThis.localStorage.getItem("hg_unified_theme")).toBe("dark");

    toggleTheme();
    expect(theme.value).toBe("light");
    expect(globalThis.localStorage.getItem("hg_unified_theme")).toBe("light");
  });
});
