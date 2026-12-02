"use client";

import { ArrowLeft, Check, ChevronDown, Eye, EyeOff, KeyRound, LoaderCircle, MapPin, ShieldCheck } from "lucide-react";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState, type FormEvent } from "react";
import type { Dictionary } from "@/i18n/dictionaries";
import { codeChannel } from "@/lib/login-channel";
import { locationFromPosition, locationStatusFromError, type LoginLocation } from "@/lib/login-location";
import { login, loginWithCode, requestLoginCode, type CodeChannel, type LoginCredentials } from "@/lib/auth";
import {
  isAvailableLoginRole,
  loginRoleIcons,
  loginRoleInputs,
  loginRoles,
  LOGIN_ROLE_KEY,
  savedLoginRole,
  type AvailableLoginRole,
  type LoginRole,
} from "@/lib/user-types";
import styles from "./login.module.css";

type Notice = { tone: "error" | "success" | "info" | "warning"; text: string };
type FieldErrors = { identifier?: string; password?: string; code?: string };
// الوقت عند إرسال الرمز (داخل معالج الزر، لا أثناء الرسم).
const clock = () => Date.now();
const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

function formatSeconds(seconds: number) {
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
}

type Props = { content: Dictionary["login"]; emailLogin: boolean; phoneLogin: boolean };

export default function LoginForm({ content, phoneLogin }: Props) {
  const router = useRouter();
  const codeRef = useRef<HTMLInputElement>(null);
  const [role, setRole] = useState<LoginRole>("employee");
  const [identifier, setIdentifier] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [code, setCode] = useState("");
  const [codeSent, setCodeSent] = useState(false);
  const [resendAt, setResendAt] = useState(0);
  const [now, setNow] = useState(0);
  const [remember, setRemember] = useState(true);
  const [location, setLocation] = useState<LoginLocation>({ status: "idle" });
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>({});
  const [notice, setNotice] = useState<Notice | null>(null);
  const [submitting, setSubmitting] = useState(false);

  // آخر نوع دخل به المستخدم؛ يُقرأ بعد التحميل حتى يطابق ما رسمه الخادم.
  useEffect(() => {
    let saved: string | null = null;
    try {
      saved = window.localStorage.getItem(LOGIN_ROLE_KEY);
    } catch {
      return;
    }
    // eslint-disable-next-line react-hooks/set-state-in-effect -- قيمة من تخزين المتصفح، لا تتوفر أثناء رسم الخادم.
    setRole(savedLoginRole(saved));
  }, []);

  function rememberRole() {
    try {
      window.localStorage.setItem(LOGIN_ROLE_KEY, role);
    } catch {
      // تخزين المتصفح ممنوع: تفتح الصفحة على «موظف» في المرة القادمة.
    }
  }

  const resendIn = Math.max(0, Math.ceil((resendAt - now) / 1000));

  useEffect(() => {
    if (!codeSent) return;
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [codeSent]);

  // الموقع إجباري: يُطلب تلقائياً عند فتح الصفحة، ولا يُفتح الدخول بدونه.
  function askLocation() {
    if (!("geolocation" in navigator)) {
      setLocation({ status: "unsupported" });
      return;
    }
    setLocation({ status: "asking" });
    navigator.geolocation.getCurrentPosition(
      (position) => setLocation(locationFromPosition(position)),
      (error) => setLocation({ status: locationStatusFromError(error) as "denied" | "unavailable" }),
      { enableHighAccuracy: true, timeout: 15000, maximumAge: 0 },
    );
  }

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- طلب إذن المتصفح عند فتح الصفحة.
    askLocation();
  }, []);


  const RoleIcon = loginRoleIcons[role];
  const value = identifier.trim();
  // البريد يدخل بكلمة السر مثل الرقم الوظيفي؛ الهاتف وحده يطلب رمزاً.
  const channel: CodeChannel | null = codeChannel(value, { phoneLogin });
  const viaCode = channel !== null;

  function identifierField(available: AvailableLoginRole) {
    const field = { invalid: content.invalidEmail, ...content.identifiers[available] };
    const alternatives = [
      // البريد بديل لاسم الدخول دائماً (مع كلمة السر).
      loginRoleInputs[available] !== "email" && content.alternatives.email,
      phoneLogin && content.alternatives.phone,
    ].filter(Boolean);
    if (!alternatives.length) return field;
    const extra = alternatives.map((alternative) => `${content.alternatives.or}${alternative}`).join("");
    return { ...field, label: field.label + extra, placeholder: field.placeholder + extra };
  }

  function changeIdentifier(next: string) {
    setIdentifier(next);
    if (codeSent) {
      setCodeSent(false);
      setCode("");
      setNotice(null);
    }
  }

  function changeRole(next: LoginRole) {
    setRole(next);
    changeIdentifier("");
    setFieldErrors({});
    setNotice(null);
  }

  function validateIdentifier(available: AvailableLoginRole): string | undefined {
    const field = identifierField(available);
    if (!value) return field.required;
    if (channel === "phone") return;
    if (loginRoleInputs[available] === "email" && !EMAIL_PATTERN.test(value)) return field.invalid;
  }

  async function sendCode(available: AvailableLoginRole) {
    const emailError = validateIdentifier(available);
    setFieldErrors({ identifier: emailError });
    if (emailError) return;

    setSubmitting(true);
    setNotice(null);
    const result = await requestLoginCode(channel!, value);
    setSubmitting(false);
    if (!result.ok && result.reason === "invalid") {
      setFieldErrors({ identifier: channel === "phone" ? content.emailCode.invalidPhone : content.invalidEmail });
      return;
    }
    if (!result.ok) {
      setNotice({ tone: "error", text: result.reason === "throttled" ? content.emailCode.errors.throttled : content.errors.unavailable });
      return;
    }
    const sentAt = clock();
    setNow(sentAt);
    setResendAt(sentAt + result.resendIn * 1000);
    setCode("");
    setCodeSent(true);
    setNotice({ tone: "info", text: (channel === "phone" ? content.emailCode.sentPhone : content.emailCode.sent).replace("{minutes}", String(Math.round(result.expiresIn / 60))) });
    requestAnimationFrame(() => codeRef.current?.focus());
  }

  async function verifyCode(available: AvailableLoginRole) {
    const errors: FieldErrors = {
      identifier: validateIdentifier(available),
      code: /^\d{6}$/.test(code) ? undefined : content.emailCode.codeRequired,
    };
    setFieldErrors(errors);
    if (errors.identifier || errors.code) return;

    setSubmitting(true);
    setNotice(null);
    const result = await loginWithCode(channel!, value, code, remember);
    if (result.ok) {
      setNotice({ tone: "success", text: content.success });
      rememberRole();
      router.replace("/");
      return;
    }
    setSubmitting(false);
    if (result.reason === "invalid_code") setFieldErrors({ code: content.emailCode.errors.invalid_code });
    else setNotice({ tone: "error", text: result.reason === "unavailable" ? content.errors.unavailable : content.emailCode.errors[result.reason] });
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!isAvailableLoginRole(role)) return;
    if (viaCode) {
      await (codeSent ? verifyCode(role) : sendCode(role));
      return;
    }

    const errors: FieldErrors = { identifier: validateIdentifier(role), password: password ? undefined : content.passwordRequired };
    setFieldErrors(errors);
    if (errors.identifier || errors.password) return;

    setSubmitting(true);
    setNotice(null);
    const credentials: LoginCredentials = { role, identifier: value };
    const result = await login(credentials, password, remember);

    if (result.ok) {
      setNotice({ tone: "success", text: content.success });
      rememberRole();
      router.replace("/");
      return;
    }
    setSubmitting(false);
    setNotice({ tone: "error", text: content.errors[result.reason] });
  }

  const available = isAvailableLoginRole(role) ? role : null;
  const field = available && identifierField(available);
  const emailInput = available !== null && loginRoleInputs[available] === "email" && !phoneLogin;
  const submitLabel = !viaCode ? content.submit : codeSent ? content.emailCode.verify : content.emailCode.send;
  const submittingLabel = viaCode && !codeSent ? content.emailCode.sending : content.submitting;

  return (
    <form className={styles.form} onSubmit={handleSubmit} noValidate>
      <div className={styles.formHeader}>
        <h2 className={styles.formTitle}>{content.title}</h2>
        <p className={styles.formSubtitle}>{content.subtitle}</p>
      </div>

      <div className={styles.field}>
        <label htmlFor="role" className={styles.label}>
          {content.role.label}
        </label>
        <div className={styles.inputWrap}>
          <RoleIcon className={styles.inputIcon} size={20} strokeWidth={1.7} aria-hidden />
          <select
            id="role"
            name="role"
            className={styles.select}
            value={role}
            onChange={(event) => changeRole(event.target.value as LoginRole)}
          >
            {loginRoles.map((option) => (
              <option key={option} value={option}>
                {content.role.options[option]}
              </option>
            ))}
          </select>
          <ChevronDown className={styles.selectChevron} size={18} strokeWidth={1.8} aria-hidden />
        </div>
      </div>

      {!field ? (
        <p key={role} className={`${styles.notice} ${styles.swap}`} data-tone="info" role="status">
          {content.role.unavailable.replace("{role}", content.role.options[role])}
        </p>
      ) : (
        <>
          <div key={role} className={`${styles.field} ${styles.swap}`}>
            <label htmlFor="identifier" className={styles.label}>
              {field.label}
              <span className={styles.required} aria-hidden>*</span>
            </label>
            <div className={styles.inputWrap} data-invalid={fieldErrors.identifier ? "" : undefined}>
              <RoleIcon className={styles.inputIcon} size={20} strokeWidth={1.7} aria-hidden />
              <input
                id="identifier"
                name="identifier"
                type={emailInput ? "email" : "text"}
                inputMode={emailInput || value.includes("@") ? "email" : undefined}
                dir="ltr"
                autoComplete="username"
                spellCheck={false}
                className={`${styles.input} ${styles.ltrInput}`}
                placeholder={field.placeholder}
                value={identifier}
                onChange={(event) => changeIdentifier(event.target.value)}
                aria-invalid={Boolean(fieldErrors.identifier)}
                aria-describedby={fieldErrors.identifier ? "identifier-error" : undefined}
                required
              />
            </div>
            {fieldErrors.identifier && (
              <p id="identifier-error" className={styles.fieldError}>
                {fieldErrors.identifier}
              </p>
            )}
          </div>

          {viaCode ? (
            codeSent && (
              <div className={`${styles.field} ${styles.swap}`}>
                <div className={styles.labelRow}>
                  <label htmlFor="code" className={styles.label}>
                    {content.emailCode.code}
                    <span className={styles.required} aria-hidden>*</span>
                  </label>
                  <button
                    type="button"
                    className={styles.forgot}
                    onClick={() => available && sendCode(available)}
                    disabled={resendIn > 0 || submitting}
                  >
                    {resendIn > 0 ? content.emailCode.resendIn.replace("{time}", formatSeconds(resendIn)) : content.emailCode.resend}
                  </button>
                </div>
                <div className={styles.inputWrap} data-invalid={fieldErrors.code ? "" : undefined}>
                  <ShieldCheck className={styles.inputIcon} size={20} strokeWidth={1.7} aria-hidden />
                  <input
                    ref={codeRef}
                    id="code"
                    name="code"
                    type="text"
                    inputMode="numeric"
                    autoComplete="one-time-code"
                    maxLength={6}
                    dir="ltr"
                    className={`${styles.input} ${styles.codeInput}`}
                    placeholder="••••••"
                    value={code}
                    onChange={(event) => setCode(event.target.value.replace(/\D/g, "").slice(0, 6))}
                    aria-invalid={Boolean(fieldErrors.code)}
                    aria-describedby={fieldErrors.code ? "code-error" : undefined}
                    required
                  />
                </div>
                {fieldErrors.code && (
                  <p id="code-error" className={styles.fieldError}>
                    {fieldErrors.code}
                  </p>
                )}
              </div>
            )
          ) : (
            <div className={styles.field}>
              <label htmlFor="password" className={styles.label}>
                {content.password}
                <span className={styles.required} aria-hidden>*</span>
              </label>
              <div className={styles.inputWrap} data-invalid={fieldErrors.password ? "" : undefined}>
                <KeyRound className={styles.inputIcon} size={20} strokeWidth={1.7} aria-hidden />
                <input
                  id="password"
                  name="password"
                  type={showPassword ? "text" : "password"}
                  autoComplete="current-password"
                  className={styles.input}
                  placeholder={content.passwordPlaceholder}
                  value={password}
                  onChange={(event) => setPassword(event.target.value)}
                  aria-invalid={Boolean(fieldErrors.password)}
                  aria-describedby={fieldErrors.password ? "password-error" : undefined}
                  required
                />
                <button
                  type="button"
                  className={styles.reveal}
                  onClick={() => setShowPassword((value) => !value)}
                  aria-label={showPassword ? content.hidePassword : content.showPassword}
                  aria-pressed={showPassword}
                >
                  {showPassword ? <EyeOff size={20} strokeWidth={1.7} /> : <Eye size={20} strokeWidth={1.7} />}
                </button>
              </div>
              {fieldErrors.password && (
                <p id="password-error" className={styles.fieldError}>
                  {fieldErrors.password}
                </p>
              )}
            </div>
          )}
        </>
      )}

      <div className={styles.options}>
        <label className={styles.checkbox}>
          <input type="checkbox" checked={remember} onChange={(event) => setRemember(event.target.checked)} />
          <span className={styles.checkboxBox} aria-hidden>
            <Check size={15} strokeWidth={3} />
          </span>
          {content.remember}
        </label>
        {!viaCode && (
          <button
            type="button"
            className={styles.forgot}
            onClick={() => setNotice({ tone: "info", text: content.forgotHint })}
          >
            {content.forgot}
          </button>
        )}
      </div>

      <div className={styles.location} data-state={location.status}>
        <span className={styles.locationIcon} aria-hidden>
          {location.status === "asking" ? <LoaderCircle className={styles.spinner} size={20} /> : location.status === "ready" ? <Check size={20} strokeWidth={2.2} /> : <MapPin size={20} strokeWidth={1.8} />}
        </span>
        <div className={styles.locationBody}>
          <p id="location-title" className={styles.locationTitle}>{content.location.title}</p>
          <p className={styles.locationText} role="status">{content.location.states[location.status]}</p>
        </div>
        {location.status === "ready" || location.status === "asking" ? null : (
          <button type="button" className={styles.locationRetry} onClick={askLocation}>
            <MapPin size={15} aria-hidden /> {location.status === "idle" ? content.location.allow : content.location.retry}
          </button>
        )}
      </div>

      {notice && (
        <p className={styles.notice} data-tone={notice.tone} role={notice.tone === "error" ? "alert" : "status"}>
          {notice.text}
        </p>
      )}

      <button type="submit" className={styles.submit} disabled={submitting || !available} aria-busy={submitting}>
        {submitting ? (
          <>
            <LoaderCircle className={styles.spinner} size={20} aria-hidden />
            {submittingLabel}
          </>
        ) : (
          <>
            {submitLabel}
            <ArrowLeft className={styles.submitArrow} size={20} strokeWidth={2} aria-hidden />
          </>
        )}
      </button>
    </form>
  );
}
