import { LoaderCircle, RefreshCw, ShieldAlert } from "lucide-react";
import type { ReactNode } from "react";
import { Logo } from "@/app/shell/logo";
import { Button } from "@/components/ui/button";
import { useAuthStatus } from "@/lib/auth";
import { LoginPage } from "./login-page";
import { SetupPage } from "./setup-page";

/** Shows setup or sign-in until the caller is authenticated, then renders the app. */
export function AuthGate({ children }: { children: ReactNode }) {
  const status = useAuthStatus();
  if (status.isLoading) {
    return (
      <div className="flex h-full items-center justify-center" aria-busy>
        <Logo className="size-10 animate-pulse" />
      </div>
    );
  }
  if (status.isError || !status.data) {
    return (
      <Centered icon={<RefreshCw />} title="Can't reach the Tailbee server" text="Check that it is running, then retry.">
        <Button onClick={() => void status.refetch()} disabled={status.isFetching}>
          {status.isFetching && <LoaderCircle className="animate-spin" />}
          Retry
        </Button>
      </Centered>
    );
  }
  const s = status.data;
  if (s.mode === "local" && s.setupRequired) return <SetupPage />;
  if (!s.user) {
    if (s.mode === "proxy") {
      return (
        <Centered
          icon={<ShieldAlert />}
          title="Not signed in"
          text="Tailbee expects your reverse proxy to sign you in. Open it through the proxy's address, or ask your admin to check the trusted proxy settings."
        />
      );
    }
    return <LoginPage />;
  }
  return <>{children}</>;
}

function Centered({ icon, title, text, children }: { icon: ReactNode; title: string; text: string; children?: ReactNode }) {
  return (
    <div className="flex h-full flex-col items-center justify-center gap-3 px-6 text-center">
      <span className="flex size-12 items-center justify-center rounded-xl bg-surface-2 text-fg-muted [&_svg]:size-5">{icon}</span>
      <h1 className="text-lg font-semibold">{title}</h1>
      <p className="max-w-sm text-sm text-fg-muted">{text}</p>
      {children}
    </div>
  );
}
