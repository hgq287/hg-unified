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
    <span class="block text-sm font-medium text-slate-700">
      {{ label }}
      <span v-if="required" class="text-rose-600">*</span>
    </span>
    <textarea
      :rows="rows ?? 4"
      :value="modelValue"
      :placeholder="placeholder"
      @input="$emit('update:modelValue', ($event.target as HTMLTextAreaElement).value)"
      :class="[
        'w-full rounded-lg border px-3 py-2 text-sm outline-none transition bg-white',
        error
          ? 'border-rose-400 focus:border-rose-500 focus:ring-2 focus:ring-rose-100'
          : 'border-slate-300 focus:border-slate-900 focus:ring-2 focus:ring-slate-200'
      ]"
    />
    <p v-if="error" class="text-xs text-rose-600">{{ error }}</p>
  </label>
</template>
