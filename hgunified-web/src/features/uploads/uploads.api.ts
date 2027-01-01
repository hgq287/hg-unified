import { apiClient } from "@/shared/api/client";
import type {
  DataResponse,
  DownloadURLPayload,
  StartUploadPayload,
  StoredFile,
  User,
} from "@/shared/types/api";

export const AVATAR_ALLOWED_TYPES = ["image/png", "image/jpeg", "image/webp"] as const;
export const AVATAR_MAX_BYTES = 2 * 1024 * 1024;

export const uploadsApi = {
  async startUpload(input: {
    purpose: "avatar";
    content_type: string;
    size_bytes: number;
  }): Promise<StartUploadPayload> {
    const res = await apiClient.request<DataResponse<StartUploadPayload>>("/v1/uploads", {
      method: "POST",
      body: input,
      auth: true,
    });
    return res.data;
  },

  uploadToSignedUrl(
    url: string,
    file: File,
    headers: Record<string, string> | undefined,
    onProgress?: (percent: number) => void
  ): Promise<void> {
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      xhr.open("PUT", url, true);
      if (headers) {
        for (const [key, value] of Object.entries(headers)) {
          xhr.setRequestHeader(key, value);
        }
      }
      xhr.upload.onprogress = (ev) => {
        if (ev.lengthComputable && onProgress) {
          onProgress(Math.round((ev.loaded / ev.total) * 100));
        }
      };
      xhr.onload = () => {
        if (xhr.status >= 200 && xhr.status < 300) {
          onProgress?.(100);
          resolve();
        } else {
          reject(new Error(`Upload failed with status ${xhr.status}.`));
        }
      };
      xhr.onerror = () => reject(new Error("Network error while uploading file."));
      xhr.send(file);
    });
  },

  async completeUpload(fileId: string): Promise<StoredFile> {
    const res = await apiClient.request<DataResponse<StoredFile>>(
      `/v1/uploads/${encodeURIComponent(fileId)}/complete`,
      {
        method: "POST",
        auth: true,
      }
    );
    return res.data;
  },

  async getDownloadUrl(fileId: string): Promise<DownloadURLPayload> {
    const res = await apiClient.request<DataResponse<DownloadURLPayload>>(
      `/v1/files/${encodeURIComponent(fileId)}`,
      {
        method: "GET",
        auth: true,
      }
    );
    return res.data;
  },

  async setMyAvatar(fileId: string): Promise<User> {
    const res = await apiClient.request<DataResponse<User>>("/v1/users/me/avatar", {
      method: "PATCH",
      body: { file_id: fileId },
      auth: true,
    });
    return res.data;
  },

  async removeMyAvatar(): Promise<User> {
    const res = await apiClient.request<DataResponse<User>>("/v1/users/me/avatar", {
      method: "DELETE",
      auth: true,
    });
    return res.data;
  },
};
