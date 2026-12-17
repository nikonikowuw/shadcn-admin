import type { TFunction } from "i18next";
import i18n from "./index";

export interface ErrorLike {
  code?: string;
  message?: string;
}

// Resolve frontend dictionary translation first; if a new backend code is not yet
// mapped on the client, fall back to the backend's Accept-Language localized message.
export function resolveApiErrorMessage(err: ErrorLike, t: TFunction): string {
  if (err.code) {
    const key = `errors.${err.code}`;
    if (i18n.exists(key)) {
      return t(key);
    }
  }
  if (err.message) {
    return err.message;
  }
  return t("errors.INTERNAL_ERROR");
}

export function resolveFieldErrorMessage(
  tag: string,
  param: string | undefined,
  t: TFunction,
): string {
  const key = `validation.${tag}`;
  if (i18n.exists(key)) {
    return t(key, { param: param ?? "" });
  }
  return t("validation.default");
}
