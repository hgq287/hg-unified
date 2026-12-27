import { computed, ref } from "vue";
import { defineStore } from "pinia";
import { browserTokenStorage } from "@/shared/api/client";
import type { User } from "@/shared/types/api";
import { authApi, type SignInInput, type SignUpInput } from "./auth.api";

export const useAuthStore = defineStore("auth", () => {
  const user = ref<User | null>(null);
  const initialized = ref(false);
  const loading = ref(false);

  const isAuthenticated = computed(() =>
    Boolean(user.value && browserTokenStorage.getAccessToken())
  );

  async function init(): Promise<void> {
    if (initialized.value) return;
    initialized.value = true;
    if (!browserTokenStorage.getAccessToken()) return;
    try {
      user.value = await authApi.getMe();
    } catch {
      browserTokenStorage.clear();
      user.value = null;
    }
  }

  async function signIn(input: SignInInput): Promise<void> {
    loading.value = true;
    try {
      const payload = await authApi.signIn(input);
      browserTokenStorage.setTokens(payload.tokens);
      user.value = payload.user;
    } finally {
      loading.value = false;
    }
  }

  async function signUp(input: SignUpInput): Promise<void> {
    loading.value = true;
    try {
      const payload = await authApi.signUp(input);
      browserTokenStorage.setTokens(payload.tokens);
      user.value = payload.user;
    } finally {
      loading.value = false;
    }
  }

  async function signOut(): Promise<void> {
    const refreshToken = browserTokenStorage.getRefreshToken();
    browserTokenStorage.clear();
    user.value = null;
    if (refreshToken) {
      try {
        await authApi.signOut(refreshToken);
      } catch {
        // Ignore network errors during sign out; local tokens are already cleared.
      }
    }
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
    setUser,
  };
});
