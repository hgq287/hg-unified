import { defineStore } from "pinia";
import { computed, ref } from "vue";
import { activeTeamStorage } from "@/shared/api/client";
import type { Team } from "@/shared/types/api";
import { teamsApi } from "./teams.api";

export const useTeamStore = defineStore("team", () => {
  const teams = ref<Team[]>([]);
  const activeTeamId = ref<string | null>(activeTeamStorage.get());
  const loading = ref(false);

  const activeTeam = computed<Team | null>(() => {
    if (teams.value.length === 0) return null;
    if (activeTeamId.value) {
      const found = teams.value.find((t) => t.id === activeTeamId.value);
      if (found) return found;
    }
    return teams.value.find((t) => t.is_personal) ?? teams.value[0] ?? null;
  });

  function selectTeam(teamId: string) {
    activeTeamId.value = teamId;
    activeTeamStorage.set(teamId);
  }

  async function loadTeams() {
    loading.value = true;
    try {
      const list = await teamsApi.list();
      teams.value = list;
      const valid = list.some((t) => t.id === activeTeamId.value);
      if (!valid) {
        const fallback = list.find((t) => t.is_personal) ?? list[0] ?? null;
        selectTeam(fallback?.id ?? "");
      }
    } finally {
      loading.value = false;
    }
  }

  async function createTeam(name: string, slug?: string): Promise<Team> {
    const created = await teamsApi.create({ name, slug });
    await loadTeams();
    selectTeam(created.id);
    return created;
  }

  function reset() {
    teams.value = [];
    activeTeamId.value = null;
    activeTeamStorage.set(null);
  }

  return {
    teams,
    activeTeamId,
    activeTeam,
    loading,
    loadTeams,
    selectTeam,
    createTeam,
    reset,
  };
});
