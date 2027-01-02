<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";
import { useAuthStore } from "@/features/auth/auth.store";
import { ApiError } from "@/shared/api/client";
import UiAlert from "@/shared/ui/UiAlert.vue";
import UiButton from "@/shared/ui/UiButton.vue";
import UiCard from "@/shared/ui/UiCard.vue";
import { teamsApi } from "./teams.api";
import { useTeamStore } from "./team.store";

const route = useRoute();
const router = useRouter();
const auth = useAuthStore();
const teamStore = useTeamStore();
const { t } = useI18n();

const status = ref<"loading" | "success" | "error" | "signin">("loading");
const message = ref("");

onMounted(async () => {
  await auth.init();
  const token = typeof route.query.token === "string" ? route.query.token.trim() : "";
  if (!token) {
    status.value = "error";
    message.value = t("invites.missingToken");
    return;
  }
  if (!auth.isAuthenticated) {
    status.value = "signin";
    message.value = t("invites.signInPrompt");
    return;
  }
  try {
    const joined = await teamsApi.acceptInvite(token);
    await teamStore.loadTeams();
    teamStore.selectTeam(joined.id);
    status.value = "success";
    message.value = t("invites.accepted", { name: joined.name });
  } catch (err) {
    status.value = "error";
    message.value = err instanceof ApiError ? err.message : "Could not accept invite.";
  }
});
</script>

<template>
  <div class="mx-auto max-w-md py-12">
    <UiCard class="space-y-4">
      <div>
        <h1 class="text-xl font-semibold text-slate-900 dark:text-slate-100">
          {{ t("invites.title") }}
        </h1>
        <p class="mt-1 text-sm text-slate-500 dark:text-slate-400">
          {{ t("invites.subtitle") }}
        </p>
      </div>

      <p v-if="status === 'loading'" class="text-sm text-slate-600 dark:text-slate-300">
        {{ t("invites.accepting") }}
      </p>
      <UiAlert v-if="status === 'success'" tone="success" :message="message" />
      <UiAlert v-if="status === 'error'" tone="error" :message="message" />
      <UiAlert v-if="status === 'signin'" tone="info" :message="message" />

      <div class="flex gap-2">
        <UiButton v-if="status === 'success'" @click="router.push('/team')">
          {{ t("invites.goToTeam") }}
        </UiButton>
        <UiButton v-if="status === 'signin'" @click="router.push('/signin')">
          {{ t("invites.goToSignIn") }}
        </UiButton>
      </div>
    </UiCard>
  </div>
</template>
