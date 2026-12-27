<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";
import { useAuthStore } from "@/features/auth/auth.store";
import UiCard from "@/shared/ui/UiCard.vue";

const auth = useAuthStore();
const { t } = useI18n();
</script>

<template>
  <div class="mx-auto flex min-h-[70vh] max-w-md items-center px-4">
    <UiCard class="w-full space-y-4 text-center">
      <p class="text-sm font-semibold tracking-wider text-slate-500 uppercase dark:text-slate-400">
        {{ t("notFound.code") }}
      </p>
      <h1 class="text-2xl font-semibold text-slate-900 dark:text-slate-100">
        {{ t("notFound.title") }}
      </h1>
      <p class="text-sm text-slate-600 dark:text-slate-400">
        {{ t("notFound.description") }}
      </p>
      <div class="pt-2">
        <RouterLink
          :to="auth.isAuthenticated ? '/' : '/signin'"
          class="inline-flex items-center justify-center rounded-lg bg-slate-900 px-4 py-2 text-sm font-medium text-white transition hover:bg-slate-800 dark:bg-slate-100 dark:text-slate-900 dark:hover:bg-slate-200"
        >
          {{ auth.isAuthenticated ? t("notFound.backHome") : t("notFound.backSignIn") }}
        </RouterLink>
      </div>
    </UiCard>
  </div>
</template>
