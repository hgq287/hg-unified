<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { authApi } from "@/features/auth/auth.api";
import { useAuthStore } from "@/features/auth/auth.store";
import { ApiError } from "@/shared/api/client";
import { useToast } from "@/shared/ui/toast";
import UiAlert from "@/shared/ui/UiAlert.vue";
import UiButton from "@/shared/ui/UiButton.vue";
import UiCard from "@/shared/ui/UiCard.vue";
import UiInput from "@/shared/ui/UiInput.vue";
import { validateEmail, validateName } from "@/shared/ui/validation";

const auth = useAuthStore();
const toast = useToast();
const { t } = useI18n();
const name = ref(auth.user?.name ?? "");
const email = ref(auth.user?.email ?? "");
const saving = ref(false);
const successMsg = ref("");
const errorMsg = ref("");
const fieldErrors = ref<Record<string, string>>({});

onMounted(async () => {
  try {
    const fresh = await authApi.getMe();
    auth.setUser(fresh);
    name.value = fresh.name;
    email.value = fresh.email;
  } catch (err) {
    errorMsg.value = err instanceof ApiError ? err.message : "Could not load your profile.";
    toast.error(errorMsg.value);
  }
});

async function handleSave() {
  successMsg.value = "";
  errorMsg.value = "";
  const errs: Record<string, string> = {};
  const nameErr = validateName(name.value);
  const emailErr = validateEmail(email.value);
  if (nameErr) errs.name = nameErr;
  if (emailErr) errs.email = emailErr;
  fieldErrors.value = errs;
  if (Object.keys(errs).length > 0) return;

  saving.value = true;
  try {
    const updated = await authApi.updateMe({ name: name.value, email: email.value });
    auth.setUser(updated);
    successMsg.value = t("profile.savedToast");
    toast.success(successMsg.value);
  } catch (err) {
    if (err instanceof ApiError) {
      errorMsg.value = err.message;
      fieldErrors.value = err.details;
      toast.error(err.message);
    } else {
      errorMsg.value = "Could not save your profile.";
      toast.error(errorMsg.value);
    }
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <div class="max-w-xl space-y-6">
    <div>
      <h1 class="text-2xl font-semibold text-slate-900 dark:text-slate-100">
        {{ t("profile.title") }}
      </h1>
      <p class="mt-1 text-sm text-slate-500 dark:text-slate-400">
        {{ t("profile.subtitle") }}
      </p>
    </div>

    <UiCard class="space-y-4">
      <UiAlert v-if="successMsg" tone="success" :message="successMsg" />
      <UiAlert v-if="errorMsg" tone="error" :message="errorMsg" />

      <form class="space-y-4" @submit.prevent="handleSave">
        <UiInput v-model="name" label="Name" :error="fieldErrors.name" required />
        <UiInput v-model="email" label="Email" type="email" :error="fieldErrors.email" required />
        <UiButton type="submit" :loading="saving">{{ t("profile.save") }}</UiButton>
      </form>
    </UiCard>
  </div>
</template>
