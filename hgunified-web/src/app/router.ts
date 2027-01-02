import { createRouter, createWebHistory } from "vue-router";
import { useAuthStore } from "@/features/auth/auth.store";
import SignInView from "@/features/auth/SignInView.vue";
import ForgotPasswordView from "@/features/auth/ForgotPasswordView.vue";
import OAuthCallbackView from "@/features/auth/OAuthCallbackView.vue";
import ResetPasswordView from "@/features/auth/ResetPasswordView.vue";
import SecurityView from "@/features/auth/SecurityView.vue";
import SignUpView from "@/features/auth/SignUpView.vue";
import VerifyEmailView from "@/features/auth/VerifyEmailView.vue";
import DashboardView from "@/features/dashboard/DashboardView.vue";
import PostsView from "@/features/posts/PostsView.vue";
import AcceptInviteView from "@/features/teams/AcceptInviteView.vue";
import TeamSettingsView from "@/features/teams/TeamSettingsView.vue";
import ProfileView from "@/features/users/ProfileView.vue";
import NotFoundView from "./NotFoundView.vue";
// +gen:feature-imports

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: "/signin", name: "signin", component: SignInView, meta: { guestOnly: true } },
    { path: "/signup", name: "signup", component: SignUpView, meta: { guestOnly: true } },
    {
      path: "/forgot-password",
      name: "forgot-password",
      component: ForgotPasswordView,
      meta: { guestOnly: true },
    },
    {
      path: "/reset-password",
      name: "reset-password",
      component: ResetPasswordView,
      meta: { guestOnly: true },
    },
    { path: "/verify-email", name: "verify-email", component: VerifyEmailView },
    { path: "/auth/callback", name: "oauth-callback", component: OAuthCallbackView },
    { path: "/security", name: "security", component: SecurityView, meta: { requiresAuth: true } },
    { path: "/", name: "dashboard", component: DashboardView, meta: { requiresAuth: true } },
    { path: "/posts", name: "posts", component: PostsView, meta: { requiresAuth: true } },
    { path: "/team", name: "team", component: TeamSettingsView, meta: { requiresAuth: true } },
    { path: "/invites/accept", name: "accept-invite", component: AcceptInviteView },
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
