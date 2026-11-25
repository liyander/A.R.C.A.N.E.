import { http, post } from "@/lib/http";

export const operatorApi = {
  authStatus: (signal?: AbortSignal) => http<{ initialized: boolean }>("/auth/status", signal ? { signal } : undefined),
  login: (username: string, password: string) => post<{ token: string }>("/auth/login", { username, password }),
  initPassword: (password: string) => post<{ token: string }>("/auth/init", { password }),
  changePassword: (oldPassword: string, newPassword: string) =>
    post<{ ok: boolean }>("/auth/change-password", { old_password: oldPassword, new_password: newPassword }),
};
