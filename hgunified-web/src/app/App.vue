<script setup lang="ts">
import { RouterView } from "vue-router";
import { useAuthStore } from "@/features/auth/auth.store";
import ToastContainer from "@/shared/ui/ToastContainer.vue";
import AppSidebar from "./AppSidebar.vue";

const auth = useAuthStore();
</script>

<template>
  <div
    class="min-h-screen bg-slate-50 text-slate-900 transition-colors dark:bg-slate-950 dark:text-slate-100"
  >
    <div v-if="auth.isAuthenticated" class="flex min-h-screen">
      <AppSidebar />
      <main class="flex-1 p-8">
        <RouterView />
      </main>
    </div>
    <main v-else class="p-6">
      <RouterView />
    </main>
    <ToastContainer />
  </div>
</template>
