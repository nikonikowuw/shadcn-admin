import { useMutation } from "@tanstack/react-query";
import { type FormEvent, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { resolveFieldErrorMessage } from "@/i18n/error-message";
import { type FieldErrorDetail, isApiError } from "@/lib/api-client";
import { formatDateTime, getBrowserTimeZone } from "@/lib/datetime";
import { useAuth } from "./auth-context";

export function SettingsPage() {
  const { t } = useTranslation();
  const { user, updateMe } = useAuth();
  const [displayName, setDisplayName] = useState(user?.display_name ?? "");
  const [fieldErrors, setFieldErrors] = useState<Record<string, FieldErrorDetail>>({});

  useEffect(() => {
    if (user) {
      setDisplayName(user.display_name);
    }
  }, [user]);

  const updateMutation = useMutation({
    mutationFn: (name: string) => updateMe({ display_name: name }),
    meta: { suppressErrorToast: true },
    onSuccess: () => {
      setFieldErrors({});
      toast.success(t("auth.profileUpdated"));
    },
    onError: (err) => {
      if (isApiError(err) && err.code === "VALIDATION_FAILED" && err.details.length > 0) {
        setFieldErrors(err.getFieldErrors());
        return;
      }
      toast.error(isApiError(err) ? err.message : t("errors.INTERNAL_ERROR"));
    },
  });

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setFieldErrors({});
    updateMutation.mutate(displayName);
  }

  return (
    <div className="max-w-3xl space-y-5">
      <div>
        <h2 className="text-xl font-semibold tracking-tight">{t("auth.settingsTitle")}</h2>
        <p className="text-sm text-muted-foreground">{t("auth.settingsSubtitle")}</p>
      </div>

      <Card>
        <form onSubmit={handleSubmit}>
          <CardHeader>
            <CardTitle>{user?.email}</CardTitle>
            <CardDescription className="flex flex-wrap items-center gap-3 pt-1">
              <span>
                {t("auth.role")}: <Badge variant="secondary">{user?.role}</Badge>
              </span>
              {user?.created_at ? (
                <span>
                  {t("auth.memberSince")}: {formatDateTime(user.created_at)}
                </span>
              ) : null}
            </CardDescription>
          </CardHeader>

          <CardContent className="space-y-4">
            <div className="space-y-1.5">
              <Label htmlFor="settings-display-name">{t("auth.displayName")}</Label>
              <Input
                id="settings-display-name"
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

            <div className="rounded-md border border-border bg-muted/40 px-3 py-2 text-xs text-muted-foreground">
              {t("auth.browserTimezone")}:{" "}
              <span className="font-mono text-foreground">{getBrowserTimeZone()}</span>
            </div>
          </CardContent>

          <CardFooter>
            <Button type="submit" disabled={updateMutation.isPending}>
              {updateMutation.isPending ? t("common.loading") : t("common.save")}
            </Button>
          </CardFooter>
        </form>
      </Card>
    </div>
  );
}
