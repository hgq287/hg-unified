<script setup lang="ts">
import { useToast } from "./toast";

const { toasts, dismiss } = useToast();
</script>

<template>
  <div
    aria-live="polite"
    aria-atomic="false"
    class="pointer-events-none fixed right-4 bottom-4 z-50 flex w-full max-w-sm flex-col gap-2"
  >
    <div
      v-for="item in toasts"
      :key="item.id"
      role="status"
      :class="[
        'pointer-events-auto flex items-start justify-between gap-3 rounded-lg border px-4 py-3 text-sm shadow-lg transition',
        item.tone === 'success' &&
          'border-emerald-200 bg-emerald-50 text-emerald-900 dark:border-emerald-800 dark:bg-emerald-950 dark:text-emerald-100',
        item.tone === 'error' &&
          'border-rose-200 bg-rose-50 text-rose-900 dark:border-rose-800 dark:bg-rose-950 dark:text-rose-100',
        item.tone === 'info' &&
          'border-sky-200 bg-sky-50 text-sky-900 dark:border-sky-800 dark:bg-sky-950 dark:text-sky-100',
      ]"
    >
      <p class="leading-snug">{{ item.message }}</p>
      <button
        type="button"
        aria-label="Close notification"
        class="shrink-0 rounded px-1.5 py-0.5 text-xs font-semibold opacity-70 transition hover:opacity-100 cursor-pointer"
        @click="dismiss(item.id)"
      >
        x
      </button>
    </div>
  </div>
</template>
