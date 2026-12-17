import { QueryClientProvider } from "@tanstack/react-query";
import { useState } from "react";
import { Toaster } from "sonner";

import { ErrorBoundary } from "@/components/error-boundary";
import { ThemeProvider, useTheme } from "@/components/theme-provider";
import { AuthProvider } from "@/features/auth/auth-context";
import { createQueryClient } from "@/lib/query-client";
import { AppRouter } from "@/routes/app-router";

function ThemedToaster() {
  const { theme } = useTheme();
  return <Toaster theme={theme} richColors closeButton position="top-right" />;
}

export function App() {
  const [queryClient] = useState(() => createQueryClient());

  return (
    <ErrorBoundary>
      <ThemeProvider>
        <QueryClientProvider client={queryClient}>
          <AuthProvider>
            <AppRouter />
            <ThemedToaster />
          </AuthProvider>
        </QueryClientProvider>
      </ThemeProvider>
    </ErrorBoundary>
  );
}
