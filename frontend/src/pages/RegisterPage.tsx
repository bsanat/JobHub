import { zodResolver } from "@hookform/resolvers/zod";
import { ArrowLeft, BriefcaseBusiness, Eye, EyeOff, UserRound } from "lucide-react";
import { useState, type FormEvent } from "react";
import { useForm } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { z } from "zod";
import { useAuth } from "../app/authContext";
import type { UserRole } from "../api/models/auth";
import { GoogleMark } from "../components/auth/GoogleMark";
import { Button, IconButton } from "../components/ui/Button";
import { Input } from "../components/ui/FormControls";
import { AuthShell } from "../layouts/AuthShell";
import { safeReturnTo } from "../lib/returnTo";
import { googleAuthConfigured, googleRedirectTo, neonAuth, neonAuthConfigured } from "../lib/neonAuth";
import { authErrorCode, emailCodeSendErrorKey } from "./authUtils";
import { onboardingDestination, onboardingPath } from "../lib/onboarding";
import { useCaptcha } from "../components/auth/useCaptcha";

const emailSchema = z.object({ email: z.email() });
const detailsSchema = z.object({
  fullName: z.string().trim().min(1),
  password: z.string().min(10),
  confirmPassword: z.string().min(1),
  companyName: z.string().optional(),
}).refine((values) => values.password === values.confirmPassword, { path: ["confirmPassword"] });

type DetailsValues = z.infer<typeof detailsSchema>;
type Role = Extract<UserRole, "job_seeker" | "employer">;
// Sign-up order: email → code (only with Neon Auth) → account type → profile and password.
type Step = "email" | "code" | "role" | "details";
const verificationCodePattern = /^\d{6}$/;

export function RegisterPage() {
  const { t } = useTranslation();
  const auth = useAuth();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const [trap, setTrap] = useState("");
  const captcha = useCaptcha();
  const [step, setStep] = useState<Step>("email");
  const [email, setEmail] = useState("");
  const [emailToken, setEmailToken] = useState("");
  const [role, setRole] = useState<Role>(() => (params.get("role") === "employer" ? "employer" : "job_seeker"));
  const [showPassword, setShowPassword] = useState(false);
  const [serverError, setServerError] = useState("");
  const [verificationCode, setVerificationCode] = useState("");
  const [isBusy, setIsBusy] = useState(false);
  const [verificationNotice, setVerificationNotice] = useState("");
  const emailForm = useForm<{ email: string }>({ resolver: zodResolver(emailSchema), defaultValues: { email: "" } });
  const detailsForm = useForm<DetailsValues>({
    resolver: zodResolver(detailsSchema),
    defaultValues: { fullName: "", password: "", confirmPassword: "", companyName: "" },
  });

  const go = (next: Step) => {
    setServerError("");
    setVerificationNotice("");
    setStep(next);
  };

  const sendCode = async (address: string) => {
    const { error } = await neonAuth!.emailOtp.sendVerificationOtp({ email: address, type: "sign-in" });
    if (error) throw new Error(t(emailCodeSendErrorKey(error)));
  };

  const submitEmail = emailForm.handleSubmit(async (values) => {
    setServerError("");
    setEmail(values.email);
    if (!neonAuthConfigured || !neonAuth) {
      // Dev builds without Neon Auth skip the code; only a local development backend accepts this token.
      if (!import.meta.env.DEV) {
        setServerError(t("auth.errors.emailVerificationUnavailable"));
        return;
      }
      setEmailToken(`local-dev:${values.email}`);
      go("role");
      return;
    }
    try {
      await sendCode(values.email);
      setVerificationCode("");
      go("code");
    } catch (error) {
      setServerError(error instanceof Error && error.message ? error.message : t("auth.errors.codeSend"));
    }
  });

  const verifyCode = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setServerError("");
    if (!neonAuth || !verificationCodePattern.test(verificationCode)) {
      setServerError(t("auth.validation.verificationCode"));
      return;
    }
    setIsBusy(true);
    try {
      const { error } = await neonAuth.signIn.emailOtp({ email, otp: verificationCode });
      if (error) {
        setServerError(t("auth.errors.codeInvalid"));
        return;
      }
      const { data: token, error: tokenError } = await neonAuth.token();
      if (tokenError || !token?.token) throw new Error("Email verification token unavailable");
      setEmailToken(token.token);
      go("role");
    } catch {
      setServerError(t("auth.errors.codeInvalid"));
    } finally {
      setIsBusy(false);
    }
  };

  const resendCode = async () => {
    setServerError("");
    setIsBusy(true);
    try {
      await sendCode(email);
      setVerificationNotice(t("auth.codeResent"));
    } catch (error) {
      setServerError(error instanceof Error && error.message ? error.message : t("auth.errors.codeSend"));
    } finally {
      setIsBusy(false);
    }
  };

  const submitDetails = detailsForm.handleSubmit(async (values) => {
    setServerError("");
    if (role === "employer" && !values.companyName?.trim()) {
      setServerError(t("auth.validation.companyRequired"));
      return;
    }
    try {
      const session = await auth.register({
        fullName: values.fullName,
        email,
        password: values.password,
        role,
        companyName: values.companyName,
        emailVerificationToken: emailToken,
        website: trap,
        captchaToken: captcha.token,
      });
      if (neonAuth) await neonAuth.signOut();
      const destination = onboardingDestination(role === "employer" ? "/employer" : params.get("returnTo"), role);
      navigate(session.onboardingRequired ? onboardingPath(destination) : destination, { replace: true });
    } catch (error) {
      const code = authErrorCode(error);
      captcha.reset();
      // An expired or rejected email token can only be fixed by verifying the email again.
      if (code === "EMAIL_VERIFICATION_INVALID") go("email");
      setServerError(t(registrationErrorKey(code)));
    }
  });

  const startGoogleRegistration = async () => {
    setServerError("");
    if (!googleAuthConfigured || !neonAuth) {
      setServerError(t("auth.errors.googleNotConfigured"));
      return;
    }
    const returnTo = safeReturnTo(params.get("returnTo"));
    try {
      const { error } = await neonAuth.signIn.social({ provider: "google", callbackURL: googleRedirectTo(returnTo) });
      if (error) setServerError(t("auth.errors.google"));
    } catch {
      setServerError(t("auth.errors.google"));
    }
  };

  const back = (target: Step) => (
    <button type="button" className="auth-back" onClick={() => go(target)}>
      <ArrowLeft size={16} aria-hidden="true" />
      {t("auth.back")}
    </button>
  );
  const error = serverError ? <p className="auth-error" role="alert">{serverError}</p> : null;
  const stepNumber = { email: 1, code: 1, role: 2, details: 3 }[step];

  return (
    <AuthShell>
      <section className="auth-panel auth-panel--simple" aria-labelledby="register-title">
        <p className="auth-step">{t("auth.stepOf", { step: stepNumber, total: 3 })}</p>

        {step === "email" ? (
          <>
            <h1 id="register-title">{t("auth.registerTitle")}</h1>
            <p className="auth-lead">{t("auth.registerLead")}</p>
            {googleAuthConfigured ? (
              <>
                <button type="button" className="auth-google-button" onClick={startGoogleRegistration}>
                  <GoogleMark />
                  {t("auth.googleRegister")}
                </button>
                <div className="auth-divider"><span>{t("auth.orEmail")}</span></div>
              </>
            ) : null}
            <form className="auth-form" onSubmit={submitEmail} noValidate>
              <Input label={t("auth.email")} type="email" autoComplete="email" error={emailForm.formState.errors.email ? t("auth.validation.email") : undefined} {...emailForm.register("email")} />
              {error}
              <Button type="submit" size="lg" isLoading={emailForm.formState.isSubmitting}>{t("auth.continue")}</Button>
            </form>
            <p className="auth-switch">{t("auth.hasAccount")} <Link to={params.has("returnTo") ? `/login?returnTo=${encodeURIComponent(safeReturnTo(params.get("returnTo")))}` : "/login"}>{t("auth.loginLink")}</Link></p>
          </>
        ) : null}

        {step === "code" ? (
          <form className="auth-form" onSubmit={verifyCode} noValidate>
            {back("email")}
            <h1 id="register-title">{t("auth.verificationCode")}</h1>
            <p className="auth-lead">{t("auth.verificationDescription", { email })}</p>
            <div className="ui-field">
              <label className="ui-label" htmlFor="verification-code">{t("auth.verificationCode")}</label>
              <div className="auth-code-input">
                {Array.from({ length: 6 }, (_, index) => <span key={index} aria-hidden="true">{verificationCode[index] ?? ""}</span>)}
                <input
                  id="verification-code"
                  value={verificationCode}
                  onChange={(event) => setVerificationCode(event.target.value.replace(/\D/g, "").slice(0, 6))}
                  inputMode="numeric"
                  pattern="[0-9]*"
                  autoComplete="one-time-code"
                  maxLength={6}
                />
              </div>
            </div>
            {error}
            {verificationNotice ? <p className="auth-success" role="status">{verificationNotice}</p> : null}
            <Button type="submit" size="lg" isLoading={isBusy}>{t("auth.continue")}</Button>
            <Button type="button" variant="quiet" disabled={isBusy} onClick={resendCode}>{t("auth.resendCode")}</Button>
          </form>
        ) : null}

        {step === "role" ? (
          <div className="auth-form">
            {back("email")}
            <h1 id="register-title">{t("auth.chooseRole")}</h1>
            <p className="auth-lead">{email}</p>
            <div className="auth-role-cards" role="radiogroup" aria-label={t("auth.chooseRole")}>
              {(["job_seeker", "employer"] as const).map((value) => (
                <button key={value} type="button" role="radio" aria-checked={role === value} className="auth-role-card" onClick={() => { setRole(value); go("details"); }}>
                  {value === "job_seeker" ? <UserRound size={24} aria-hidden="true" /> : <BriefcaseBusiness size={24} aria-hidden="true" />}
                  <strong>{t(`auth.roles.${value}`)}</strong>
                  <span>{t(`auth.roleHints.${value}`)}</span>
                </button>
              ))}
            </div>
          </div>
        ) : null}

        {step === "details" ? (
          <form className="auth-form" onSubmit={submitDetails} noValidate>
            {back("role")}
            <h1 id="register-title">{t("auth.detailsTitle")}</h1>
            <p className="auth-lead">{t(`auth.roles.${role}`)} · {email}</p>
            {/* Bot trap: off screen and out of the tab order, so only bots fill it. */}
            <input className="auth-trap" type="text" name="website" tabIndex={-1} autoComplete="off" aria-hidden="true" value={trap} onChange={(event) => setTrap(event.target.value)} />
            <Input label={t("auth.fullName")} autoComplete="name" error={detailsForm.formState.errors.fullName ? t("auth.validation.fullName") : undefined} {...detailsForm.register("fullName")} />
            {role === "employer" ? <Input label={t("auth.companyName")} autoComplete="organization" error={serverError === t("auth.validation.companyRequired") ? serverError : undefined} {...detailsForm.register("companyName")} /> : null}
            <div className="password-field">
              <Input label={t("auth.password")} type={showPassword ? "text" : "password"} autoComplete="new-password" error={detailsForm.formState.errors.password ? t("auth.validation.passwordPolicy") : undefined} {...detailsForm.register("password")} />
              <IconButton type="button" label={showPassword ? t("auth.hidePassword") : t("auth.showPassword")} icon={showPassword ? <EyeOff size={18} /> : <Eye size={18} />} variant="quiet" onClick={() => setShowPassword((value) => !value)} />
            </div>
            <Input label={t("auth.confirmPassword")} type={showPassword ? "text" : "password"} autoComplete="new-password" error={detailsForm.formState.errors.confirmPassword ? t("auth.validation.passwordMatch") : undefined} {...detailsForm.register("confirmPassword")} />
            {serverError && serverError !== t("auth.validation.companyRequired") ? error : null}
            {captcha.element}
            <Button type="submit" size="lg" isLoading={detailsForm.formState.isSubmitting} disabled={captcha.enabled && !captcha.token}>{t("auth.registerSubmit")}</Button>
          </form>
        ) : null}
      </section>
    </AuthShell>
  );
}

function registrationErrorKey(code: string | undefined) {
  if (code === "TOO_MANY_ATTEMPTS") return "auth.errors.tooMany";
  if (code === "CAPTCHA_FAILED") return "auth.errors.captcha";
  if (code === "EMAIL_ALREADY_EXISTS") return "auth.errors.emailExists";
  if (code === "EMAIL_VERIFICATION_INVALID") return "auth.errors.codeInvalid";
  if (code === "EMAIL_VERIFICATION_UNAVAILABLE") return "auth.errors.emailVerificationUnavailable";
  return "auth.errors.generic";
}
