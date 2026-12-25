<script setup lang="ts">
import { onMounted, ref } from "vue";
import { RouterLink } from "vue-router";
import { apiClient } from "@/shared/api/client";
import { appConfig } from "@/shared/config/env";
import type { HealthResponse } from "@/shared/types/api";
import UiBadge from "@/shared/ui/UiBadge.vue";
import UiCard from "@/shared/ui/UiCard.vue";
import { useAuthStore } from "@/features/auth/auth.store";
import { postsApi } from "@/features/posts/posts.api";

const auth = useAuthStore();
const health = ref<HealthResponse | null>(null);
const postCount = ref<number | null>(null);
const healthError = ref(false);

onMounted(async () => {
  try {
    const [h, postsRes] = await Promise.all([
      apiClient.request<HealthResponse>("/healthz"),
      postsApi.list({ limit: 1, offset: 0 })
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
      <h1 class="text-2xl font-semibold text-slate-900">
        Welcome back, {{ auth.user?.name ?? "friend" }}
      </h1>
      <p class="mt-1 text-sm text-slate-500">
        Quick overview of your backend connection and workspace.
      </p>
    </div>

    <div class="grid gap-4 sm:grid-cols-3">
      <UiCard>
        <p class="text-xs font-medium uppercase tracking-wide text-slate-500">Backend status</p>
        <div class="mt-2 flex items-center gap-2">
          <UiBadge v-if="health" tone="green">Online</UiBadge>
          <UiBadge v-else-if="healthError" tone="amber">Offline</UiBadge>
          <UiBadge v-else>Checking...</UiBadge>
        </div>
        <p class="mt-2 truncate text-xs text-slate-500">{{ appConfig.apiBaseUrl }}</p>
      </UiCard>

      <UiCard>
        <p class="text-xs font-medium uppercase tracking-wide text-slate-500">API mode</p>
        <div class="mt-2">
          <UiBadge :tone="appConfig.apiMode === 'mock' ? 'amber' : 'green'">
            {{ appConfig.apiMode === "mock" ? "Local Mock" : "Real Go API" }}
          </UiBadge>
        </div>
        <p class="mt-2 text-xs text-slate-500">Change via VITE_API_MODE in .env</p>
      </UiCard>

      <UiCard>
        <p class="text-xs font-medium uppercase tracking-wide text-slate-500">Total posts</p>
        <p class="mt-2 text-2xl font-semibold text-slate-900">
          {{ postCount === null ? "—" : postCount }}
        </p>
        <RouterLink to="/posts" class="mt-1 inline-block text-xs font-medium text-slate-900 underline">
          Manage posts
        </RouterLink>
      </UiCard>
    </div>
  </div>
</template>
