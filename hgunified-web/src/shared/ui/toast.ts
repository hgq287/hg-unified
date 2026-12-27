import { readonly, ref } from "vue";

export type ToastTone = "success" | "error" | "info";

export interface ToastItem {
  id: number;
  tone: ToastTone;
  message: string;
}

const items = ref<ToastItem[]>([]);
let nextId = 1;
const timers = new Map<number, ReturnType<typeof setTimeout>>();

function dismiss(id: number) {
  const timer = timers.get(id);
  if (timer) {
    clearTimeout(timer);
    timers.delete(id);
  }
  items.value = items.value.filter((item) => item.id !== id);
}

function show(message: string, tone: ToastTone = "info", durationMs = 4000): number {
  const id = nextId++;
  items.value = [...items.value, { id, tone, message }];
  if (durationMs > 0) {
    const timer = setTimeout(() => dismiss(id), durationMs);
    timers.set(id, timer);
  }
  return id;
}

function clear() {
  for (const timer of timers.values()) {
    clearTimeout(timer);
  }
  timers.clear();
  items.value = [];
}

export function useToast() {
  return {
    toasts: readonly(items),
    show,
    success: (message: string, durationMs = 3500) => show(message, "success", durationMs),
    error: (message: string, durationMs = 5000) => show(message, "error", durationMs),
    info: (message: string, durationMs = 3500) => show(message, "info", durationMs),
    dismiss,
    clear,
  };
}
