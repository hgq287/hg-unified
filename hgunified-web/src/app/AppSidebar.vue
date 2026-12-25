<script setup lang="ts">
import { RouterLink, useRoute, useRouter } from "vue-router";
import { appConfig } from "@/shared/config/env";
import UiBadge from "@/shared/ui/UiBadge.vue";
import UiButton from "@/shared/ui/UiButton.vue";
import { useAuthStore } from "@/features/auth/auth.store";

const auth = useAuthStore();
const route = useRoute();
const router = useRouter();

const links = [
  { to: "/", label: "Dashboard" },
  { to: "/posts", label: "Posts" },
  { to: "/profile", label: "Profile" }
];

async function handleSignOut() {
  await auth.signOut();
  await router.push("/signin");
}
</script>

<template>
  <aside class="flex w-60 flex-col justify-between border-r border-slate-200 bg-white p-4">
    <div class="space-y-6">
      <div class="flex items-center justify-between px-2">
        <span class="text-base font-bold tracking-tight text-slate-900">hg-unified</span>
        <UiBadge :tone="appConfig.apiMode === 'mock' ? 'amber' : 'green'">
          {{ appConfig.apiMode }}
        </UiBadge>
      </div>

      <nav class="space-y-1">
        <RouterLink
          v-for="item in links"
          :key="item.to"
          :to="item.to"
          :class="[
            'block rounded-lg px-3 py-2 text-sm font-medium transition',
            route.path === item.to
              ? 'bg-slate-900 text-white'
              : 'text-slate-600 hover:bg-slate-100 hover:text-slate-900'
          ]"
        >
          {{ item.label }}
        </RouterLink>
      </nav>
    </div>

    <div class="space-y-3 border-t border-slate-200 pt-4">
      <div v-if="auth.user" class="px-2">
        <p class="truncate text-sm font-medium text-slate-900">{{ auth.user.name }}</p>
        <p class="truncate text-xs text-slate-500">{{ auth.user.email }}</p>
      </div>
      <UiButton variant="secondary" class="w-full" @click="handleSignOut">Sign out</UiButton>
    </div>
  </aside>
</template>
