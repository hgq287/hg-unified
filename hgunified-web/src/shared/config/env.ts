export type ApiMode = "real" | "mock";

export interface AppConfig {
  apiBaseUrl: string;
  apiMode: ApiMode;
}

const rawMode = (import.meta.env.VITE_API_MODE ?? "real").toLowerCase();
const apiMode: ApiMode = rawMode === "mock" ? "mock" : "real";

const defaultUrl = apiMode === "mock" ? "http://localhost:8081" : "http://localhost:8080";
const apiBaseUrl = (import.meta.env.VITE_API_BASE_URL || defaultUrl).replace(/\/+$/, "");

export const appConfig: AppConfig = {
  apiBaseUrl,
  apiMode,
};
