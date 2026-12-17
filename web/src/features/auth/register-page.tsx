import { Languages, Moon, Sun } from "lucide-react";
import { type FormEvent, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate } from "react-router-dom";
import { toast } from "sonner";

import { useTheme } from "@/components/theme-provider";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { getActiveLocale, setAppLocale } from "@/i18n";
import { resolveApiErrorMessage, resolveFieldErrorMessage } from "@/i18n/error-message";
import { type FieldErrorDetail, isApiError } from "@/lib/api-client";
import { useAuth } from "./auth-context";

export function RegisterPage() {
  const { t } = useTranslation();
  const { register } = useAuth();
  const { theme, toggleTheme } = useTheme();
  const navigate = useNavigate();

  const [email, setEmail] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [password, setPassword] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, FieldErrorDetail>>({});

  const activeLocale = getActiveLocale();
  const nextLocale = activeLocale === "zh-CN" ? "en-US" : "zh-CN";

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSubmitting(true);
    setFormError(null);
    setFieldErrors({});

    try {
      await register({ email, password, display_name: displayName });
      toast.success(t("auth.registerSuccess"));
      navigate("/items", { replace: true });
    } catch (err) {
      if (isApiError(err)) {
        if (err.code === "VALIDATION_FAILED" && err.details.length > 0) {
          setFieldErrors(err.getFieldErrors());
        } else {
          setFormError(resolveApiErrorMessage(err, t));
        }
      } else {
        setFormError(t("errors.INTERNAL_ERROR"));
      }
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="grid min-h-screen lg:grid-cols-2">
      <div className="hidden flex-col justify-between bg-zinc-950 p-10 text-zinc-100 lg:flex">
        <div className="flex items-center gap-2.5">
          <span className="flex h-8 w-8 items-center justify-center rounded-md bg-white text-sm font-bold text-zinc-950">
            T
          </span>
          <span className="text-lg font-semibold tracking-tight">{t("app.name")}</span>
        </div>

        <div className="max-w-md space-y-3">
          <h2 className="text-2xl font-semibold leading-snug tracking-tight">
            {t("auth.brandHeadline")}
          </h2>
          <p className="text-sm leading-relaxed text-zinc-400">{t("auth.brandDescription")}</p>
        </div>

        <p className="text-xs text-zinc-500">{t("app.tagline")}</p>
      </div>

      <div className="relative flex flex-col justify-center bg-background px-6 py-12 sm:px-12">
        <div className="absolute top-5 right-5 flex items-center gap-2">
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

        <div className="mx-auto w-full max-w-sm space-y-6">
          <div className="space-y-1.5">
            <h1 className="text-2xl font-semibold tracking-tight">{t("auth.registerTitle")}</h1>
            <p className="text-sm text-muted-foreground">{t("auth.registerSubtitle")}</p>
          </div>

          <form onSubmit={handleSubmit} className="space-y-4">
            {formError ? (
              <div className="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
                {formError}
              </div>
            ) : null}

            <div className="space-y-1.5">
              <Label htmlFor="register-name">{t("auth.displayName")}</Label>
              <Input
                id="register-name"
                autoComplete="name"
                placeholder={t("auth.displayNamePlaceholder")}
                value={displayName}
                onChange={(e) => setDisplayName(e.target.value)}
                required
              />
              {fieldErrors.display_name ? (
                <p className="text-xs text-destructive">
                  {resolveFieldErrorMessage(
                    fieldErrors.display_name.tag,
                    fieldErrors.display_name.param,
                    t,
                  )}
                </p>
              ) : null}
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="register-email">{t("auth.email")}</Label>
              <Input
                id="register-email"
                type="email"
                autoComplete="email"
                placeholder={t("auth.emailPlaceholder")}
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                required
              />
              {fieldErrors.email ? (
                <p className="text-xs text-destructive">
                  {resolveFieldErrorMessage(fieldErrors.email.tag, fieldErrors.email.param, t)}
                </p>
              ) : null}
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="register-password">{t("auth.password")}</Label>
              <Input
                id="register-password"
                type="password"
                autoComplete="new-password"
                placeholder={t("auth.passwordPlaceholder")}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                required
                minLength={8}
              />
              {fieldErrors.password ? (
                <p className="text-xs text-destructive">
                  {resolveFieldErrorMessage(
                    fieldErrors.password.tag,
                    fieldErrors.password.param,
                    t,
                  )}
                </p>
              ) : null}
            </div>

            <Button type="submit" className="w-full" disabled={submitting}>
              {submitting ? t("common.loading") : t("auth.signUp")}
            </Button>
          </form>

          <p className="text-center text-sm text-muted-foreground">
            {t("auth.hasAccount")}{" "}
            <Link to="/login" className="font-medium text-foreground underline">
              {t("auth.signIn")}
            </Link>
          </p>
        </div>
      </div>
    </div>
  );
}
