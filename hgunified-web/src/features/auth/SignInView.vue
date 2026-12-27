<script setup lang="ts">
import { ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter } from "vue-router";
import { ApiError } from "@/shared/api/client";
import { appConfig } from "@/shared/config/env";
import { useToast } from "@/shared/ui/toast";
import UiAlert from "@/shared/ui/UiAlert.vue";
import UiButton from "@/shared/ui/UiButton.vue";
import UiCard from "@/shared/ui/UiCard.vue";
import UiInput from "@/shared/ui/UiInput.vue";
import { validateEmail, validatePassword } from "@/shared/ui/validation";
import { useAuthStore } from "./auth.store";

const auth = useAuthStore();
const router = useRouter();
const toast = useToast();
const { t } = useI18n();

const email = ref(appConfig.apiMode === "mock" ? "demo@example.com" : "");
const password = ref(appConfig.apiMode === "mock" ? "DemoPass123!" : "");
const fieldErrors = ref<Record<string, string>>({});
const formError = ref("");

async function handleSubmit() {
  formError.value = "";
  const errs: Record<string, string> = {};
  const emailErr = validateEmail(email.value);
  const passErr = validatePassword(password.value, 1);
  if (emailErr) errs.email = emailErr;
  if (passErr) errs.password = passErr;
  fieldErrors.value = errs;
  if (Object.keys(errs).length > 0) return;

  try {
    await auth.signIn({ email: email.value, password: password.value });
    toast.success(t("auth.signedInToast"));
    await router.push("/");
  } catch (err) {
    if (err instanceof ApiError) {
      formError.value = err.message;
      fieldErrors.value = err.details;
      toast.error(err.message);
    } else {
      formError.value = t("auth.unreachableError");
      toast.error(formError.value);
    }
  }
}
</script>

<template>
  <div class="mx-auto flex min-h-[80vh] max-w-md items-center px-4">
    <UiCard class="w-full space-y-5">
      <div>
        <h1 class="text-xl font-semibold text-slate-900 dark:text-slate-100">
          {{ t("auth.signInTitle") }}
        </h1>
        <p class="mt-1 text-sm text-slate-500 dark:text-slate-400">
          {{ t("auth.signInSubtitle") }}
        </p>
      </div>

      <UiAlert v-if="appConfig.apiMode === 'mock'" tone="info" :message="t('auth.mockHint')" />
      <UiAlert v-if="formError" tone="error" :message="formError" />

      <form class="space-y-4" @submit.prevent="handleSubmit">
        <UiInput
          v-model="email"
          :label="t('auth.email')"
          type="email"
          placeholder="you@example.com"
          :error="fieldErrors.email"
          required
        />
        <UiInput
          v-model="password"
          :label="t('auth.password')"
          type="password"
          placeholder="Enter your password"
          :error="fieldErrors.password"
          required
        />
        <UiButton type="submit" class="w-full" :loading="auth.loading">
          {{ t("auth.signInButton") }}
        </UiButton>
      </form>

      <p class="text-center text-sm text-slate-600 dark:text-slate-400">
        {{ t("auth.needAccount") }}
        <RouterLink to="/signup" class="font-medium text-slate-900 underline dark:text-slate-100">
          {{ t("auth.createOne") }}
        </RouterLink>
      </p>
    </UiCard>
  </div>
</template>
