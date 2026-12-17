import { useQueryClient } from "@tanstack/react-query";
import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from "react";
import { useTranslation } from "react-i18next";
import { Navigate, Outlet, useLocation } from "react-router-dom";
import { toast } from "sonner";

import {
  clearAccessToken,
  configureApiClient,
  refreshAccessTokenSingleFlight,
  setAccessToken,
} from "@/lib/api-client";
import { authApi, type LoginInput, type RegisterInput, type UpdateMeInput, type User } from "./api";

interface AuthContextValue {
  user: User | null;
  isBootstrapping: boolean;
  isAuthenticated: boolean;
  login: (input: LoginInput) => Promise<User>;
  register: (input: RegisterInput) => Promise<User>;
  logout: () => Promise<void>;
  updateMe: (input: UpdateMeInput) => Promise<User>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const [user, setUser] = useState<User | null>(null);
  const [isBootstrapping, setIsBootstrapping] = useState(true);

  useEffect(() => {
    configureApiClient({
      onSessionRefreshed: (session) => {
        setAccessToken(session.access_token);
        setUser(session.user);
      },
      onSessionExpired: () => {
        clearAccessToken();
        setUser(null);
        queryClient.clear();
        toast.error(t("auth.sessionExpired"));
      },
    });
  }, [queryClient, t]);

  useEffect(() => {
    let active = true;
    (async () => {
      try {
        const session = await refreshAccessTokenSingleFlight();
        if (active) {
          setAccessToken(session.access_token);
          setUser(session.user);
        }
      } catch {
        if (active) {
          clearAccessToken();
          setUser(null);
        }
      } finally {
        if (active) {
          setIsBootstrapping(false);
        }
      }
    })();

    return () => {
      active = false;
    };
  }, []);

  const login = useCallback(async (input: LoginInput): Promise<User> => {
    const res = await authApi.login(input);
    setAccessToken(res.access_token);
    setUser(res.user);
    return res.user;
  }, []);

  const register = useCallback(async (input: RegisterInput): Promise<User> => {
    const res = await authApi.register(input);
    setAccessToken(res.access_token);
    setUser(res.user);
    return res.user;
  }, []);

  const logout = useCallback(async (): Promise<void> => {
    try {
      await authApi.logout();
    } finally {
      clearAccessToken();
      setUser(null);
      queryClient.clear();
    }
  }, [queryClient]);

  const updateMe = useCallback(async (input: UpdateMeInput): Promise<User> => {
    const updated = await authApi.updateMe(input);
    setUser(updated);
    return updated;
  }, []);

  const value = useMemo<AuthContextValue>(
    () => ({
      user,
      isBootstrapping,
      isAuthenticated: user !== null,
      login,
      register,
      logout,
      updateMe,
    }),
    [user, isBootstrapping, login, register, logout, updateMe],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error("useAuth must be used within AuthProvider");
  }
  return ctx;
}

export function ProtectedRoute() {
  const { isAuthenticated, isBootstrapping } = useAuth();
  const { t } = useTranslation();
  const location = useLocation();

  if (isBootstrapping) {
    return (
      <div className="flex min-h-screen items-center justify-center text-sm text-muted-foreground">
        {t("common.loading")}
      </div>
    );
  }

  if (!isAuthenticated) {
    return <Navigate to="/login" replace state={{ from: location }} />;
  }

  return <Outlet />;
}

export function PublicOnlyRoute() {
  const { isAuthenticated, isBootstrapping } = useAuth();
  const { t } = useTranslation();

  if (isBootstrapping) {
    return (
      <div className="flex min-h-screen items-center justify-center text-sm text-muted-foreground">
        {t("common.loading")}
      </div>
    );
  }

  if (isAuthenticated) {
    return <Navigate to="/items" replace />;
  }

  return <Outlet />;
}
