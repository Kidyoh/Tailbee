import { Check, Copy, LoaderCircle, ShieldCheck } from "lucide-react";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ApiError } from "@/lib/api/client";
import { useSetup } from "@/lib/auth";
import { AuthLayout, Field } from "./auth-layout";
import { PasswordMeter } from "./password-meter";

const LOG_CMD = "docker logs tailbee 2>&1 | grep setup_code";

export function SetupPage() {
  const setup = useSetup();
  const [code, setCode] = useState("");
  const [username, setUsername] = useState("admin");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [copied, setCopied] = useState(false);
  const mismatch = confirm.length > 0 && confirm !== password;
  const err = setup.error instanceof ApiError ? setup.error : null;

  return (
    <AuthLayout
      title="Welcome to Tailbee"
      subtitle="Create the admin account. You can invite others afterwards."
      footer={
        <span className="flex gap-1.5">
          <ShieldCheck className="size-3.5 shrink-0 text-success" />
          Passwords are hashed with argon2id. Prefer to configure this in advance? Set TAILBEE_ADMIN_PASSWORD.
        </span>
      }
    >
      <div className="mb-5 rounded-lg border border-border bg-surface-1 p-3 text-xs text-fg-muted">
        <p>The one-time setup code is in the server log, so only someone with access to the host can claim this instance:</p>
        <div className="mt-2 flex items-center gap-1 rounded-md bg-surface-2 py-1 pl-2.5 pr-1">
          <code className="flex-1 truncate font-mono text-[11px] text-fg">{LOG_CMD}</code>
          <button
            type="button"
            aria-label="Copy command"
            className="rounded p-1 text-fg-subtle hover:bg-surface-3 hover:text-fg"
            onClick={() => {
              void navigator.clipboard?.writeText(LOG_CMD);
              setCopied(true);
              setTimeout(() => setCopied(false), 1500);
            }}
          >
            {copied ? <Check className="size-3.5 text-success" /> : <Copy className="size-3.5" />}
          </button>
        </div>
      </div>
      <form
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (!mismatch) setup.mutate({ code, username: username.trim(), password });
        }}
      >
        <Field label="Setup code">
          <Input
            value={code}
            onChange={(e) => setCode(e.target.value.toUpperCase())}
            placeholder="XXXXX-XXXXX"
            autoFocus
            required
            spellCheck={false}
            autoComplete="one-time-code"
            className="h-10 font-mono tracking-[0.2em] placeholder:tracking-normal"
          />
        </Field>
        <Field label="Admin username">
          <Input value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="username" required className="h-10" />
        </Field>
        <Field label="Password">
          <Input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" required className="h-10" />
        </Field>
        <PasswordMeter value={password} />
        <Field label="Confirm password" hint={mismatch ? <span className="text-error">Doesn't match</span> : undefined}>
          <Input type="password" value={confirm} onChange={(e) => setConfirm(e.target.value)} autoComplete="new-password" required className="h-10" />
        </Field>
        {err && (
          <p role="alert" className="rounded-md bg-error-soft px-3 py-2 text-sm text-error">
            {err.status === 401 ? "That setup code is not right. Copy it again from the server log." : err.message}
          </p>
        )}
        <Button type="submit" variant="primary" size="lg" disabled={setup.isPending || !code || password.length < 10 || mismatch} className="mt-1">
          {setup.isPending && <LoaderCircle className="animate-spin" />}
          Create admin account
        </Button>
      </form>
    </AuthLayout>
  );
}
