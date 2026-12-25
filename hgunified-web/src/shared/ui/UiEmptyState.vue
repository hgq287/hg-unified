<script setup lang="ts">
defineProps<{
  title: string;
  description: string;
}>();
</script>

<template>
  <div class="rounded-xl border border-dashed border-slate-300 bg-white px-6 py-10 text-center">
    <h3 class="text-sm font-semibold text-slate-900">{{ title }}</h3>
    <p class="mt-1 text-sm text-slate-500">{{ description }}</p>
    <div v-if="$slots.default" class="mt-4">
      <slot />
    </div>
  </div>
</template>
