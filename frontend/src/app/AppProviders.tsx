import { QueryClientProvider } from "@tanstack/react-query";
import { Analytics, type BeforeSendEvent } from "@vercel/analytics/react";
import type { PropsWithChildren } from "react";
import { ToastProvider } from "../components/ui/Toast";
import "../i18n/i18n";
import { queryClient } from "../lib/queryClient";
import { AuthProvider } from "./AuthProvider";

// Page addresses go to Vercel Web Analytics without the query string and hash:
// those can hold one-time tokens (alert links, sign-in) and search text.
function withoutQuery(event: BeforeSendEvent): BeforeSendEvent {
  return { ...event, url: event.url.split(/[?#]/)[0] };
}

export function AppProviders({ children }: PropsWithChildren) {
  return (
    <QueryClientProvider client={queryClient}>
      <ToastProvider>
        <AuthProvider>{children}</AuthProvider>
      </ToastProvider>
      <Analytics beforeSend={withoutQuery} />
    </QueryClientProvider>
  );
}
