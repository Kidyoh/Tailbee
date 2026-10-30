import { ArrowRight, Eye, EyeOff, LoaderCircle, Sparkles } from "lucide-react";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ApiError } from "@/lib/api/client";
import { useAuthStatus, useLogin } from "@/lib/auth";
import { AuthLayout, Field } from "./auth-layout";

export function LoginPage() {
  const login = useLogin();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [show, setShow] = useState(false);
  const err = login.error instanceof ApiError ? login.error : null;
  const sandbox = useAuthStatus().data?.sandbox;

  return (
    <AuthLayout
      title={sandbox ? "Try the live demo" : "Sign in"}
      subtitle={sandbox ? "A simulated shop with an incident every ten minutes. Every page works." : "Use your Tailbee account."}
      footer={
        sandbox ? undefined : (
          <>
            Forgot your password? An admin can reset it under Settings → Users, or run{" "}
            <code className="rounded bg-surface-2 px-1 font-mono text-[11px] text-fg-muted">tailbee reset-password &lt;user&gt;</code> on the server.
          </>
        )
      }
    >
      {sandbox && (
        <div className="mb-6 rounded-lg border border-accent/30 bg-accent-soft p-4">
          <Button
            type="button"
            variant="primary"
            size="lg"
            className="w-full"
            disabled={login.isPending}
            onClick={() => login.mutate({ username: sandbox.username, password: sandbox.password })}
          >
            {login.isPending ? <LoaderCircle className="animate-spin" /> : <Sparkles />}
            Enter the demo
          </Button>
          <p className="mt-3 text-xs text-fg-muted">
            Or sign in below as <code className="font-mono text-fg">{sandbox.username}</code> / <code className="font-mono text-fg">{sandbox.password}</code>.
            You are an admin here: alerts are recorded but never sent, and changes reset every day.
          </p>
        </div>
      )}
      <form
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          login.mutate({ username: username.trim(), password });
        }}
      >
        <Field label="Username">
          <Input value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="username" autoFocus required className="h-10" />
        </Field>
        <Field label="Password">
          <div className="relative">
            <Input
              type={show ? "text" : "password"}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoComplete="current-password"
              required
              className="h-10 pr-10"
            />
            <button
              type="button"
              onClick={() => setShow((s) => !s)}
              aria-label={show ? "Hide password" : "Show password"}
              className="absolute right-1.5 top-1/2 -translate-y-1/2 rounded-md p-1.5 text-fg-subtle hover:bg-surface-2 hover:text-fg"
            >
              {show ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
            </button>
          </div>
        </Field>
        {err && (
          <p role="alert" className="rounded-md bg-error-soft px-3 py-2 text-sm text-error">
            {err.status === 401 ? "Wrong username or password." : err.message}
          </p>
        )}
        <Button type="submit" variant="primary" size="lg" disabled={login.isPending || !username || !password} className="mt-1">
          {login.isPending ? <LoaderCircle className="animate-spin" /> : null}
          Sign in
          {!login.isPending && <ArrowRight />}
        </Button>
      </form>
    </AuthLayout>
  );
}
