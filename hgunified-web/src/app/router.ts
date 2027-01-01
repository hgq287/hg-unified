import { createRouter, createWebHistory } from "vue-router";
import { useAuthStore } from "@/features/auth/auth.store";
import SignInView from "@/features/auth/SignInView.vue";
import SignUpView from "@/features/auth/SignUpView.vue";
import DashboardView from "@/features/dashboard/DashboardView.vue";
import PostsView from "@/features/posts/PostsView.vue";
import ProfileView from "@/features/users/ProfileView.vue";
import NotFoundView from "./NotFoundView.vue";
// +gen:feature-imports

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: "/signin", name: "signin", component: SignInView, meta: { guestOnly: true } },
    { path: "/signup", name: "signup", component: SignUpView, meta: { guestOnly: true } },
    { path: "/", name: "dashboard", component: DashboardView, meta: { requiresAuth: true } },
    { path: "/posts", name: "posts", component: PostsView, meta: { requiresAuth: true } },
    { path: "/profile", name: "profile", component: ProfileView, meta: { requiresAuth: true } },
    // +gen:feature-routes
    { path: "/:pathMatch(.*)*", name: "not-found", component: NotFoundView },
  ],
});

router.beforeEach(async (to) => {
  const auth = useAuthStore();
  await auth.init();

  if (to.meta.requiresAuth && !auth.isAuthenticated) {
    return { name: "signin" };
  }
  if (to.meta.guestOnly && auth.isAuthenticated) {
    return { name: "dashboard" };
  }
  return true;
});
