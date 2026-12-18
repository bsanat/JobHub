import { useQuery } from "@tanstack/react-query";
import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { apiClient } from "../../api/client";

interface Turnstile {
  render: (el: HTMLElement, options: Record<string, unknown>) => string;
  reset: (id: string) => void;
  remove: (id: string) => void;
}
declare global {
  interface Window { turnstile?: Turnstile }
}

const scriptUrl = "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit";
let scriptLoad: Promise<void> | undefined;

function loadScript() {
  scriptLoad ??= new Promise<void>((resolve, reject) => {
    const script = document.createElement("script");
    script.src = scriptUrl;
    script.async = true;
    script.onload = () => resolve();
    script.onerror = () => { scriptLoad = undefined; reject(new Error("captcha script failed")); };
    document.head.appendChild(script);
  });
  return scriptLoad;
}

/**
 * Cloudflare Turnstile for login and registration. When the server has no keys
 * it is off: enabled is false and the widget renders nothing.
 */
export function useCaptcha() {
  const { i18n } = useTranslation();
  const config = useQuery({
    queryKey: ["captcha-config"],
    queryFn: async () => (await apiClient.get<{ site_key: string }>("/auth/captcha")).data.site_key,
    staleTime: Infinity,
  });
  const siteKey = config.data ?? "";
  // A state ref, so the widget renders whenever its box mounts (e.g. a later form step).
  const [box, setBox] = useState<HTMLDivElement | null>(null);
  const widget = useRef<string | undefined>(undefined);
  const [token, setToken] = useState("");

  useEffect(() => {
    if (!siteKey || !box) return;
    let cancelled = false;
    void loadScript().then(() => {
      if (cancelled || !window.turnstile) return;
      widget.current = window.turnstile.render(box, {
        sitekey: siteKey,
        // Turnstile has no Kazakh; "auto" follows the browser.
        language: i18n.language.startsWith("kk") ? "auto" : "ru",
        callback: (value: string) => setToken(value),
        "expired-callback": () => setToken(""),
        "error-callback": () => setToken(""),
      });
    });
    return () => {
      cancelled = true;
      if (widget.current) window.turnstile?.remove(widget.current);
      widget.current = undefined;
    };
  }, [siteKey, box, i18n.language]);

  // A token works once: after a failed attempt the widget must be solved again.
  const reset = useCallback(() => {
    setToken("");
    if (widget.current) window.turnstile?.reset(widget.current);
  }, []);

  const element = siteKey ? <div ref={setBox} className="auth-captcha" /> : null;
  return { enabled: Boolean(siteKey), token, element, reset };
}
