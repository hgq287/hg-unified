<script setup lang="ts">
import { ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { ApiError } from "@/shared/api/client";
import { useToast } from "@/shared/ui/toast";
import UiAlert from "@/shared/ui/UiAlert.vue";
import UiButton from "@/shared/ui/UiButton.vue";
import UiCard from "@/shared/ui/UiCard.vue";
import UiInput from "@/shared/ui/UiInput.vue";
import { validatePassword } from "@/shared/ui/validation";
import { authApi } from "./auth.api";

const route = useRoute();
const router = useRouter();
const toast = useToast();
const { t } = useI18n();

const token = ref(typeof route.query.token === "string" ? route.query.token : "");
const password = ref("");
const fieldErrors = ref<Record<string, string>>({});
const formError = ref("");
const loading = ref(false);

async function handleSubmit() {
  formError.value = "";
  const errs: Record<string, string> = {};
  if (!token.value.trim()) errs.token = t("auth.tokenRequired");
  const pwErr = validatePassword(password.value, 8);
  if (pwErr) errs.password = pwErr;
  fieldErrors.value = errs;
  if (Object.keys(errs).length > 0) return;

  loading.value = true;
  try {
    const msg = await authApi.resetPassword(token.value.trim(), password.value);
    toast.success(msg);
    await router.push("/signin");
  } catch (e) {
    if (e instanceof ApiError) {
      formError.value = e.message;
      fieldErrors.value = e.details;
    } else {
      formError.value = t("auth.unreachableError");
    }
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
          {{ t("auth.resetTitle") }}
        </h1>
        <p class="mt-1 text-sm text-slate-500 dark:text-slate-400">
          {{ t("auth.resetSubtitle") }}
        </p>
      </div>

      <UiAlert v-if="formError" tone="error" :message="formError" />

      <form class="space-y-4" @submit.prevent="handleSubmit">
        <UiInput
          v-model="token"
          :label="t('auth.resetToken')"
          type="text"
          placeholder="Paste reset token"
          :error="fieldErrors.token"
          required
        />
        <UiInput
          v-model="password"
          :label="t('auth.newPassword')"
          type="password"
          placeholder="At least 8 characters"
          :error="fieldErrors.password"
          required
        />
        <UiButton type="submit" class="w-full" :loading="loading">
          {{ t("auth.resetButton") }}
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
