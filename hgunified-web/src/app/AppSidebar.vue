<script setup lang="ts">
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { setLocale, type SupportedLocale } from "@/app/i18n";
import { useAuthStore } from "@/features/auth/auth.store";
import { useTeamStore } from "@/features/teams/team.store";
import { appConfig } from "@/shared/config/env";
import { useTheme } from "@/shared/ui/theme";
import { useToast } from "@/shared/ui/toast";
import UiBadge from "@/shared/ui/UiBadge.vue";
import UiButton from "@/shared/ui/UiButton.vue";

const auth = useAuthStore();
const teamStore = useTeamStore();
const route = useRoute();
const router = useRouter();
const toast = useToast();
const { theme, toggleTheme } = useTheme();
const { t, locale } = useI18n();

const links = computed(() => [
  { to: "/", label: t("nav.dashboard") },
  { to: "/posts", label: t("nav.posts") },
  { to: "/team", label: t("nav.team") },
  { to: "/profile", label: t("nav.profile") },
  // +gen:feature-nav
]);

onMounted(async () => {
  if (auth.isAuthenticated && teamStore.teams.length === 0) {
    try {
      await teamStore.loadTeams();
    } catch {
      // Non-fatal; views will retry on demand.
    }
  }
});

function handleTeamSwitch(ev: Event) {
  const id = (ev.target as HTMLSelectElement).value;
  teamStore.selectTeam(id);
}

function switchLocale(next: SupportedLocale) {
  setLocale(next);
}

async function handleSignOut() {
  teamStore.reset();
  await auth.signOut();
  toast.info(t("auth.signedOutToast"));
  await router.push("/signin");
}
</script>

<template>
  <aside
    class="flex w-64 flex-col justify-between border-r border-slate-200 bg-white p-4 dark:border-slate-800 dark:bg-slate-900"
  >
    <div class="space-y-6">
      <div class="flex items-center justify-between px-2">
        <span class="text-base font-bold tracking-tight text-slate-900 dark:text-slate-100">
          hg-unified
        </span>
        <UiBadge :tone="appConfig.apiMode === 'mock' ? 'amber' : 'green'">
          {{ appConfig.apiMode }}
        </UiBadge>
      </div>

      <div v-if="teamStore.teams.length > 0" class="px-1">
        <label class="mb-1 block text-xs font-medium text-slate-500 dark:text-slate-400">
          {{ t("teams.activeTeam") }}
        </label>
        <select
          :value="teamStore.activeTeam?.id ?? ''"
          class="w-full rounded-lg border border-slate-200 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-800 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-100"
          @change="handleTeamSwitch"
        >
          <option v-for="team in teamStore.teams" :key="team.id" :value="team.id">
            {{ team.name }} ({{ team.role }})
          </option>
        </select>
      </div>

      <nav class="space-y-1">
        <RouterLink
          v-for="item in links"
          :key="item.to"
          :to="item.to"
          :class="[
            'block rounded-lg px-3 py-2 text-sm font-medium transition',
            route.path === item.to
              ? 'bg-slate-900 text-white dark:bg-slate-100 dark:text-slate-900'
              : 'text-slate-600 hover:bg-slate-100 hover:text-slate-900 dark:text-slate-300 dark:hover:bg-slate-800 dark:hover:text-white',
          ]"
        >
          {{ item.label }}
        </RouterLink>
      </nav>
    </div>

    <div class="space-y-3 border-t border-slate-200 pt-4 dark:border-slate-800">
      <div class="flex items-center justify-between gap-2 px-1">
        <button
          type="button"
          class="rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs font-medium text-slate-700 transition hover:bg-slate-100 cursor-pointer dark:border-slate-700 dark:text-slate-200 dark:hover:bg-slate-800"
          @click="toggleTheme"
        >
          {{ theme === "dark" ? t("nav.lightMode") : t("nav.darkMode") }}
        </button>

        <div
          class="inline-flex rounded-lg border border-slate-200 p-0.5 text-xs dark:border-slate-700"
          :aria-label="t('nav.language')"
        >
          <button
            type="button"
            :class="[
              'rounded-md px-2 py-1 font-medium transition cursor-pointer',
              locale === 'en'
                ? 'bg-slate-900 text-white dark:bg-slate-100 dark:text-slate-900'
                : 'text-slate-600 hover:text-slate-900 dark:text-slate-400 dark:hover:text-white',
            ]"
            @click="switchLocale('en')"
          >
            EN
          </button>
          <button
            type="button"
            :class="[
              'rounded-md px-2 py-1 font-medium transition cursor-pointer',
              locale === 'vi'
                ? 'bg-slate-900 text-white dark:bg-slate-100 dark:text-slate-900'
                : 'text-slate-600 hover:text-slate-900 dark:text-slate-400 dark:hover:text-white',
            ]"
            @click="switchLocale('vi')"
          >
            VI
          </button>
        </div>
      </div>

      <div v-if="auth.user" class="flex items-center gap-2.5 px-2">
        <img
          v-if="auth.user.avatar_url"
          :src="auth.user.avatar_url"
          alt="User avatar"
          class="h-8 w-8 shrink-0 rounded-full border border-slate-200 object-cover dark:border-slate-700"
        />
        <div
          v-else
          class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-slate-200 text-xs font-semibold text-slate-700 dark:bg-slate-800 dark:text-slate-200"
        >
          {{ (auth.user.name || "?").slice(0, 1).toUpperCase() }}
        </div>
        <div class="min-w-0">
          <div class="flex items-center gap-1.5">
            <p class="truncate text-sm font-medium text-slate-900 dark:text-slate-100">
              {{ auth.user.name }}
            </p>
            <UiBadge v-if="auth.user.role === 'admin'" tone="amber">admin</UiBadge>
          </div>
          <p class="truncate text-xs text-slate-500 dark:text-slate-400">{{ auth.user.email }}</p>
        </div>
      </div>
      <UiButton variant="secondary" class="w-full" @click="handleSignOut">
        {{ t("nav.signOut") }}
      </UiButton>
    </div>
  </aside>
</template>
