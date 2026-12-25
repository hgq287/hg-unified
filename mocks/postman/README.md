# Postman & Local Backend Mocks

You have two ways to mock the backend — pick whichever fits what you are doing:

## 1. Local fake Go backend (recommended for frontend work)

Runs on your computer with **no database** and **no key setup**. It remembers every change you make (signing up, editing your profile, creating/updating/deleting posts) until you stop it.

```bash
make mock
# or: cd backend && go run ./cmd/mock
```

- HTTP server: `http://localhost:8081`
- gRPC server: `localhost:50052`
- Demo account: `demo@example.com` / `DemoPass123!`
- Second account (for testing 403 ownership errors): `alex@example.com` / `AlexPass123!`

### Simulating errors and slow responses in mock mode
Send either header on any request to `http://localhost:8081`:
- `X-Mock-Status: 500` (or any 4xx/5xx status) — forces an error response.
- `X-Mock-Delay-Ms: 800` — adds a delay (up to 5000 ms) so you can test loading spinners.

## 2. Postman Collection & Postman Mock Server

1. Open Postman and import `hg-unified.postman_collection.json`.
2. Import the environment you want from `environments/`:
   - `local-go.postman_environment.json` — real Go API (`http://localhost:8080`)
   - `local-mock.postman_environment.json` — local fake Go backend (`http://localhost:8081`)
   - `postman-mock.postman_environment.json` — Postman Cloud Mock Server
3. To create a Postman Cloud Mock Server:
   - Right-click the imported **hg-unified API** collection in Postman and choose **Mock collection**.
   - Copy the generated `https://<your-mock-id>.mock.pstmn.io` URL into `postman-mock.postman_environment.json`.
   - Every endpoint already includes saved example responses for both success and error cases (400, 401, 403, 404, 409, 422).

## 3. Running automated checks with Newman

```bash
npx newman run mocks/postman/hg-unified.postman_collection.json \
  -e mocks/postman/environments/local-mock.postman_environment.json
```
