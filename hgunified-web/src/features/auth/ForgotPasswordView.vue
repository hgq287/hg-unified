<script setup lang="ts">
import { ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";
import { ApiError } from "@/shared/api/client";
import UiAlert from "@/shared/ui/UiAlert.vue";
import UiButton from "@/shared/ui/UiButton.vue";
import UiCard from "@/shared/ui/UiCard.vue";
import UiInput from "@/shared/ui/UiInput.vue";
import { validateEmail } from "@/shared/ui/validation";
import { authApi } from "./auth.api";

const { t } = useI18n();
const email = ref("");
const emailError = ref("");
const formError = ref("");
const successMessage = ref("");
const loading = ref(false);

async function handleSubmit() {
  formError.value = "";
  successMessage.value = "";
  const err = validateEmail(email.value);
  emailError.value = err ?? "";
  if (err) return;

  loading.value = true;
  try {
    successMessage.value = await authApi.forgotPassword(email.value);
  } catch (e) {
    formError.value = e instanceof ApiError ? e.message : t("auth.unreachableError");
  } finally {
    loading.value = false;
  }
}
</script>

<template>
  <div class="mx-auto flex min-h-[80vh] max-w-md items-center px-4">
    <UiCard class="w-full space-y-5">
      <div>
        <h1 class="text-xl font-semibold text-slate-900 dark:text-slate-100">
          {{ t("auth.forgotTitle") }}
        </h1>
        <p class="mt-1 text-sm text-slate-500 dark:text-slate-400">
          {{ t("auth.forgotSubtitle") }}
        </p>
      </div>

      <UiAlert v-if="formError" tone="error" :message="formError" />
      <UiAlert v-if="successMessage" tone="success" :message="successMessage" />

      <form class="space-y-4" @submit.prevent="handleSubmit">
        <UiInput
          v-model="email"
          :label="t('auth.email')"
          type="email"
          placeholder="you@example.com"
          :error="emailError"
          required
        />
        <UiButton type="submit" class="w-full" :loading="loading">
          {{ t("auth.sendResetLink") }}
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
