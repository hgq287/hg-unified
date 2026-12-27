<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";
import { useAuthStore } from "@/features/auth/auth.store";
import { postsApi } from "@/features/posts/posts.api";
import { apiClient } from "@/shared/api/client";
import { appConfig } from "@/shared/config/env";
import type { HealthResponse } from "@/shared/types/api";
import UiBadge from "@/shared/ui/UiBadge.vue";
import UiCard from "@/shared/ui/UiCard.vue";

const auth = useAuthStore();
const { t } = useI18n();
const health = ref<HealthResponse | null>(null);
const postCount = ref<number | null>(null);
const healthError = ref(false);

onMounted(async () => {
  try {
    const [h, postsRes] = await Promise.all([
      apiClient.request<HealthResponse>("/healthz"),
      postsApi.list({ limit: 1, offset: 0 }),
    ]);
    health.value = h;
    postCount.value = postsRes.pagination.total;
  } catch {
    healthError.value = true;
  }
});
</script>

<template>
  <div class="space-y-6">
    <div>
      <h1 class="text-2xl font-semibold text-slate-900 dark:text-slate-100">
        {{ t("dashboard.welcome", { name: auth.user?.name ?? t("dashboard.friend") }) }}
      </h1>
      <p class="mt-1 text-sm text-slate-500 dark:text-slate-400">
        {{ t("dashboard.subtitle") }}
      </p>
    </div>

    <div class="grid gap-4 sm:grid-cols-3">
      <UiCard>
        <p class="text-xs font-medium tracking-wide text-slate-500 uppercase dark:text-slate-400">
          {{ t("dashboard.backendStatus") }}
        </p>
        <div class="mt-2 flex items-center gap-2">
          <UiBadge v-if="health" tone="green">{{ t("dashboard.online") }}</UiBadge>
          <UiBadge v-else-if="healthError" tone="amber">{{ t("dashboard.offline") }}</UiBadge>
          <UiBadge v-else>{{ t("dashboard.checking") }}</UiBadge>
        </div>
        <p class="mt-2 truncate text-xs text-slate-500 dark:text-slate-400">
          {{ appConfig.apiBaseUrl }}
        </p>
      </UiCard>

      <UiCard>
        <p class="text-xs font-medium tracking-wide text-slate-500 uppercase dark:text-slate-400">
          {{ t("dashboard.apiMode") }}
        </p>
        <div class="mt-2">
          <UiBadge :tone="appConfig.apiMode === 'mock' ? 'amber' : 'green'">
            {{ appConfig.apiMode === "mock" ? t("dashboard.localMock") : t("dashboard.realApi") }}
          </UiBadge>
        </div>
        <p class="mt-2 text-xs text-slate-500 dark:text-slate-400">{{ t("dashboard.modeHint") }}</p>
      </UiCard>

      <UiCard>
        <p class="text-xs font-medium tracking-wide text-slate-500 uppercase dark:text-slate-400">
          {{ t("dashboard.totalPosts") }}
        </p>
        <p class="mt-2 text-2xl font-semibold text-slate-900 dark:text-slate-100">
          {{ postCount === null ? "—" : postCount }}
        </p>
        <RouterLink
          to="/posts"
          class="mt-1 inline-block text-xs font-medium text-slate-900 underline dark:text-slate-100"
        >
          {{ t("dashboard.managePosts") }}
        </RouterLink>
      </UiCard>
    </div>
  </div>
</template>
