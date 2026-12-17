import { apiClient, type RefreshedSessionPayload } from "@/lib/api-client";

export interface User {
  id: string;
  email: string;
  display_name: string;
  role: "user" | "admin";
  created_at: string;
  updated_at: string;
}

export type AuthResponse = RefreshedSessionPayload;

export interface LoginInput {
  email: string;
  password: string;
}

export interface RegisterInput {
  email: string;
  password: string;
  display_name: string;
}

export interface UpdateMeInput {
  display_name: string;
}

export const authApi = {
  login: (input: LoginInput) => apiClient.post<AuthResponse>("/auth/login", input),
  register: (input: RegisterInput) => apiClient.post<AuthResponse>("/auth/register", input),
  logout: () => apiClient.post<void>("/auth/logout"),
  getMe: () => apiClient.get<User>("/auth/me"),
  updateMe: (input: UpdateMeInput) => apiClient.patch<User>("/auth/me", input),
};
