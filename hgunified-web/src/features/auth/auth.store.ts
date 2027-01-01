import { computed, ref } from "vue";
import { defineStore } from "pinia";
import { apiClient, memoryTokenStorage } from "@/shared/api/client";
import type { User } from "@/shared/types/api";
import { authApi, type SignInInput, type SignUpInput } from "./auth.api";

export const useAuthStore = defineStore("auth", () => {
  const user = ref<User | null>(null);
  const initialized = ref(false);
  const loading = ref(false);

  const isAuthenticated = computed(() =>
    Boolean(user.value && memoryTokenStorage.getAccessToken())
  );

  async function init(): Promise<void> {
    if (initialized.value) return;
    initialized.value = true;
    if (!memoryTokenStorage.getAccessToken()) {
      const refreshed = await apiClient.refreshSession();
      if (refreshed) {
        user.value = refreshed.user;
      }
      return;
    }
    try {
      user.value = await authApi.getMe();
    } catch {
      memoryTokenStorage.clear();
      user.value = null;
    }
  }

  async function signIn(input: SignInInput): Promise<void> {
    loading.value = true;
    try {
      const payload = await authApi.signIn(input);
      memoryTokenStorage.setTokens(payload.tokens);
      user.value = payload.user;
    } finally {
      loading.value = false;
    }
  }

  async function signUp(input: SignUpInput): Promise<void> {
    loading.value = true;
    try {
      const payload = await authApi.signUp(input);
      memoryTokenStorage.setTokens(payload.tokens);
      user.value = payload.user;
    } finally {
      loading.value = false;
    }
  }

  async function signOut(): Promise<void> {
    memoryTokenStorage.clear();
    user.value = null;
    try {
      await authApi.signOut();
    } catch {
      // Ignore network errors during sign out because the local access token is already cleared.
    }
  }

  async function completeOAuthCallback(): Promise<boolean> {
    const refreshed = await apiClient.refreshSession();
    if (refreshed) {
      user.value = refreshed.user;
      initialized.value = true;
      return true;
    }
    return false;
  }

  function setUser(updated: User): void {
    user.value = updated;
  }

  return {
    user,
    initialized,
    loading,
    isAuthenticated,
    init,
    signIn,
    signUp,
    signOut,
    completeOAuthCallback,
    setUser,
  };
});
