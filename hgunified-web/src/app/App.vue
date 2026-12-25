<script setup lang="ts">
import { RouterView } from "vue-router";
import AppSidebar from "./AppSidebar.vue";
import { useAuthStore } from "@/features/auth/auth.store";

const auth = useAuthStore();
</script>

<template>
  <div class="min-h-screen bg-slate-50">
    <div v-if="auth.isAuthenticated" class="flex min-h-screen">
      <AppSidebar />
      <main class="flex-1 p-8">
        <RouterView />
      </main>
    </div>
    <main v-else class="p-6">
      <RouterView />
    </main>
  </div>
</template>
