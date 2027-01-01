<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter } from "vue-router";
import { useToast } from "@/shared/ui/toast";
import UiAlert from "@/shared/ui/UiAlert.vue";
import UiCard from "@/shared/ui/UiCard.vue";
import { useAuthStore } from "./auth.store";

const auth = useAuthStore();
const router = useRouter();
const toast = useToast();
const { t } = useI18n();
const failed = ref(false);

onMounted(async () => {
  const ok = await auth.completeOAuthCallback();
  if (ok) {
    toast.success(t("auth.signedInToast"));
    await router.replace("/");
  } else {
    failed.value = true;
  }
});
</script>

<template>
  <div class="mx-auto flex min-h-[80vh] max-w-md items-center px-4">
    <UiCard class="w-full space-y-4 text-center">
      <h1 class="text-lg font-semibold text-slate-900 dark:text-slate-100">
        {{ failed ? t("auth.oauthFailedTitle") : t("auth.oauthCompleting") }}
      </h1>
      <UiAlert v-if="failed" tone="error" :message="t('auth.oauthFailedMessage')" />
      <p v-if="failed" class="text-sm">
        <RouterLink to="/signin" class="font-medium text-slate-900 underline dark:text-slate-100">
          {{ t("auth.backToSignIn") }}
        </RouterLink>
      </p>
    </UiCard>
  </div>
</template>
