# Web App (Vue 3 + TypeScript)

Vue 3 + Vite + strict TypeScript + Tailwind CSS 4 + Pinia frontend for `hg-unified`.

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
- **Postman Mock Server:** `VITE_API_MODE=mock` and `VITE_API_BASE_URL=https://<your-mock-id>.mock.pstmn.io`

## Scripts

- `npm run dev` — Start Vite dev server on port 5173.
- `npm run typecheck` — Run strict `vue-tsc --noEmit`.
- `npm run test` — Run Vitest unit tests.
- `npm run build` — Typecheck and build production bundle into `dist/`.
