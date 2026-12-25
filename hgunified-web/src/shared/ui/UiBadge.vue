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
      tone === 'neutral' && 'bg-slate-100 text-slate-700',
      tone === 'green' && 'bg-emerald-100 text-emerald-800',
      tone === 'amber' && 'bg-amber-100 text-amber-800'
    ]"
  >
    <slot />
  </span>
</template>
