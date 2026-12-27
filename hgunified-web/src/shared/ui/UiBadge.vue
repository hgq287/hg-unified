<script setup lang="ts">
withDefaults(
  defineProps<{
    tone?: "neutral" | "green" | "amber";
  }>(),
  { tone: "neutral" }
);
</script>

<template>
  <span
    :class="[
      'inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium',
      tone === 'neutral' && 'bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-300',
      tone === 'green' &&
        'bg-emerald-100 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-200',
      tone === 'amber' && 'bg-amber-100 text-amber-800 dark:bg-amber-950 dark:text-amber-200',
    ]"
  >
    <slot />
  </span>
</template>
