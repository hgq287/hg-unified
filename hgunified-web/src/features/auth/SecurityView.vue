<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { useRouter } from "vue-router";
import { ApiError } from "@/shared/api/client";
import type { Session } from "@/shared/types/api";
import { useToast } from "@/shared/ui/toast";
import UiAlert from "@/shared/ui/UiAlert.vue";
import UiBadge from "@/shared/ui/UiBadge.vue";
import UiButton from "@/shared/ui/UiButton.vue";
import UiCard from "@/shared/ui/UiCard.vue";
import UiEmptyState from "@/shared/ui/UiEmptyState.vue";
import { authApi } from "./auth.api";
import { useAuthStore } from "./auth.store";

const auth = useAuthStore();
const router = useRouter();
const toast = useToast();
const { t } = useI18n();

const sessions = ref<Session[]>([]);
const loading = ref(false);
const resending = ref(false);
const errorMsg = ref("");

async function loadSessions() {
  loading.value = true;
  errorMsg.value = "";
  try {
    sessions.value = await authApi.listSessions();
  } catch (e) {
    errorMsg.value = e instanceof ApiError ? e.message : t("auth.unreachableError");
  } finally {
    loading.value = false;
  }
}

async function handleRevoke(session: Session) {
  try {
    await authApi.revokeSession(session.id);
    if (session.current) {
      await auth.signOut();
      await router.push("/signin");
      return;
    }
    toast.success(t("security.sessionRevoked"));
    await loadSessions();
  } catch (e) {
    toast.error(e instanceof ApiError ? e.message : t("auth.unreachableError"));
  }
}

async function handleRevokeOthers() {
  try {
    await authApi.revokeOtherSessions();
    toast.success(t("security.othersRevoked"));
    await loadSessions();
  } catch (e) {
    toast.error(e instanceof ApiError ? e.message : t("auth.unreachableError"));
  }
}

async function handleResendVerification() {
  resending.value = true;
  try {
    const msg = await authApi.resendVerificationEmail();
    toast.success(msg);
  } catch (e) {
    toast.error(e instanceof ApiError ? e.message : t("auth.unreachableError"));
  } finally {
    resending.value = false;
  }
}

onMounted(() => {
  void loadSessions();
});
</script>

<template>
  <div class="space-y-6">
    <div>
      <h1 class="text-2xl font-semibold text-slate-900 dark:text-slate-100">
        {{ t("security.title") }}
      </h1>
      <p class="mt-1 text-sm text-slate-500 dark:text-slate-400">
        {{ t("security.subtitle") }}
      </p>
    </div>

    <UiCard v-if="auth.user" class="flex flex-wrap items-center justify-between gap-4">
      <div class="space-y-1">
        <div class="flex items-center gap-2">
          <h2 class="text-base font-medium text-slate-900 dark:text-slate-100">
            {{ t("security.emailStatus") }}
          </h2>
          <UiBadge :tone="auth.user.email_verified_at ? 'green' : 'amber'">
            {{ auth.user.email_verified_at ? t("security.verified") : t("security.unverified") }}
          </UiBadge>
        </div>
        <p class="text-sm text-slate-500 dark:text-slate-400">{{ auth.user.email }}</p>
      </div>
      <UiButton
        v-if="!auth.user.email_verified_at"
        variant="secondary"
        :loading="resending"
        @click="handleResendVerification"
      >
        {{ t("security.resendVerification") }}
      </UiButton>
    </UiCard>

    <UiCard class="space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 class="text-base font-semibold text-slate-900 dark:text-slate-100">
            {{ t("security.sessionsTitle") }}
          </h2>
          <p class="text-sm text-slate-500 dark:text-slate-400">
            {{ t("security.sessionsSubtitle") }}
          </p>
        </div>
        <UiButton v-if="sessions.length > 1" variant="secondary" @click="handleRevokeOthers">
          {{ t("security.revokeOthers") }}
        </UiButton>
      </div>

      <UiAlert v-if="errorMsg" tone="error" :message="errorMsg" />

      <div v-if="loading" class="text-sm text-slate-500 dark:text-slate-400">
        {{ t("dashboard.checking") }}
      </div>

      <UiEmptyState
        v-else-if="sessions.length === 0"
        :title="t('security.noSessionsTitle')"
        :description="t('security.noSessionsDesc')"
      />

      <ul v-else class="divide-y divide-slate-200 dark:divide-slate-800">
        <li
          v-for="session in sessions"
          :key="session.id"
          class="flex flex-wrap items-center justify-between gap-3 py-3"
        >
          <div class="min-w-0 space-y-1">
            <div class="flex items-center gap-2">
              <p class="truncate text-sm font-medium text-slate-900 dark:text-slate-100">
                {{ session.user_agent || t("security.unknownDevice") }}
              </p>
              <UiBadge v-if="session.current" tone="green">
                {{ t("security.currentSession") }}
              </UiBadge>
            </div>
            <p class="text-xs text-slate-500 dark:text-slate-400">
              IP: {{ session.ip_address || "-" }} · {{ t("security.lastUsed") }}:
              {{ new Date(session.last_used_at).toLocaleString() }}
            </p>
          </div>
          <UiButton variant="secondary" @click="handleRevoke(session)">
            {{ t("nav.signOut") }}
          </UiButton>
        </li>
      </ul>
    </UiCard>
  </div>
</template>
