# Web App (Vue 3 + TypeScript)

Vue 3, Vite, strict TypeScript, Tailwind CSS 4, and Pinia frontend for `hg-unified`.

## Quick start

1. Install packages:
   ```bash
   npm install
   ```
2. Copy `.env.example` to `.env.local` (defaults to mock mode at `http://localhost:8081`).
3. Run the dev server:
   ```bash
   npm run dev
   ```

## Switching between real and mock API

Edit `.env.local`:
- **Local fake Go backend:** `VITE_API_MODE=mock` and `VITE_API_BASE_URL=http://localhost:8081`
- **Real Go backend:** `VITE_API_MODE=real` and `VITE_API_BASE_URL=http://localhost:8080`
- **Postman Mock Server (static examples):** `VITE_API_MODE=mock` and `VITE_API_BASE_URL=https://<your-mock-id>.mock.pstmn.io`

## Scripts

- `npm run dev`: Start Vite dev server on port 5173.
- `npm run api:gen`: Regenerate `src/shared/api/generated.ts` from `../contracts/openapi.yaml`.
- `npm run typecheck`: Run strict `vue-tsc --noEmit`.
- `npm run lint`: Run ESLint flat config.
- `npm run format` and `npm run format:check`: Format or verify code with Prettier.
- `npm run test`: Run Vitest unit tests.
- `npm run test:e2e`: Run starter Playwright E2E tests in `e2e/auth-posts.spec.ts`.
- `npm run build`: Typecheck and build production bundle into `dist/`.

## Features included

- **Generated API types:** Domain types in `src/shared/types/api.ts` are derived from `src/shared/api/generated.ts`.
- **Posts and drafts:** Signed-in users can switch between their own posts and drafts (`GET /v1/posts/mine`) and the public published feed (`GET /v1/posts`).
- **UX essentials:** Global toast notifications (`src/shared/ui/toast.ts`), class-based dark mode toggle (`src/shared/ui/theme.ts`), English and Vietnamese i18n (`src/locales/en.json`, `src/locales/vi.json`), and a 404 page (`src/app/NotFoundView.vue`).

## Session Security

- Access tokens are kept in memory only and are never written to localStorage.
- Refresh tokens live in an httpOnly `hg_refresh_token` cookie scoped to `/v1/auth` with `SameSite=Lax` (so OAuth redirects work cleanly).
- Browser calls to `/v1/auth/refresh` and `/v1/auth/signout` send the `X-CSRF-Token` header from the `hg_csrf_token` cookie and use `credentials: "include"`.

## Teams and Avatar Uploads

- **Team switcher**: The sidebar loads your teams into Pinia (`useTeamStore`), persists the selected team ID, and sends `X-Team-ID` automatically from `apiClient`.
- **Team settings and invites**: Manage team name, members, roles, invites, leaving, and deleting at `/team`. Accept invite links at `/invites/accept?token=...`.
- **Profile avatar**: Pick a PNG, JPEG, or WebP image (up to 2 MB) on `/profile` to preview, upload with progress to the signed URL, and display in the sidebar.
