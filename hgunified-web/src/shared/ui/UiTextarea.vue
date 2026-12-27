<script setup lang="ts">
defineProps<{
  modelValue: string;
  label: string;
  rows?: number;
  placeholder?: string;
  error?: string;
  required?: boolean;
}>();

defineEmits<{
  "update:modelValue": [value: string];
}>();
</script>

<template>
  <label class="block space-y-1.5">
    <span class="block text-sm font-medium text-slate-700 dark:text-slate-200">
      {{ label }}
      <span v-if="required" class="text-rose-600 dark:text-rose-400">*</span>
    </span>
    <textarea
      :rows="rows ?? 4"
      :value="modelValue"
      :placeholder="placeholder"
      :class="[
        'w-full rounded-lg border bg-white px-3 py-2 text-sm text-slate-900 outline-none transition dark:bg-slate-950 dark:text-slate-100 dark:placeholder:text-slate-500',
        error
          ? 'border-rose-400 focus:border-rose-500 focus:ring-2 focus:ring-rose-100 dark:border-rose-500 dark:focus:ring-rose-950'
          : 'border-slate-300 focus:border-slate-900 focus:ring-2 focus:ring-slate-200 dark:border-slate-700 dark:focus:border-slate-300 dark:focus:ring-slate-800',
      ]"
      @input="$emit('update:modelValue', ($event.target as HTMLTextAreaElement).value)"
    />
    <p v-if="error" class="text-xs text-rose-600 dark:text-rose-400">{{ error }}</p>
  </label>
</template>
