import { ArrowRight, Eye, EyeOff, LoaderCircle } from "lucide-react";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ApiError } from "@/lib/api/client";
import { useLogin } from "@/lib/auth";
import { AuthLayout, Field } from "./auth-layout";

export function LoginPage() {
  const login = useLogin();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [show, setShow] = useState(false);
  const err = login.error instanceof ApiError ? login.error : null;

  return (
    <AuthLayout
      title="Sign in"
      subtitle="Use your Koozle account."
      footer={
        <>
          Forgot your password? An admin can reset it under Settings → Users, or run{" "}
          <code className="rounded bg-surface-2 px-1 font-mono text-[11px] text-fg-muted">koozle reset-password &lt;user&gt;</code> on the server.
        </>
      }
    >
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
