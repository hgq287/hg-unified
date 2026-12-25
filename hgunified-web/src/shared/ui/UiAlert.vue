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
      tone === 'info' && 'border-sky-200 bg-sky-50 text-sky-900',
      tone === 'success' && 'border-emerald-200 bg-emerald-50 text-emerald-900',
      tone === 'error' && 'border-rose-200 bg-rose-50 text-rose-900'
    ]"
  >
    {{ message }}
  </div>
</template>
