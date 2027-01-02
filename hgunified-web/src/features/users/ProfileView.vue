<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { authApi } from "@/features/auth/auth.api";
import { useAuthStore } from "@/features/auth/auth.store";
import { AVATAR_ALLOWED_TYPES, AVATAR_MAX_BYTES, uploadsApi } from "@/features/uploads/uploads.api";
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

const selectedFile = ref<File | null>(null);
const previewUrl = ref<string | null>(null);
const uploadProgress = ref(0);
const uploadingAvatar = ref(false);
const avatarError = ref("");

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

onBeforeUnmount(() => {
  if (previewUrl.value) {
    URL.revokeObjectURL(previewUrl.value);
  }
});

function handleFileSelect(ev: Event) {
  avatarError.value = "";
  const input = ev.target as HTMLInputElement;
  const file = input.files?.[0] ?? null;
  if (!file) return;

  if (!AVATAR_ALLOWED_TYPES.includes(file.type as (typeof AVATAR_ALLOWED_TYPES)[number])) {
    avatarError.value = t("profile.avatarTypeError");
    selectedFile.value = null;
    return;
  }
  if (file.size > AVATAR_MAX_BYTES) {
    avatarError.value = t("profile.avatarSizeError");
    selectedFile.value = null;
    return;
  }

  if (previewUrl.value) {
    URL.revokeObjectURL(previewUrl.value);
  }
  selectedFile.value = file;
  previewUrl.value = URL.createObjectURL(file);
  uploadProgress.value = 0;
}

async function handleUploadAvatar() {
  if (!selectedFile.value) return;
  uploadingAvatar.value = true;
  avatarError.value = "";
  uploadProgress.value = 0;

  try {
    const file = selectedFile.value;
    const started = await uploadsApi.startUpload({
      purpose: "avatar",
      content_type: file.type,
      size_bytes: file.size,
    });
    await uploadsApi.uploadToSignedUrl(started.upload.url, file, started.upload.headers, (pct) => {
      uploadProgress.value = pct;
    });
    await uploadsApi.completeUpload(started.file.id);
    const updatedUser = await uploadsApi.setMyAvatar(started.file.id);
    auth.setUser(updatedUser);
    selectedFile.value = null;
    if (previewUrl.value) {
      URL.revokeObjectURL(previewUrl.value);
      previewUrl.value = null;
    }
    toast.success(t("profile.avatarSavedToast"));
  } catch (err) {
    avatarError.value = err instanceof Error ? err.message : "Could not upload avatar.";
    toast.error(avatarError.value);
  } finally {
    uploadingAvatar.value = false;
  }
}

async function handleRemoveAvatar() {
  uploadingAvatar.value = true;
  avatarError.value = "";
  try {
    const updated = await uploadsApi.removeMyAvatar();
    auth.setUser(updated);
    toast.success(t("profile.avatarRemovedToast"));
  } catch (err) {
    avatarError.value = err instanceof ApiError ? err.message : "Could not remove avatar.";
  } finally {
    uploadingAvatar.value = false;
  }
}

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
      <h2 class="text-base font-semibold text-slate-900 dark:text-slate-100">
        {{ t("profile.avatarTitle") }}
      </h2>
      <UiAlert v-if="avatarError" tone="error" :message="avatarError" />

      <div class="flex items-center gap-4">
        <img
          v-if="previewUrl || auth.user?.avatar_url"
          :src="previewUrl || auth.user?.avatar_url"
          alt="Avatar preview"
          class="h-16 w-16 rounded-full border border-slate-200 object-cover dark:border-slate-700"
        />
        <div
          v-else
          class="flex h-16 w-16 items-center justify-center rounded-full bg-slate-200 text-lg font-semibold text-slate-700 dark:bg-slate-800 dark:text-slate-200"
        >
          {{ (auth.user?.name || "?").slice(0, 1).toUpperCase() }}
        </div>
        <div class="space-y-1">
          <input
            type="file"
            accept="image/png,image/jpeg,image/webp"
            class="block text-xs text-slate-600 dark:text-slate-300"
            @change="handleFileSelect"
          />
          <p class="text-xs text-slate-500 dark:text-slate-400">
            {{ t("profile.avatarHelp") }}
          </p>
        </div>
      </div>

      <div v-if="uploadingAvatar || uploadProgress > 0" class="space-y-1">
        <div class="h-2 w-full overflow-hidden rounded-full bg-slate-200 dark:bg-slate-800">
          <div
            class="h-full bg-slate-900 transition-all dark:bg-slate-100"
            :style="{ width: uploadProgress + '%' }"
          />
        </div>
        <p class="text-xs text-slate-500 dark:text-slate-400">{{ uploadProgress }}%</p>
      </div>

      <div class="flex flex-wrap gap-2">
        <UiButton v-if="selectedFile" :loading="uploadingAvatar" @click="handleUploadAvatar">
          {{ t("profile.uploadAvatar") }}
        </UiButton>
        <UiButton
          v-if="auth.user?.avatar_url"
          variant="secondary"
          :loading="uploadingAvatar"
          @click="handleRemoveAvatar"
        >
          {{ t("profile.removeAvatar") }}
        </UiButton>
      </div>
    </UiCard>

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
