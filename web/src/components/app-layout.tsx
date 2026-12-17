import { Clock, Languages, LayoutGrid, LogOut, Menu, Moon, Settings, Sun, X } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, NavLink, Outlet, useLocation, useNavigate } from "react-router-dom";
import { toast } from "sonner";

import { useTheme } from "@/components/theme-provider";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useAuth } from "@/features/auth/auth-context";
import { getActiveLocale, setAppLocale } from "@/i18n";
import { getBrowserTimeZone } from "@/lib/datetime";
import { cn } from "@/lib/utils";

export function AppLayout() {
  const { t } = useTranslation();
  const { user, logout } = useAuth();
  const { theme, toggleTheme } = useTheme();
  const navigate = useNavigate();
  const location = useLocation();
  const [mobileNavOpen, setMobileNavOpen] = useState(false);

  const activeLocale = getActiveLocale();
  const nextLocale = activeLocale === "zh-CN" ? "en-US" : "zh-CN";

  const currentPageTitle = location.pathname.startsWith("/settings")
    ? t("nav.settings")
    : t("nav.items");

  async function handleLogout() {
    await logout();
    toast.success(t("auth.logoutSuccess"));
    navigate("/login", { replace: true });
  }

  const sidebarContent = (
    <div className="flex h-full flex-col justify-between">
      <div>
        <div className="flex h-14 items-center justify-between border-b border-border px-4">
          <Link
            to="/items"
            className="flex items-center gap-2.5 font-semibold tracking-tight"
            onClick={() => setMobileNavOpen(false)}
          >
            <span className="flex h-7 w-7 items-center justify-center rounded-md bg-primary text-xs font-bold text-primary-foreground">
              T
            </span>
            <span className="text-sm font-semibold">{t("app.name")}</span>
          </Link>
          <Button
            variant="ghost"
            size="icon"
            className="lg:hidden"
            onClick={() => setMobileNavOpen(false)}
            aria-label="Close"
          >
            <X className="h-4 w-4" />
          </Button>
        </div>

        <nav className="space-y-6 px-3 py-4">
          <div className="space-y-1">
            <p className="px-2.5 pb-1 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
              {t("nav.workspace")}
            </p>
            <NavLink
              to="/items"
              onClick={() => setMobileNavOpen(false)}
              className={({ isActive }) =>
                cn(
                  "flex items-center gap-2.5 rounded-md px-2.5 py-2 text-sm font-medium transition-colors",
                  isActive
                    ? "bg-primary text-primary-foreground"
                    : "text-muted-foreground hover:bg-accent hover:text-accent-foreground",
                )
              }
            >
              <LayoutGrid className="h-4 w-4" />
              <span>{t("nav.items")}</span>
            </NavLink>
          </div>

          <div className="space-y-1">
            <p className="px-2.5 pb-1 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
              {t("nav.system")}
            </p>
            <NavLink
              to="/settings"
              onClick={() => setMobileNavOpen(false)}
              className={({ isActive }) =>
                cn(
                  "flex items-center gap-2.5 rounded-md px-2.5 py-2 text-sm font-medium transition-colors",
                  isActive
                    ? "bg-primary text-primary-foreground"
                    : "text-muted-foreground hover:bg-accent hover:text-accent-foreground",
                )
              }
            >
              <Settings className="h-4 w-4" />
              <span>{t("nav.settings")}</span>
            </NavLink>
          </div>
        </nav>
      </div>

      <div className="border-t border-border p-3">
        {user ? (
          <div className="mb-2.5 flex items-center justify-between gap-2 rounded-md bg-muted/50 px-2.5 py-2">
            <div className="min-w-0">
              <p className="truncate text-sm font-medium">{user.display_name}</p>
              <p className="truncate text-xs text-muted-foreground">{user.email}</p>
            </div>
            <Badge variant="outline" className="shrink-0">
              {user.role}
            </Badge>
          </div>
        ) : null}
        <Button
          variant="ghost"
          size="sm"
          className="w-full justify-start text-muted-foreground hover:text-foreground"
          onClick={() => void handleLogout()}
          aria-label={t("nav.signOut")}
        >
          <LogOut className="h-4 w-4" />
          <span>{t("nav.signOut")}</span>
        </Button>
      </div>
    </div>
  );

  return (
    <div className="flex min-h-screen bg-muted/30 text-foreground">
      {/* Desktop persistent sidebar */}
      <aside className="hidden w-60 shrink-0 border-r border-border bg-card lg:block">
        <div className="sticky top-0 h-screen">{sidebarContent}</div>
      </aside>

      {/* Mobile slide-over sidebar */}
      {mobileNavOpen ? (
        <div className="fixed inset-0 z-40 flex lg:hidden">
          <div
            className="fixed inset-0 bg-black/50"
            onClick={() => setMobileNavOpen(false)}
            aria-hidden="true"
          />
          <aside className="relative z-50 w-64 border-r border-border bg-card shadow-xl">
            {sidebarContent}
          </aside>
        </div>
      ) : null}

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-20 flex h-14 items-center justify-between gap-4 border-b border-border bg-card/95 px-4 backdrop-blur-xs sm:px-6">
          <div className="flex items-center gap-3">
            <Button
              variant="ghost"
              size="icon"
              className="lg:hidden"
              onClick={() => setMobileNavOpen(true)}
              aria-label={t("nav.openMenu")}
            >
              <Menu className="h-4 w-4" />
            </Button>
            <h1 className="text-sm font-semibold tracking-tight">{currentPageTitle}</h1>
          </div>

          <div className="flex items-center gap-2">
            <span className="hidden items-center gap-1.5 rounded-md border border-border bg-muted/40 px-2.5 py-1 font-mono text-xs text-muted-foreground md:inline-flex">
              <Clock className="h-3.5 w-3.5" />
              <span>{getBrowserTimeZone()}</span>
            </span>

            <Button
              variant="outline"
              size="sm"
              onClick={() => void setAppLocale(nextLocale)}
              aria-label={t("nav.language")}
            >
              <Languages className="h-4 w-4" />
              <span>{activeLocale === "zh-CN" ? "EN" : "中文"}</span>
            </Button>

            <Button
              variant="outline"
              size="icon"
              onClick={toggleTheme}
              aria-label={theme === "dark" ? t("nav.themeDark") : t("nav.themeLight")}
            >
              {theme === "dark" ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
            </Button>
          </div>
        </header>

        <main className="flex-1 p-4 sm:p-6">
          <div className="mx-auto max-w-7xl">
            <Outlet />
          </div>
        </main>
      </div>
    </div>
  );
}
