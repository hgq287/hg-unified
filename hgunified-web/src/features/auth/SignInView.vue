<script setup lang="ts">
import { ref } from "vue";
import { RouterLink, useRouter } from "vue-router";
import { ApiError } from "@/shared/api/client";
import { appConfig } from "@/shared/config/env";
import UiAlert from "@/shared/ui/UiAlert.vue";
import UiButton from "@/shared/ui/UiButton.vue";
import UiCard from "@/shared/ui/UiCard.vue";
import UiInput from "@/shared/ui/UiInput.vue";
import { validateEmail, validatePassword } from "@/shared/ui/validation";
import { useAuthStore } from "./auth.store";

const auth = useAuthStore();
const router = useRouter();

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
    await router.push("/");
  } catch (err) {
    if (err instanceof ApiError) {
      formError.value = err.message;
      fieldErrors.value = err.details;
    } else {
      formError.value = "Could not reach the backend server.";
    }
  }
}
</script>

<template>
  <div class="mx-auto flex min-h-[80vh] max-w-md items-center px-4">
    <UiCard class="w-full space-y-5">
      <div>
        <h1 class="text-xl font-semibold text-slate-900">Sign in</h1>
        <p class="mt-1 text-sm text-slate-500">Use your account to open the dashboard and manage posts.</p>
      </div>

      <UiAlert
        v-if="appConfig.apiMode === 'mock'"
        tone="info"
        message="Mock mode is on. Demo login is pre-filled: demo@example.com / DemoPass123!"
      />
      <UiAlert v-if="formError" tone="error" :message="formError" />

      <form class="space-y-4" @submit.prevent="handleSubmit">
        <UiInput v-model="email" label="Email" type="email" placeholder="you@example.com" :error="fieldErrors.email" required />
        <UiInput v-model="password" label="Password" type="password" placeholder="Enter your password" :error="fieldErrors.password" required />
        <UiButton type="submit" class="w-full" :loading="auth.loading">Sign in</UiButton>
      </form>

      <p class="text-center text-sm text-slate-600">
        Need an account?
        <RouterLink to="/signup" class="font-medium text-slate-900 underline">Create one</RouterLink>
      </p>
    </UiCard>
  </div>
</template>
