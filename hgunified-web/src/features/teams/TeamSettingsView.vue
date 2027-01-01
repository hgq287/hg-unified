<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useAuthStore } from "@/features/auth/auth.store";
import { ApiError } from "@/shared/api/client";
import type { TeamInvite, TeamMemberWithUser } from "@/shared/types/api";
import { useToast } from "@/shared/ui/toast";
import UiAlert from "@/shared/ui/UiAlert.vue";
import UiBadge from "@/shared/ui/UiBadge.vue";
import UiButton from "@/shared/ui/UiButton.vue";
import UiCard from "@/shared/ui/UiCard.vue";
import UiInput from "@/shared/ui/UiInput.vue";
import { teamsApi } from "./teams.api";
import { useTeamStore } from "./team.store";

const auth = useAuthStore();
const teamStore = useTeamStore();
const toast = useToast();
const { t } = useI18n();

const teamName = ref("");
const teamSlug = ref("");
const newTeamName = ref("");
const inviteEmail = ref("");
const inviteRole = ref<"owner" | "admin" | "member">("member");

const members = ref<TeamMemberWithUser[]>([]);
const invites = ref<TeamInvite[]>([]);
const errorMsg = ref("");
const saving = ref(false);
const creating = ref(false);
const inviting = ref(false);

const activeTeam = computed(() => teamStore.activeTeam);
const canManage = computed(
  () => activeTeam.value?.role === "owner" || activeTeam.value?.role === "admin"
);
const isOwner = computed(() => activeTeam.value?.role === "owner");

async function loadTeamDetails() {
  errorMsg.value = "";
  const current = activeTeam.value;
  if (!current) return;
  teamName.value = current.name;
  teamSlug.value = current.slug;
  try {
    members.value = await teamsApi.listMembers(current.id);
    if (canManage.value) {
      invites.value = await teamsApi.listInvites(current.id);
    } else {
      invites.value = [];
    }
  } catch (err) {
    errorMsg.value = err instanceof ApiError ? err.message : "Could not load team details.";
  }
}

onMounted(async () => {
  if (teamStore.teams.length === 0) {
    await teamStore.loadTeams();
  }
  await loadTeamDetails();
});

watch(
  () => teamStore.activeTeamId,
  async () => {
    await loadTeamDetails();
  }
);

async function handleCreateTeam() {
  if (!newTeamName.value.trim()) return;
  creating.value = true;
  errorMsg.value = "";
  try {
    await teamStore.createTeam(newTeamName.value.trim());
    newTeamName.value = "";
    toast.success(t("teams.createdToast"));
    await loadTeamDetails();
  } catch (err) {
    errorMsg.value = err instanceof ApiError ? err.message : "Could not create team.";
  } finally {
    creating.value = false;
  }
}

async function handleRename() {
  const current = activeTeam.value;
  if (!current) return;
  saving.value = true;
  errorMsg.value = "";
  try {
    await teamsApi.update(current.id, { name: teamName.value, slug: teamSlug.value });
    await teamStore.loadTeams();
    toast.success(t("teams.savedToast"));
  } catch (err) {
    errorMsg.value = err instanceof ApiError ? err.message : "Could not update team.";
  } finally {
    saving.value = false;
  }
}

async function handleRoleChange(userId: string, role: "owner" | "admin" | "member") {
  const current = activeTeam.value;
  if (!current) return;
  errorMsg.value = "";
  try {
    await teamsApi.updateMemberRole(current.id, userId, role);
    toast.success(t("teams.roleUpdatedToast"));
    await loadTeamDetails();
  } catch (err) {
    errorMsg.value = err instanceof ApiError ? err.message : "Could not update member role.";
    await loadTeamDetails();
  }
}

async function handleRemoveMember(userId: string) {
  const current = activeTeam.value;
  if (!current) return;
  errorMsg.value = "";
  try {
    await teamsApi.removeMember(current.id, userId);
    toast.success(t("teams.memberRemovedToast"));
    await loadTeamDetails();
  } catch (err) {
    errorMsg.value = err instanceof ApiError ? err.message : "Could not remove member.";
  }
}

async function handleCreateInvite() {
  const current = activeTeam.value;
  if (!current || !inviteEmail.value.trim()) return;
  inviting.value = true;
  errorMsg.value = "";
  try {
    await teamsApi.createInvite(current.id, {
      email: inviteEmail.value.trim(),
      role: inviteRole.value,
    });
    inviteEmail.value = "";
    toast.success(t("teams.inviteSentToast"));
    await loadTeamDetails();
  } catch (err) {
    errorMsg.value = err instanceof ApiError ? err.message : "Could not send invite.";
  } finally {
    inviting.value = false;
  }
}

async function handleRevokeInvite(inviteId: string) {
  const current = activeTeam.value;
  if (!current) return;
  errorMsg.value = "";
  try {
    await teamsApi.revokeInvite(current.id, inviteId);
    toast.success(t("teams.inviteRevokedToast"));
    await loadTeamDetails();
  } catch (err) {
    errorMsg.value = err instanceof ApiError ? err.message : "Could not revoke invite.";
  }
}

async function handleLeave() {
  const current = activeTeam.value;
  if (!current) return;
  errorMsg.value = "";
  try {
    await teamsApi.leave(current.id);
    toast.success(t("teams.leftToast"));
    await teamStore.loadTeams();
    await loadTeamDetails();
  } catch (err) {
    errorMsg.value = err instanceof ApiError ? err.message : "Could not leave team.";
  }
}

async function handleDelete() {
  const current = activeTeam.value;
  if (!current) return;
  errorMsg.value = "";
  try {
    await teamsApi.remove(current.id);
    toast.success(t("teams.deletedToast"));
    await teamStore.loadTeams();
    await loadTeamDetails();
  } catch (err) {
    errorMsg.value = err instanceof ApiError ? err.message : "Could not delete team.";
  }
}
</script>

<template>
  <div class="max-w-3xl space-y-6">
    <div>
      <h1 class="text-2xl font-semibold text-slate-900 dark:text-slate-100">
        {{ t("teams.title") }}
      </h1>
      <p class="mt-1 text-sm text-slate-500 dark:text-slate-400">
        {{ t("teams.subtitle") }}
      </p>
    </div>

    <UiAlert v-if="errorMsg" tone="error" :message="errorMsg" />

    <UiCard class="space-y-4">
      <h2 class="text-base font-semibold text-slate-900 dark:text-slate-100">
        {{ t("teams.newTeam") }}
      </h2>
      <form class="flex flex-wrap items-end gap-3" @submit.prevent="handleCreateTeam">
        <div class="min-w-56 flex-1">
          <UiInput
            v-model="newTeamName"
            :label="t('teams.nameLabel')"
            :placeholder="t('teams.newTeamPlaceholder')"
            required
          />
        </div>
        <UiButton type="submit" :loading="creating">{{ t("teams.create") }}</UiButton>
      </form>
    </UiCard>

    <UiCard v-if="activeTeam" class="space-y-4">
      <div class="flex items-center justify-between">
        <h2 class="text-base font-semibold text-slate-900 dark:text-slate-100">
          {{ t("teams.renameTitle") }}
        </h2>
        <UiBadge tone="neutral">{{ activeTeam.role }}</UiBadge>
      </div>
      <form class="space-y-4" @submit.prevent="handleRename">
        <UiInput v-model="teamName" :label="t('teams.nameLabel')" :disabled="!canManage" required />
        <UiInput v-model="teamSlug" :label="t('teams.slugLabel')" :disabled="!canManage" required />
        <UiButton v-if="canManage" type="submit" :loading="saving">
          {{ t("teams.saveChanges") }}
        </UiButton>
      </form>
    </UiCard>

    <UiCard v-if="activeTeam" class="space-y-4">
      <h2 class="text-base font-semibold text-slate-900 dark:text-slate-100">
        {{ t("teams.membersTitle") }}
      </h2>
      <div class="divide-y divide-slate-200 dark:divide-slate-800">
        <div
          v-for="m in members"
          :key="m.user_id"
          class="flex flex-wrap items-center justify-between gap-3 py-3"
        >
          <div>
            <p class="text-sm font-medium text-slate-900 dark:text-slate-100">{{ m.name }}</p>
            <p class="text-xs text-slate-500 dark:text-slate-400">{{ m.email }}</p>
          </div>
          <div class="flex items-center gap-2">
            <select
              v-if="canManage"
              :value="m.role"
              class="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs text-slate-900 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-100"
              @change="
                handleRoleChange(
                  m.user_id,
                  ($event.target as HTMLSelectElement).value as 'owner' | 'admin' | 'member'
                )
              "
            >
              <option v-if="isOwner || m.role === 'owner'" value="owner">
                {{ t("teams.roleOwner") }}
              </option>
              <option value="admin">{{ t("teams.roleAdmin") }}</option>
              <option value="member">{{ t("teams.roleMember") }}</option>
            </select>
            <UiBadge v-else tone="neutral">{{ m.role }}</UiBadge>
            <UiButton
              v-if="canManage && m.user_id !== auth.user?.id"
              variant="secondary"
              @click="handleRemoveMember(m.user_id)"
            >
              {{ t("teams.removeMember") }}
            </UiButton>
          </div>
        </div>
      </div>
    </UiCard>

    <UiCard v-if="activeTeam && canManage" class="space-y-4">
      <h2 class="text-base font-semibold text-slate-900 dark:text-slate-100">
        {{ t("teams.invitesTitle") }}
      </h2>
      <form class="flex flex-wrap items-end gap-3" @submit.prevent="handleCreateInvite">
        <div class="min-w-56 flex-1">
          <UiInput
            v-model="inviteEmail"
            :label="t('teams.inviteEmailLabel')"
            type="email"
            required
          />
        </div>
        <div>
          <label class="mb-1 block text-xs font-medium text-slate-700 dark:text-slate-300">
            {{ t("teams.inviteRoleLabel") }}
          </label>
          <select
            v-model="inviteRole"
            class="rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm text-slate-900 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-100"
          >
            <option v-if="isOwner" value="owner">{{ t("teams.roleOwner") }}</option>
            <option value="admin">{{ t("teams.roleAdmin") }}</option>
            <option value="member">{{ t("teams.roleMember") }}</option>
          </select>
        </div>
        <UiButton type="submit" :loading="inviting">{{ t("teams.sendInvite") }}</UiButton>
      </form>

      <div v-if="invites.length > 0" class="divide-y divide-slate-200 dark:divide-slate-800">
        <div
          v-for="inv in invites"
          :key="inv.id"
          class="flex items-center justify-between gap-3 py-3"
        >
          <div>
            <p class="text-sm font-medium text-slate-900 dark:text-slate-100">{{ inv.email }}</p>
            <p class="text-xs text-slate-500 dark:text-slate-400">{{ inv.role }}</p>
          </div>
          <UiButton variant="secondary" @click="handleRevokeInvite(inv.id)">
            {{ t("teams.revokeInvite") }}
          </UiButton>
        </div>
      </div>
      <p v-else class="text-xs text-slate-500 dark:text-slate-400">
        {{ t("teams.noInvites") }}
      </p>
    </UiCard>

    <UiCard v-if="activeTeam" class="space-y-3">
      <h2 class="text-base font-semibold text-slate-900 dark:text-slate-100">
        {{ t("teams.dangerTitle") }}
      </h2>
      <p v-if="activeTeam.is_personal" class="text-sm text-slate-500 dark:text-slate-400">
        {{ t("teams.personalNote") }}
      </p>
      <div v-else class="flex flex-wrap gap-3">
        <UiButton variant="secondary" @click="handleLeave">{{ t("teams.leaveTeam") }}</UiButton>
        <UiButton v-if="isOwner" variant="danger" @click="handleDelete">
          {{ t("teams.deleteTeam") }}
        </UiButton>
      </div>
    </UiCard>
  </div>
</template>
