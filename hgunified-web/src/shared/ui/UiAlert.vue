<script setup lang="ts">
withDefaults(
  defineProps<{
    tone?: "info" | "success" | "error";
    message: string;
  }>(),
  { tone: "info" }
);
</script>

<template>
  <div
    role="alert"
    :class="[
      'rounded-lg border px-4 py-3 text-sm',
      tone === 'info' &&
        'border-sky-200 bg-sky-50 text-sky-900 dark:border-sky-800 dark:bg-sky-950 dark:text-sky-100',
      tone === 'success' &&
        'border-emerald-200 bg-emerald-50 text-emerald-900 dark:border-emerald-800 dark:bg-emerald-950 dark:text-emerald-100',
      tone === 'error' &&
        'border-rose-200 bg-rose-50 text-rose-900 dark:border-rose-800 dark:bg-rose-950 dark:text-rose-100',
    ]"
  >
    {{ message }}
  </div>
</template>
