import { type FormEvent, useEffect, useRef, useState } from "react";
import { ArrowLeft, MailQuestion, TriangleAlert } from "lucide-react";
import { useTranslation } from "react-i18next";

import { ShadcnButton, ShadcnInput, ShadcnPasswordInput, useShadcnFeedback } from "@/components/ui/shadcn";

import type { AuthView } from "@/lib/auth-entry";
import { resetPassword, sendPasswordResetEmailCode, type AuthSettings } from "@/services/api/auth";
import { emptyVerification } from "@/services/api/verification";
import { AuthNotice } from "./auth-form-parts";
import { CaptchaCancelledError, useAuthCaptcha } from "./use-auth-captcha";
import { VerificationFields } from "./verification-fields";

type RecoveryStage = "request" | "reset";
type RecoveryProps = { settings: AuthSettings | null; onViewChange: (view: AuthView) => void };

export function AuthRecoveryForm(props: RecoveryProps) {
    const { t } = useTranslation();
    const [choice, setChoice] = useState<"sms" | "email">("sms");
    const sms = props.settings?.smsPasswordReset;
    const email = props.settings?.emailEnabled;
    return (
        <>
            {sms && email && (
                <div className="auth-form-aside flex gap-2" role="group" aria-label={t("auth.panel.recoveryTitle")}>
                    {(["sms", "email"] as const).map((method) => (
                        <ShadcnButton key={method} variant={choice === method ? "primary" : "outline"} size="sm" aria-pressed={choice === method} onClick={() => setChoice(method)}>
                            {t(method === "sms" ? "auth.verification.smsCode" : "auth.verification.emailCode")}
                        </ShadcnButton>
                    ))}
                </div>
            )}
            {sms && (!email || choice === "sms") ? <SMSRecoveryForm {...props} /> : <EmailRecoveryForm {...props} />}
        </>
    );
}

function SMSRecoveryForm({ settings, onViewChange }: RecoveryProps) {
    const { t } = useTranslation();
    const { message } = useShadcnFeedback();
    const captcha = useAuthCaptcha(settings?.captcha, "sms-password-recovery");
    const [draft, setDraft] = useState({ ...emptyVerification });
    const [password, setPassword] = useState("");
    const [confirm, setConfirm] = useState("");
    const [busy, setBusy] = useState(false);
    const submit = async (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        if (!draft.ticket || busy) return;
        if (password !== confirm) {
            message.error(t("auth.recovery.mismatch"));
            return;
        }
        setBusy(true);
        try {
            await resetPassword({ phone: draft.phone, ticket: draft.ticket, smsCode: draft.smsCode, password });
            message.success(t("auth.recovery.success"));
            onViewChange("login");
        } catch (error) {
            message.error(error instanceof Error ? error.message : t("auth.recovery.failed"));
        } finally {
            setBusy(false);
        }
    };
    return (
        <form className="auth-form" onSubmit={submit}>
            <VerificationFields method="sms" purpose="password_reset" value={draft} onChange={setDraft} disabled={busy} captcha={captcha} />
            {captcha.widget}
            <ShadcnPasswordInput className="h-11" required minLength={8} autoComplete="new-password" aria-label={t("auth.recovery.newPassword")} placeholder={t("auth.recovery.passwordPlaceholder")} value={password} onChange={(e) => setPassword(e.target.value)} />
            <ShadcnPasswordInput className="h-11" required autoComplete="new-password" aria-label={t("auth.recovery.confirmPassword")} placeholder={t("auth.recovery.confirmPlaceholder")} value={confirm} onChange={(e) => setConfirm(e.target.value)} />
            <ShadcnButton variant="primary" type="submit" size="lg" className="w-full" loading={busy} disabled={!draft.ticket || draft.smsCode.length !== 6}>
                {t("auth.recovery.submit")}
            </ShadcnButton>
            <div className="auth-form-switch">
                <button type="button" className="auth-form-link has-icon" onClick={() => onViewChange("login")}>
                    <ArrowLeft className="size-3.5" aria-hidden />
                    {t("auth.recovery.back")}
                </button>
            </div>
        </form>
    );
}

function EmailRecoveryForm({ settings, onViewChange }: RecoveryProps) {
    const { message } = useShadcnFeedback();
    const { t } = useTranslation();
    const [stage, setStage] = useState<RecoveryStage>("request");
    const [email, setEmail] = useState("");
    const [emailCode, setEmailCode] = useState("");
    const [password, setPassword] = useState("");
    const [confirmPassword, setConfirmPassword] = useState("");
    const [sendingCode, setSendingCode] = useState(false);
    const [submitting, setSubmitting] = useState(false);
    const [countdown, setCountdown] = useState(0);
    const sendingRef = useRef(false);
    const captcha = useAuthCaptcha(settings?.captcha, `password-recovery:${stage}`);
    // 配置读取失败时不预先禁用，由找回接口给出真实结果。
    const emailDisabled = settings?.emailEnabled === false;

    useEffect(() => {
        if (countdown <= 0) return;
        const timer = window.setInterval(() => setCountdown((value) => Math.max(0, value - 1)), 1000);
        return () => window.clearInterval(timer);
    }, [countdown]);

    const sendCode = async (advance: boolean) => {
        if (sendingRef.current || countdown > 0 || captcha.busy) return;
        const normalizedEmail = email.trim();
        if (!normalizedEmail) {
            message.warning(t("auth.recovery.needEmail"));
            return;
        }
        sendingRef.current = true;
        setSendingCode(true);
        try {
            await captcha.run((proof) => {
                // An ambiguous send may already have delivered mail; retain its cooldown.
                setCountdown(60);
                return sendPasswordResetEmailCode(normalizedEmail, proof);
            });
            setEmail(normalizedEmail);
            setCountdown(60);
            if (advance) setStage("reset");
            message.success(t("auth.recovery.sent"));
        } catch (error) {
            if (error instanceof CaptchaCancelledError) return;
            message.error(error instanceof Error ? error.message : t("auth.recovery.sendFailed"));
        } finally {
            sendingRef.current = false;
            setSendingCode(false);
        }
    };

    const requestCode = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        void sendCode(true);
    };

    const submitReset = async (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        if (password !== confirmPassword) {
            message.error(t("auth.recovery.mismatch"));
            return;
        }
        setSubmitting(true);
        try {
            await resetPassword({ email: email.trim(), emailCode, password });
            message.success(t("auth.recovery.success"));
            onViewChange("login");
        } catch (error) {
            message.error(error instanceof Error ? error.message : t("auth.recovery.failed"));
        } finally {
            setSubmitting(false);
        }
    };

    const editEmail = () => {
        setStage("request");
        setEmailCode("");
        setPassword("");
        setConfirmPassword("");
        setCountdown(0);
    };

    const backToLogin = (
        <div className="auth-form-switch">
            <button type="button" className="auth-form-link has-icon" onClick={() => onViewChange("login")}>
                <ArrowLeft className="size-3.5" aria-hidden />
                {t("auth.recovery.back")}
            </button>
        </div>
    );

    if (stage === "request") {
        return (
            <form onSubmit={requestCode} className="auth-form">
                {emailDisabled ? <AuthNotice icon={<TriangleAlert className="size-3.5" />}>{t("auth.recovery.disabled")}</AuthNotice> : null}
                <ShadcnInput
                    className="h-11"
                    type="email"
                    value={email}
                    onChange={(event) => setEmail(event.target.value)}
                    aria-label={t("auth.recovery.email")}
                    placeholder={t("auth.recovery.emailPlaceholder")}
                    autoComplete="email"
                    inputMode="email"
                    required
                    disabled={emailDisabled || sendingCode}
                />
                {captcha.widget}
                <ShadcnButton variant="primary" type="submit" size="lg" className="w-full" loading={sendingCode} disabled={emailDisabled || captcha.blocked || captcha.busy || countdown > 0}>
                    {countdown > 0 ? t("auth.verification.resendIn", { seconds: countdown }) : t("auth.recovery.send")}
                </ShadcnButton>
                {backToLogin}
            </form>
        );
    }

    return (
        <form onSubmit={submitReset} className="auth-form">
            <AuthNotice tone="blue" icon={<MailQuestion className="size-3.5" />}>
                {t("auth.recovery.notReceived")}
            </AuthNotice>
            <div className="auth-form-fields">
                <div className="auth-code-row">
                    <ShadcnInput className="h-11" value={email} readOnly autoComplete="email" aria-label={t("auth.recovery.email")} />
                    <ShadcnButton variant="outline" size="lg" className="auth-code-button shrink-0" disabled={sendingCode || submitting} onClick={editEmail}>
                        {t("auth.recovery.editEmail")}
                    </ShadcnButton>
                </div>
                <div className="auth-code-row">
                    <ShadcnInput
                        className="h-11"
                        value={emailCode}
                        onChange={(event) => setEmailCode(event.target.value.replace(/\D/g, "").slice(0, 6))}
                        aria-label={t("auth.recovery.code")}
                        placeholder={t("auth.recovery.codePlaceholder")}
                        inputMode="numeric"
                        autoComplete="one-time-code"
                        required
                    />
                    <ShadcnButton variant="outline" size="lg" className="auth-code-button shrink-0" data-counting={countdown > 0 ? "true" : "false"} loading={sendingCode} disabled={countdown > 0 || captcha.blocked || captcha.busy} onClick={() => void sendCode(false)}>
                        {countdown > 0 ? t("auth.verification.resendIn", { seconds: countdown }) : t("auth.recovery.resend")}
                    </ShadcnButton>
                </div>
                <div className="auth-form-pair">
                    <ShadcnPasswordInput
                        className="h-11"
                        value={password}
                        onChange={(event) => setPassword(event.target.value)}
                        aria-label={t("auth.recovery.newPassword")}
                        placeholder={t("auth.recovery.passwordPlaceholder")}
                        autoComplete="new-password"
                        minLength={8}
                        required
                    />
                    <ShadcnPasswordInput
                        className="h-11"
                        value={confirmPassword}
                        onChange={(event) => setConfirmPassword(event.target.value)}
                        aria-label={t("auth.recovery.confirmPassword")}
                        placeholder={t("auth.recovery.confirmPlaceholder")}
                        autoComplete="new-password"
                        minLength={8}
                        required
                    />
                </div>
            </div>
            {captcha.widget}
            <ShadcnButton variant="primary" type="submit" size="lg" className="w-full" loading={submitting} disabled={sendingCode}>
                {t("auth.recovery.submit")}
            </ShadcnButton>
            {backToLogin}
        </form>
    );
}
