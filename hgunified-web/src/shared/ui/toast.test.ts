import { afterEach, describe, expect, it, vi } from "vitest";
import { useToast } from "./toast";

describe("useToast", () => {
  afterEach(() => {
    useToast().clear();
    vi.useRealTimers();
  });

  it("adds and dismisses notifications manually", () => {
    const toast = useToast();
    const id = toast.success("Saved!", 0);
    expect(toast.toasts.value).toHaveLength(1);
    expect(toast.toasts.value[0]).toMatchObject({ id, tone: "success", message: "Saved!" });

    toast.dismiss(id);
    expect(toast.toasts.value).toHaveLength(0);
  });

  it("auto-dismisses after the timeout", () => {
    vi.useFakeTimers();
    const toast = useToast();
    toast.error("Something broke", 1000);
    expect(toast.toasts.value).toHaveLength(1);

    vi.advanceTimersByTime(1000);
    expect(toast.toasts.value).toHaveLength(0);
  });
});
