import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, unwrap, type Schemas } from "./api/client";

export type Me = Schemas["Me"];
export type UserView = Schemas["UserView"];
export type SessionView = Schemas["SessionView"];
export type ApiToken = Schemas["APIToken"];
export type AuthStatus = Schemas["AuthStatusOutputBody"];

export const AUTH_KEY = ["auth-status"] as const;

/** Mode, setup state and the signed-in user. Refetched whenever any request returns 401. */
export function useAuthStatus() {
  return useQuery({
    queryKey: AUTH_KEY,
    queryFn: async () => unwrap(await api.GET("/api/v1/auth/status")),
    staleTime: 60_000,
    retry: 2,
  });
}

/** The signed-in user, or null (auth disabled shows as an anonymous admin). */
export function useMe(): Me | null {
  return useAuthStatus().data?.user ?? null;
}

/** Viewers are read-only; the server enforces it, the UI disables controls to match. */
export function useCanEdit(): boolean {
  const me = useMe();
  return !me || me.role === "admin";
}

export const VIEWER_HINT = "Viewers have read-only access; ask an admin";

function useAuthMutation<TArgs, TOut>(fn: (args: TArgs) => Promise<TOut>, opts: { clearAll?: boolean } = {}) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: async () => {
      if (opts.clearAll) qc.removeQueries({ predicate: (q) => q.queryKey[0] !== AUTH_KEY[0] });
      await qc.invalidateQueries({ queryKey: AUTH_KEY });
    },
  });
}

export function useLogin() {
  return useAuthMutation(async (body: { username: string; password: string }) => unwrap(await api.POST("/api/v1/auth/login", { body })), { clearAll: true });
}

export function useSetup() {
  return useAuthMutation(async (body: { code: string; username: string; password: string }) => unwrap(await api.POST("/api/v1/auth/setup", { body })), {
    clearAll: true,
  });
}

export function useLogout() {
  return useAuthMutation(async () => unwrap(await api.POST("/api/v1/auth/logout")), { clearAll: true });
}

export function useChangePassword() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: { current: string; new: string }) => unwrap(await api.POST("/api/v1/auth/password", { body })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["sessions"] }),
  });
}

export function useSessions() {
  return useQuery({ queryKey: ["sessions"], queryFn: async () => unwrap(await api.GET("/api/v1/auth/sessions")) ?? [] });
}

export function useRevokeSession() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (id: number | "others") =>
      id === "others"
        ? unwrap(await api.POST("/api/v1/auth/sessions/revoke-others"))
        : unwrap(await api.DELETE("/api/v1/auth/sessions/{id}", { params: { path: { id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["sessions"] }),
  });
}

export function useTokens() {
  return useQuery({ queryKey: ["tokens"], queryFn: async () => unwrap(await api.GET("/api/v1/auth/tokens")) ?? [] });
}

export function useCreateToken() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: { name: string; expiresInDays?: number }) => unwrap(await api.POST("/api/v1/auth/tokens", { body })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["tokens"] }),
  });
}

export function useDeleteToken() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (id: number) => unwrap(await api.DELETE("/api/v1/auth/tokens/{id}", { params: { path: { id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["tokens"] }),
  });
}

export function useUsers(enabled: boolean) {
  return useQuery({ queryKey: ["users"], queryFn: async () => unwrap(await api.GET("/api/v1/users")) ?? [], enabled });
}

export function useCreateUser() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: { username: string; password: string; role: "admin" | "viewer" }) => unwrap(await api.POST("/api/v1/users", { body })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["users"] }),
  });
}

export function useUpdateUser() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, ...body }: { id: number; role?: "admin" | "viewer"; disabled?: boolean; password?: string }) =>
      unwrap(await api.PATCH("/api/v1/users/{id}", { params: { path: { id } }, body })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["users"] }),
  });
}

export function useDeleteUser() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (id: number) => unwrap(await api.DELETE("/api/v1/users/{id}", { params: { path: { id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["users"] }),
  });
}
