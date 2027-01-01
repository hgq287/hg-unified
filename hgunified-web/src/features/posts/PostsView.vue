<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { useAuthStore } from "@/features/auth/auth.store";
import { ApiError } from "@/shared/api/client";
import type { Post } from "@/shared/types/api";
import { useToast } from "@/shared/ui/toast";
import UiAlert from "@/shared/ui/UiAlert.vue";
import UiBadge from "@/shared/ui/UiBadge.vue";
import UiButton from "@/shared/ui/UiButton.vue";
import UiCard from "@/shared/ui/UiCard.vue";
import UiEmptyState from "@/shared/ui/UiEmptyState.vue";
import UiInput from "@/shared/ui/UiInput.vue";
import UiTextarea from "@/shared/ui/UiTextarea.vue";
import { validatePostInput } from "@/shared/ui/validation";
import { postsApi } from "./posts.api";

const auth = useAuthStore();
const toast = useToast();
const { t } = useI18n();

const posts = ref<Post[]>([]);
const total = ref(0);
const limit = 10;
const offset = ref(0);
const search = ref("");
const scopeFilter = ref<"mine" | "public">("mine");
const publishedFilter = ref<"all" | "true" | "false">("all");
const loading = ref(false);
const errorMsg = ref("");

const editingId = ref<string | null>(null);
const formTitle = ref("");
const formContent = ref("");
const formPublished = ref(true);
const formErrors = ref<Record<string, string>>({});
const saving = ref(false);

async function loadPosts() {
  loading.value = true;
  errorMsg.value = "";
  try {
    const published =
      publishedFilter.value === "all" ? undefined : publishedFilter.value === "true";
    const query = {
      limit,
      offset: offset.value,
      published,
      search: search.value,
    };
    const res =
      scopeFilter.value === "mine" || publishedFilter.value === "false"
        ? await postsApi.listMine(query)
        : await postsApi.list(query);
    posts.value = res.data;
    total.value = res.pagination.total;
  } catch (err) {
    errorMsg.value = err instanceof ApiError ? err.message : "Could not load posts.";
    toast.error(errorMsg.value);
  } finally {
    loading.value = false;
  }
}

function resetForm() {
  editingId.value = null;
  formTitle.value = "";
  formContent.value = "";
  formPublished.value = true;
  formErrors.value = {};
}

function startEdit(post: Post) {
  editingId.value = post.id;
  formTitle.value = post.title;
  formContent.value = post.content;
  formPublished.value = post.published;
  formErrors.value = {};
}

function canManage(post: Post): boolean {
  return auth.user?.id === post.author_id || auth.user?.role === "admin";
}

async function handleSavePost() {
  errorMsg.value = "";
  const errs = validatePostInput(formTitle.value, formContent.value);
  formErrors.value = errs;
  if (Object.keys(errs).length > 0) return;

  saving.value = true;
  try {
    if (editingId.value) {
      await postsApi.update(editingId.value, {
        title: formTitle.value,
        content: formContent.value,
        published: formPublished.value,
      });
      toast.success(t("posts.updatedToast"));
    } else {
      await postsApi.create({
        title: formTitle.value,
        content: formContent.value,
        published: formPublished.value,
      });
      toast.success(t("posts.createdToast"));
    }
    resetForm();
    offset.value = 0;
    await loadPosts();
  } catch (err) {
    if (err instanceof ApiError) {
      errorMsg.value = err.message;
      formErrors.value = err.details;
      toast.error(err.message);
    } else {
      errorMsg.value = "Could not save post.";
      toast.error(errorMsg.value);
    }
  } finally {
    saving.value = false;
  }
}

async function handleDelete(post: Post) {
  errorMsg.value = "";
  try {
    await postsApi.remove(post.id);
    if (editingId.value === post.id) resetForm();
    toast.success(t("posts.deletedToast"));
    await loadPosts();
  } catch (err) {
    errorMsg.value = err instanceof ApiError ? err.message : "Could not delete post.";
    toast.error(errorMsg.value);
  }
}

function applyFilters() {
  offset.value = 0;
  void loadPosts();
}

function nextPage() {
  if (offset.value + limit < total.value) {
    offset.value += limit;
    void loadPosts();
  }
}

function prevPage() {
  if (offset.value >= limit) {
    offset.value -= limit;
    void loadPosts();
  }
}

onMounted(loadPosts);
</script>

<template>
  <div class="space-y-6">
    <div>
      <h1 class="text-2xl font-semibold text-slate-900 dark:text-slate-100">
        {{ t("posts.title") }}
      </h1>
      <p class="mt-1 text-sm text-slate-500 dark:text-slate-400">
        {{ t("posts.subtitle") }}
      </p>
    </div>

    <UiAlert v-if="errorMsg" tone="error" :message="errorMsg" />

    <UiCard class="space-y-4">
      <div class="flex items-center justify-between">
        <h2 class="text-base font-semibold text-slate-900 dark:text-slate-100">
          {{ editingId ? "Edit post" : "New post" }}
        </h2>
        <UiButton v-if="editingId" variant="ghost" @click="resetForm">Cancel edit</UiButton>
      </div>
      <form class="space-y-4" @submit.prevent="handleSavePost">
        <UiInput
          v-model="formTitle"
          label="Title"
          placeholder="Write a short title"
          :error="formErrors.title"
          required
        />
        <UiTextarea
          v-model="formContent"
          label="Content"
          placeholder="Write your post content"
          :error="formErrors.content"
          required
        />
        <label class="flex items-center gap-2 text-sm text-slate-700 dark:text-slate-200">
          <input
            v-model="formPublished"
            type="checkbox"
            class="h-4 w-4 rounded border-slate-300 dark:border-slate-700"
          />
          Publish right away
        </label>
        <UiButton type="submit" :loading="saving">
          {{ editingId ? "Save changes" : "Create post" }}
        </UiButton>
      </form>
    </UiCard>

    <div class="flex flex-wrap items-end gap-3">
      <div class="min-w-[220px] flex-1">
        <UiInput v-model="search" label="Search" placeholder="Search title or content..." />
      </div>
      <label class="block space-y-1.5">
        <span class="block text-sm font-medium text-slate-700 dark:text-slate-200">Scope</span>
        <select
          v-model="scopeFilter"
          class="rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm text-slate-900 outline-none focus:border-slate-900 dark:border-slate-700 dark:bg-slate-950 dark:text-slate-100 dark:focus:border-slate-300"
        >
          <option value="mine">My posts &amp; drafts</option>
          <option value="public">Public feed</option>
        </select>
      </label>
      <label class="block space-y-1.5">
        <span class="block text-sm font-medium text-slate-700 dark:text-slate-200">Status</span>
        <select
          v-model="publishedFilter"
          class="rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm text-slate-900 outline-none focus:border-slate-900 dark:border-slate-700 dark:bg-slate-950 dark:text-slate-100 dark:focus:border-slate-300"
        >
          <option value="all">All</option>
          <option value="true">Published</option>
          <option value="false">Drafts</option>
        </select>
      </label>
      <UiButton variant="secondary" @click="applyFilters">Apply</UiButton>
    </div>

    <div v-if="loading" class="text-sm text-slate-500 dark:text-slate-400">Loading posts...</div>

    <UiEmptyState
      v-else-if="posts.length === 0"
      title="No posts found"
      description="Try clearing your search or create a new post above."
    />

    <div v-else class="space-y-3">
      <UiCard v-for="post in posts" :key="post.id" class="space-y-2">
        <div class="flex items-start justify-between gap-4">
          <div class="space-y-1">
            <div class="flex items-center gap-2">
              <h3 class="text-base font-semibold text-slate-900 dark:text-slate-100">
                {{ post.title }}
              </h3>
              <UiBadge :tone="post.published ? 'green' : 'amber'">
                {{ post.published ? "Published" : "Draft" }}
              </UiBadge>
            </div>
            <p class="text-sm text-slate-600 dark:text-slate-300">{{ post.content }}</p>
          </div>
          <div v-if="canManage(post)" class="flex shrink-0 gap-2">
            <UiButton variant="secondary" @click="startEdit(post)">Edit</UiButton>
            <UiButton variant="danger" @click="handleDelete(post)">Delete</UiButton>
          </div>
        </div>
      </UiCard>

      <div
        class="flex items-center justify-between pt-2 text-sm text-slate-600 dark:text-slate-400"
      >
        <span
          >Showing {{ offset + 1 }} to {{ Math.min(offset + limit, total) }} of {{ total }}</span
        >
        <div class="flex gap-2">
          <UiButton variant="secondary" :disabled="offset === 0" @click="prevPage">
            Previous
          </UiButton>
          <UiButton variant="secondary" :disabled="offset + limit >= total" @click="nextPage">
            Next
          </UiButton>
        </div>
      </div>
    </div>
  </div>
</template>
