import { MutationCache, QueryCache, QueryClient } from "@tanstack/react-query";
import { toast } from "sonner";

import i18n from "@/i18n";
import { resolveApiErrorMessage } from "@/i18n/error-message";
import { isApiError } from "./api-client";

declare module "@tanstack/react-query" {
  interface Register {
    queryMeta: {
      suppressErrorToast?: boolean;
    };
    mutationMeta: {
      suppressErrorToast?: boolean;
    };
  }
}

function handleGlobalError(error: unknown, meta?: { suppressErrorToast?: boolean }): void {
  if (meta?.suppressErrorToast) {
    return;
  }

  if (isApiError(error)) {
    // Forms handling VALIDATION_FAILED inline suppress duplicate global toasts via meta,
    // or still avoid noisy popups when details exist for field-level display.
    if (error.code === "VALIDATION_FAILED" && error.details.length > 0) {
      return;
    }
    const text = resolveApiErrorMessage(error, i18n.t.bind(i18n));
    toast.error(text, {
      description: error.requestId
        ? i18n.t("common.requestId", { id: error.requestId })
        : undefined,
    });
    return;
  }

  toast.error(i18n.t("errors.INTERNAL_ERROR"));
}

export function createQueryClient(): QueryClient {
  return new QueryClient({
    queryCache: new QueryCache({
      onError: (error, query) => {
        handleGlobalError(error, query.meta);
      },
    }),
    mutationCache: new MutationCache({
      onError: (error, _variables, _context, mutation) => {
        handleGlobalError(error, mutation.meta);
      },
    }),
    defaultOptions: {
      queries: {
        retry: (failureCount, error) => {
          if (isApiError(error) && error.status >= 400 && error.status < 500) {
            return false;
          }
          return failureCount < 1;
        },
        staleTime: 30_000,
        refetchOnWindowFocus: false,
      },
    },
  });
}
