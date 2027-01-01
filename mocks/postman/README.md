# Postman and Local Backend Mocks

You have two ways to mock the backend. Pick whichever fits what you are doing:

## 1. Local fake Go backend (recommended for frontend work)

Runs on your computer with **no database** and **no key setup**. It remembers every change you make (signing up, editing your profile, creating, updating, or deleting posts) until you stop it.

```bash
make mock
# or: cd backend && go run ./cmd/mock
```

- HTTP server: `http://localhost:8081`
- gRPC server: `localhost:50052`
- Admin account: `admin@example.com` / `Password123!`
- Member account: `demo@example.com` / `DemoPass123!`
- Second member account (for testing 403 ownership errors): `alex@example.com` / `AlexPass123!`

### Simulating errors and slow responses in mock mode

Send either header on any request to `http://localhost:8081`:
- `X-Mock-Status: 500` (or any 4xx/5xx status) to force an error response.
- `X-Mock-Delay-Ms: 800` to add a delay (up to 5000 ms) for testing loading states.

## 2. Postman Collection and Postman Mock Server

1. Open Postman and import `hg-unified.postman_collection.json`.
2. Import the environment you want from `environments/`:
   - `local-go.postman_environment.json` for the real Go API (`http://localhost:8080`)
   - `local-mock.postman_environment.json` for the local fake Go backend (`http://localhost:8081`)
   - `postman-mock.postman_environment.json` for a Postman Cloud Mock Server
3. To create a Postman Cloud Mock Server:
   - Right-click the imported **hg-unified API** collection in Postman and choose **Mock collection**.
   - Copy the generated `https://<your-mock-id>.mock.pstmn.io` URL into `postman-mock.postman_environment.json`.
   - Core API endpoints include saved example responses for success and error cases (note that Postman Cloud mocks return static examples rather than storing changes).

## 3. Running automated checks with Newman

```bash
./scripts/run-contract-tests.sh
```
