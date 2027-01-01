<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";
import { ApiError } from "@/shared/api/client";
import UiAlert from "@/shared/ui/UiAlert.vue";
import UiButton from "@/shared/ui/UiButton.vue";
import UiCard from "@/shared/ui/UiCard.vue";
import UiInput from "@/shared/ui/UiInput.vue";
import { authApi } from "./auth.api";
import { useAuthStore } from "./auth.store";

const route = useRoute();
const auth = useAuthStore();
const { t } = useI18n();

const token = ref(typeof route.query.token === "string" ? route.query.token : "");
const loading = ref(false);
const errorMsg = ref("");
const verified = ref(false);

async function verifyNow() {
  if (!token.value.trim()) {
    errorMsg.value = t("auth.tokenRequired");
    return;
  }
  errorMsg.value = "";
  loading.value = true;
  try {
    const user = await authApi.verifyEmail(token.value.trim());
    if (auth.user && auth.user.id === user.id) {
      auth.setUser(user);
    }
    verified.value = true;
  } catch (e) {
    errorMsg.value = e instanceof ApiError ? e.message : t("auth.unreachableError");
  } finally {
    loading.value = false;
  }
}

onMounted(() => {
  if (token.value.trim()) {
    void verifyNow();
  }
});
</script>

<template>
  <div class="mx-auto flex min-h-[80vh] max-w-md items-center px-4">
    <UiCard class="w-full space-y-5">
      <div>
        <h1 class="text-xl font-semibold text-slate-900 dark:text-slate-100">
          {{ t("auth.verifyTitle") }}
        </h1>
        <p class="mt-1 text-sm text-slate-500 dark:text-slate-400">
          {{ t("auth.verifySubtitle") }}
        </p>
      </div>

      <UiAlert v-if="errorMsg" tone="error" :message="errorMsg" />
      <UiAlert v-if="verified" tone="success" :message="t('auth.verifySuccess')" />

      <form v-if="!verified" class="space-y-4" @submit.prevent="verifyNow">
        <UiInput
          v-model="token"
          :label="t('auth.verifyToken')"
          type="text"
          placeholder="Paste verification token"
          required
        />
        <UiButton type="submit" class="w-full" :loading="loading">
          {{ t("auth.verifyButton") }}
        </UiButton>
      </form>

      <p class="text-center text-sm text-slate-600 dark:text-slate-400">
        <RouterLink to="/signin" class="font-medium text-slate-900 underline dark:text-slate-100">
          {{ t("auth.backToSignIn") }}
        </RouterLink>
      </p>
    </UiCard>
  </div>
</template>
