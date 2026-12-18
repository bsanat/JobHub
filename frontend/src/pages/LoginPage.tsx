import { zodResolver } from "@hookform/resolvers/zod";
import { Eye, EyeOff } from "lucide-react";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { z } from "zod";
import { useAuth } from "../app/authContext";
import { GoogleMark } from "../components/auth/GoogleMark";
import { Button, IconButton } from "../components/ui/Button";
import { Input } from "../components/ui/FormControls";
import { AuthShell } from "../layouts/AuthShell";
import { safeReturnTo } from "../lib/returnTo";
import { googleAuthConfigured, googleRedirectTo, neonAuth } from "../lib/neonAuth";
import { authErrorCode } from "./authUtils";
import { useCaptcha } from "../components/auth/useCaptcha";
import { onboardingDestination, onboardingPath } from "../lib/onboarding";

const schema = z.object({
  email: z.email(),
  password: z.string().min(1),
});

type LoginValues = z.infer<typeof schema>;

export function LoginPage() {
  const { t } = useTranslation();
  const auth = useAuth();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const [showPassword, setShowPassword] = useState(false);
  const [serverError, setServerError] = useState("");
  const captcha = useCaptcha();
  const { register, handleSubmit, formState } = useForm<LoginValues>({ resolver: zodResolver(schema), defaultValues: { email: "", password: "" } });

  const onSubmit = handleSubmit(async (values) => {
    setServerError("");
    try {
      const session = await auth.login({ ...values, captchaToken: captcha.token });
      const destination = onboardingDestination(params.get("returnTo"), session.user.role);
      navigate(session.onboardingRequired ? onboardingPath(destination) : destination, { replace: true });
    } catch (error) {
      const code = authErrorCode(error);
      captcha.reset();
      setServerError(code === "INVALID_CREDENTIALS" ? t("auth.errors.invalidCredentials") : code === "TOO_MANY_ATTEMPTS" ? t("auth.errors.tooMany") : code === "CAPTCHA_FAILED" ? t("auth.errors.captcha") : t("auth.errors.generic"));
    }
  });

  const startGoogleLogin = async () => {
    setServerError("");
    if (!googleAuthConfigured || !neonAuth) {
      setServerError(t("auth.errors.googleNotConfigured"));
      return;
    }
    const returnTo = safeReturnTo(params.get("returnTo"));
    try {
      const { error } = await neonAuth.signIn.social({
        provider: "google",
        callbackURL: googleRedirectTo(returnTo),
      });
      if (error) setServerError(t("auth.errors.google"));
    } catch {
      setServerError(t("auth.errors.google"));
    }
  };

  return (
    <AuthShell>
        <section className="auth-panel auth-panel--simple" aria-labelledby="login-title">
          <h1 id="login-title">{t("auth.loginTitle")}</h1>
          <p className="auth-lead">{t("auth.loginLead")}</p>
          {googleAuthConfigured ? (
            <>
              <button type="button" className="auth-google-button" onClick={startGoogleLogin}>
                <GoogleMark />
                {t("auth.googleLogin")}
              </button>
              <div className="auth-divider"><span>{t("auth.orEmail")}</span></div>
            </>
          ) : null}
          <form className="auth-form" onSubmit={onSubmit} noValidate>
            <Input label={t("auth.email")} type="email" autoComplete="email" error={formState.errors.email?.message ? t("auth.validation.email") : undefined} {...register("email")} />
            <div className="password-field">
              <Input label={t("auth.password")} type={showPassword ? "text" : "password"} autoComplete="current-password" error={formState.errors.password?.message ? t("auth.validation.passwordRequired") : undefined} {...register("password")} />
              <IconButton type="button" label={showPassword ? t("auth.hidePassword") : t("auth.showPassword")} icon={showPassword ? <EyeOff size={18} /> : <Eye size={18} />} variant="quiet" onClick={() => setShowPassword((value) => !value)} />
            </div>
            {serverError ? <p className="auth-error" role="alert">{serverError}</p> : null}
            {captcha.element}
            <Button type="submit" size="lg" isLoading={formState.isSubmitting} disabled={captcha.enabled && !captcha.token}>{t("auth.loginSubmit")}</Button>
          </form>
          <p className="auth-switch">{t("auth.noAccount")} <Link to={params.has("returnTo") ? `/register?returnTo=${encodeURIComponent(safeReturnTo(params.get("returnTo")))}` : "/register"}>{t("auth.registerLink")}</Link></p>
        </section>
    </AuthShell>
  );
}
