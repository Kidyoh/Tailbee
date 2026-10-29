import { useNavigate, useSearch as useRouteSearch } from "@tanstack/react-router";
import { Check, Copy, KeyRound, Laptop, LoaderCircle, LogOut, MoreHorizontal, Plus, ShieldCheck, Smartphone, Trash2, UserRound, Users } from "lucide-react";
import { useState, type ReactNode } from "react";
import { RelativeTime } from "@/components/log/relative-time";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent } from "@/components/ui/dialog";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { Panel, PanelHeader } from "@/components/ui/panel";
import { Segmented } from "@/components/ui/segmented";
import { Skeleton } from "@/components/ui/skeleton";
import { Avatar } from "@/components/ui/avatar";
import { PasswordMeter } from "@/features/auth/password-meter";
import { ApiError } from "@/lib/api/client";
import {
  useAuthStatus,
  useChangePassword,
  useCreateToken,
  useCreateUser,
  useDeleteToken,
  useDeleteUser,
  useMe,
  useRevokeSession,
  useSessions,
  useTokens,
  useUpdateUser,
  useUsers,
  type UserView,
} from "@/lib/auth";
import { toast } from "@/lib/toast";
import { cn } from "@/lib/utils";

type Tab = "account" | "tokens" | "users";

export function SettingsPage() {
  const search = useRouteSearch({ from: "/settings" });
  const navigate = useNavigate({ from: "/settings" });
  const me = useMe();
  const mode = useAuthStatus().data?.mode ?? "local";
  const admin = me?.role === "admin";
  const tab: Tab = search.tab === "users" && !admin ? "account" : (search.tab ?? "account");

  if (mode === "none") {
    return (
      <div className="mx-auto flex max-w-3xl flex-col gap-4 p-4 md:p-6">
        <h1 className="text-xl font-semibold tracking-tight">Settings</h1>
        <Panel className="p-5">
          <p className="text-sm font-medium">Authentication is turned off</p>
          <p className="mt-1 text-sm text-fg-muted">
            This instance runs with <code className="font-mono text-xs">TAILBEE_AUTH=none</code>, so anyone who can reach it has full access. Remove that setting to
            enable accounts, sessions and API tokens.
          </p>
        </Panel>
      </div>
    );
  }

  return (
    <div className="mx-auto flex max-w-4xl flex-col gap-4 p-4 md:p-6">
      <header className="flex flex-wrap items-end gap-3">
        <div className="mr-auto">
          <h1 className="text-xl font-semibold tracking-tight">Settings</h1>
          <p className="text-sm text-fg-muted">Your account, API tokens{admin ? " and the people who can use Tailbee" : ""}</p>
        </div>
        <Segmented<Tab>
          label="Settings section"
          value={tab}
          onChange={(t) => void navigate({ search: { tab: t } })}
          options={[
            { value: "account", label: <><UserRound /> Account</> },
            { value: "tokens", label: <><KeyRound /> API tokens</> },
            ...(admin ? [{ value: "users" as const, label: <><Users /> Users</> }] : []),
          ]}
        />
      </header>
      {tab === "account" && <AccountTab proxy={mode === "proxy"} />}
      {tab === "tokens" && <TokensTab />}
      {tab === "users" && admin && <UsersTab />}
    </div>
  );
}

function RoleBadge({ role }: { role: string }) {
  return (
    <span className={cn("rounded-full px-2 py-0.5 text-[11px] font-medium capitalize", role === "admin" ? "bg-accent-soft text-accent" : "bg-surface-3 text-fg-muted")}>{role}</span>
  );
}

// ---- account ----

function AccountTab({ proxy }: { proxy: boolean }) {
  const me = useMe();
  if (!me) return null;
  return (
    <div className="flex flex-col gap-4">
      <Panel className="flex-row items-center gap-4 p-5">
        <Avatar name={me.username} className="size-12 text-base" />
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2">
            <span className="truncate text-base font-medium">{me.username}</span>
            <RoleBadge role={me.role} />
          </div>
          <p className="text-sm text-fg-muted">
            {me.role === "admin" ? "Full access, including alerts, demo mode and users." : "Read-only: browse logs, patterns and incidents, and save searches."}
          </p>
        </div>
      </Panel>
      {proxy ? (
        <Panel className="p-5 text-sm text-fg-muted">Your identity and password are managed by the reverse proxy in front of Tailbee.</Panel>
      ) : (
        <>
          <PasswordForm />
          <SessionsPanel />
        </>
      )}
    </div>
  );
}

function PasswordForm() {
  const change = useChangePassword();
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [confirm, setConfirm] = useState("");
  const mismatch = confirm.length > 0 && confirm !== next;
  return (
    <Panel>
      <PanelHeader title="Password" description="Changing it signs you out on every other device" />
      <form
        className="grid gap-4 p-5 sm:grid-cols-3"
        onSubmit={(e) => {
          e.preventDefault();
          change.mutate(
            { current, new: next },
            {
              onSuccess: () => {
                toast({ title: "Password changed", description: "Other sessions were signed out.", tone: "success" });
                setCurrent("");
                setNext("");
                setConfirm("");
              },
            },
          );
        }}
      >
        <FormField label="Current password">
          <Input type="password" value={current} onChange={(e) => setCurrent(e.target.value)} autoComplete="current-password" required />
        </FormField>
        <FormField label="New password">
          <Input type="password" value={next} onChange={(e) => setNext(e.target.value)} autoComplete="new-password" required />
          <PasswordMeter value={next} />
        </FormField>
        <FormField label="Confirm" error={mismatch ? "Doesn't match" : undefined}>
          <Input type="password" value={confirm} onChange={(e) => setConfirm(e.target.value)} autoComplete="new-password" required />
        </FormField>
        <div className="flex items-center gap-3 sm:col-span-3">
          <Button type="submit" variant="primary" disabled={change.isPending || !current || next.length < 10 || mismatch || !confirm}>
            {change.isPending && <LoaderCircle className="animate-spin" />}
            Change password
          </Button>
          {change.error && <span className="text-sm text-error">{change.error.message}</span>}
        </div>
      </form>
    </Panel>
  );
}

function describeAgent(ua: string): { label: string; mobile: boolean } {
  const mobile = /Mobile|Android|iPhone|iPad/i.test(ua);
  const browser = /Edg\//.test(ua) ? "Edge" : /Firefox\//.test(ua) ? "Firefox" : /Chrome\//.test(ua) ? "Chrome" : /Safari\//.test(ua) ? "Safari" : /curl/i.test(ua) ? "curl" : "Browser";
  const os = /Windows/.test(ua) ? "Windows" : /Mac OS X/.test(ua) && !mobile ? "macOS" : /iPhone|iPad/.test(ua) ? "iOS" : /Android/.test(ua) ? "Android" : /Linux/.test(ua) ? "Linux" : "";
  return { label: os ? `${browser} on ${os}` : browser, mobile };
}

function SessionsPanel() {
  const sessions = useSessions();
  const revoke = useRevokeSession();
  const list = sessions.data ?? [];
  return (
    <Panel>
      <PanelHeader
        title="Sessions"
        description="Where you're signed in"
        actions={
          list.length > 1 && (
            <Button variant="ghost" size="sm" disabled={revoke.isPending} onClick={() => revoke.mutate("others", { onSuccess: () => toast({ title: "Signed out everywhere else", tone: "success" }) })}>
              <LogOut />
              Sign out others
            </Button>
          )
        }
      />
      <ul className="flex flex-col">
        {sessions.isLoading && (
          <li className="p-4">
            <Skeleton className="h-10 w-full" />
          </li>
        )}
        {list.map((s) => {
          const a = describeAgent(s.userAgent);
          return (
            <li key={s.id} className="flex items-center gap-3 border-t border-border px-4 py-3 first:border-t-0">
              <span className="flex size-9 items-center justify-center rounded-lg bg-surface-2 text-fg-muted [&_svg]:size-4">{a.mobile ? <Smartphone /> : <Laptop />}</span>
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2 text-sm">
                  <span className="font-medium">{a.label}</span>
                  {s.current && <span className="rounded-full bg-success-soft px-2 py-0.5 text-[11px] font-medium text-success">This device</span>}
                </div>
                <div className="text-xs text-fg-subtle">
                  {s.ip || "unknown address"} · active <RelativeTime date={s.lastSeen} /> · signed in <RelativeTime date={s.createdAt} />
                </div>
              </div>
              {!s.current && (
                <Button variant="ghost" size="sm" onClick={() => revoke.mutate(s.id)}>
                  Sign out
                </Button>
              )}
            </li>
          );
        })}
      </ul>
    </Panel>
  );
}

function FormField({ label, error, children, className }: { label: string; error?: string; children: ReactNode; className?: string }) {
  return (
    <label className={cn("flex flex-col gap-1.5", className)}>
      <span className="flex justify-between text-xs font-medium text-fg-muted">
        {label}
        {error && <span className="font-normal text-error">{error}</span>}
      </span>
      {children}
    </label>
  );
}

// ---- API tokens ----

const EXPIRY = [
  { value: "30", label: "30 days" },
  { value: "90", label: "90 days" },
  { value: "365", label: "1 year" },
  { value: "0", label: "Never" },
];

function CopyButton({ text, label = "Copy" }: { text: string; label?: string }) {
  const [done, setDone] = useState(false);
  return (
    <Button
      variant="secondary"
      size="sm"
      onClick={() => {
        void navigator.clipboard?.writeText(text);
        setDone(true);
        setTimeout(() => setDone(false), 1500);
      }}
    >
      {done ? <Check className="text-success" /> : <Copy />}
      {done ? "Copied" : label}
    </Button>
  );
}

function TokensTab() {
  const tokens = useTokens();
  const create = useCreateToken();
  const del = useDeleteToken();
  const [name, setName] = useState("");
  const [expiry, setExpiry] = useState("90");
  const [created, setCreated] = useState<string | null>(null);
  const origin = window.location.origin;

  return (
    <div className="flex flex-col gap-4">
      <Panel>
        <PanelHeader title="New token" description="Tokens act with your role. Use them for scripts, the API and Prometheus." />
        <form
          className="flex flex-wrap items-end gap-3 p-5"
          onSubmit={(e) => {
            e.preventDefault();
            create.mutate(
              { name: name.trim(), ...(expiry !== "0" ? { expiresInDays: Number(expiry) } : {}) },
              {
                onSuccess: (r) => {
                  setCreated(r.value);
                  setName("");
                },
              },
            );
          }}
        >
          <FormField label="Name" className="min-w-48 flex-1">
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="prometheus, ci, laptop…" required maxLength={100} />
          </FormField>
          <div className="flex flex-col gap-1.5">
            <span className="text-xs font-medium text-fg-muted">Expires</span>
            <Segmented label="Expiry" value={expiry} onChange={setExpiry} options={EXPIRY} />
          </div>
          <Button type="submit" variant="primary" disabled={create.isPending || !name.trim()}>
            <Plus />
            Create token
          </Button>
        </form>
        {created && (
          <div className="mx-5 mb-5 animate-fade-in rounded-lg border border-success/40 bg-success-soft p-4">
            <p className="flex items-center gap-1.5 text-sm font-medium">
              <ShieldCheck className="size-4 text-success" />
              Copy your token now — it won't be shown again
            </p>
            <div className="mt-3 flex items-center gap-2">
              <code className="min-w-0 flex-1 truncate rounded-md border border-border bg-surface-1 px-3 py-2 font-mono text-xs" data-testid="new-token">
                {created}
              </code>
              <CopyButton text={created} />
            </div>
            <details className="mt-3 text-xs text-fg-muted">
              <summary className="cursor-pointer select-none">Examples</summary>
              <pre className="mt-2 overflow-x-auto rounded-md bg-surface-1 p-3 font-mono text-[11px] leading-5 text-fg">{`curl -H "Authorization: Bearer ${created.slice(0, 10)}…" ${origin}/api/v1/containers

# prometheus.yml
- job_name: tailbee
  authorization:
    credentials: ${created.slice(0, 10)}…
  static_configs:
    - targets: ["${window.location.host}"]`}</pre>
            </details>
          </div>
        )}
      </Panel>
      <Panel>
        <PanelHeader title="Your tokens" actions={<span className="tabular text-xs text-fg-subtle">{tokens.data?.length ?? ""}</span>} />
        <ul className="flex flex-col">
          {tokens.isLoading && (
            <li className="p-4">
              <Skeleton className="h-10 w-full" />
            </li>
          )}
          {!tokens.isLoading && (tokens.data?.length ?? 0) === 0 && <li className="px-4 py-10 text-center text-sm text-fg-subtle">No tokens yet.</li>}
          {tokens.data?.map((t) => {
            const expired = new Date(t.expiresAt).getTime() > 0 && new Date(t.expiresAt).getTime() < Date.now();
            return (
              <li key={t.id} className="flex items-center gap-3 border-t border-border px-4 py-3 first:border-t-0">
                <span className="flex size-9 items-center justify-center rounded-lg bg-surface-2 text-fg-muted">
                  <KeyRound className="size-4" />
                </span>
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2 text-sm">
                    <span className="font-medium">{t.name}</span>
                    <code className="font-mono text-xs text-fg-subtle">{t.prefix}…</code>
                    {expired && <span className="rounded-full bg-error-soft px-2 py-0.5 text-[11px] font-medium text-error">Expired</span>}
                  </div>
                  <div className="text-xs text-fg-subtle">
                    created <RelativeTime date={t.createdAt} /> · {new Date(t.lastUsed).getTime() > 0 ? <>last used <RelativeTime date={t.lastUsed} /></> : "never used"} ·{" "}
                    {new Date(t.expiresAt).getTime() > 0 ? <>expires {new Date(t.expiresAt).toLocaleDateString()}</> : "no expiry"}
                  </div>
                </div>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    if (confirm(`Revoke token "${t.name}"? Anything using it stops working immediately.`)) del.mutate(t.id);
                  }}
                >
                  <Trash2 />
                  Revoke
                </Button>
              </li>
            );
          })}
        </ul>
      </Panel>
    </div>
  );
}

// ---- users ----

function UsersTab() {
  const users = useUsers(true);
  const me = useMe();
  const update = useUpdateUser();
  const del = useDeleteUser();
  const [adding, setAdding] = useState(false);
  const [resetFor, setResetFor] = useState<UserView | null>(null);
  const fail = (e: Error) => toast({ title: "Couldn't update user", description: e.message, tone: "error" });

  return (
    <Panel>
      <PanelHeader
        title="Users"
        description="Admins can change everything; viewers have read-only access"
        actions={
          <Button variant="primary" size="sm" onClick={() => setAdding(true)}>
            <Plus />
            Add user
          </Button>
        }
      />
      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="text-left text-2xs uppercase tracking-wider text-fg-subtle">
              <th className="px-4 py-2 font-medium">User</th>
              <th className="px-2 py-2 font-medium">Role</th>
              <th className="hidden px-2 py-2 font-medium sm:table-cell">Last sign-in</th>
              <th className="w-12 px-4 py-2" />
            </tr>
          </thead>
          <tbody>
            {users.isLoading && (
              <tr>
                <td colSpan={4} className="p-4">
                  <Skeleton className="h-16 w-full" />
                </td>
              </tr>
            )}
            {users.data?.map((u) => {
              const self = u.id === me?.id;
              return (
                <tr key={u.id} className={cn("border-t border-border", u.disabled && "opacity-55")}>
                  <td className="px-4 py-2.5">
                    <div className="flex items-center gap-2.5">
                      <Avatar name={u.username} />
                      <div className="min-w-0">
                        <div className="flex items-center gap-2 font-medium">
                          {u.username}
                          {self && <span className="text-xs font-normal text-fg-subtle">(you)</span>}
                          {u.disabled && <span className="rounded-full bg-surface-3 px-2 py-0.5 text-[11px] font-normal text-fg-muted">Disabled</span>}
                        </div>
                        <div className="text-xs text-fg-subtle">
                          added <RelativeTime date={u.createdAt} />
                        </div>
                      </div>
                    </div>
                  </td>
                  <td className="px-2 py-2.5">
                    <Segmented
                      label={`Role for ${u.username}`}
                      value={u.role}
                      onChange={(role) => update.mutate({ id: u.id, role }, { onError: fail })}
                      options={[
                        { value: "admin", label: "Admin" },
                        { value: "viewer", label: "Viewer" },
                      ]}
                      className="h-7"
                    />
                  </td>
                  <td className="hidden px-2 py-2.5 text-xs text-fg-muted sm:table-cell">
                    {new Date(u.lastLogin).getTime() > 0 ? <RelativeTime date={u.lastLogin} /> : "never"}
                  </td>
                  <td className="px-4 py-2.5 text-right">
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button variant="ghost" size="icon-sm" aria-label={`Actions for ${u.username}`}>
                          <MoreHorizontal />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        <DropdownMenuItem onSelect={() => setResetFor(u)}>
                          <KeyRound />
                          Set new password
                        </DropdownMenuItem>
                        {!self && (
                          <DropdownMenuItem onSelect={() => update.mutate({ id: u.id, disabled: !u.disabled }, { onError: fail })}>
                            <UserRound />
                            {u.disabled ? "Enable" : "Disable"}
                          </DropdownMenuItem>
                        )}
                        {!self && (
                          <>
                            <DropdownMenuSeparator />
                            <DropdownMenuItem
                              className="text-error [&_svg]:text-error"
                              onSelect={() => {
                                if (confirm(`Delete ${u.username}? Their sessions and API tokens stop working.`)) del.mutate(u.id, { onError: fail });
                              }}
                            >
                              <Trash2 />
                              Delete
                            </DropdownMenuItem>
                          </>
                        )}
                      </DropdownMenuContent>
                    </DropdownMenu>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      {adding && <AddUserDialog onClose={() => setAdding(false)} />}
      {resetFor && <ResetPasswordDialog user={resetFor} onClose={() => setResetFor(null)} />}
    </Panel>
  );
}

function generatePassword(): string {
  const bytes = new Uint8Array(15);
  crypto.getRandomValues(bytes);
  return btoa(String.fromCharCode(...bytes)).replace(/[+/=]/g, "").slice(0, 18);
}

function AddUserDialog({ onClose }: { onClose: () => void }) {
  const create = useCreateUser();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState(generatePassword);
  const [role, setRole] = useState<"admin" | "viewer">("viewer");
  const [done, setDone] = useState(false);
  const err = create.error instanceof ApiError ? create.error.message : null;
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent title={done ? "User added" : "Add user"} description={done ? "Share these credentials privately; they can change the password under Settings." : undefined}>
        <div className="flex flex-col gap-4 px-5 pb-5 pt-4">
          {done ? (
            <>
              <div className="rounded-lg border border-border bg-surface-2 p-3 font-mono text-xs">
                <div>
                  <span className="text-fg-subtle">URL </span>
                  {window.location.origin}
                </div>
                <div>
                  <span className="text-fg-subtle">user </span>
                  {username}
                </div>
                <div>
                  <span className="text-fg-subtle">pass </span>
                  {password}
                </div>
              </div>
              <div className="flex justify-end gap-2">
                <CopyButton text={`${window.location.origin}\nuser: ${username}\npassword: ${password}`} label="Copy all" />
                <Button variant="primary" onClick={onClose}>
                  Done
                </Button>
              </div>
            </>
          ) : (
            <form
              className="flex flex-col gap-4"
              onSubmit={(e) => {
                e.preventDefault();
                create.mutate({ username: username.trim(), password, role }, { onSuccess: () => setDone(true) });
              }}
            >
              <FormField label="Username">
                <Input value={username} onChange={(e) => setUsername(e.target.value)} autoFocus required autoComplete="off" />
              </FormField>
              <FormField label="Initial password">
                <div className="flex gap-2">
                  <Input value={password} onChange={(e) => setPassword(e.target.value)} className="font-mono text-xs" required autoComplete="off" />
                  <Button type="button" variant="secondary" onClick={() => setPassword(generatePassword())}>
                    Generate
                  </Button>
                </div>
                <PasswordMeter value={password} />
              </FormField>
              <div className="flex flex-col gap-1.5">
                <span className="text-xs font-medium text-fg-muted">Role</span>
                <Segmented
                  label="Role"
                  value={role}
                  onChange={setRole}
                  options={[
                    { value: "viewer", label: "Viewer — read-only" },
                    { value: "admin", label: "Admin — full access" },
                  ]}
                />
              </div>
              {err && <p className="rounded-md bg-error-soft px-3 py-2 text-sm text-error">{err}</p>}
              <div className="flex justify-end gap-2 border-t border-border pt-4">
                <Button type="button" variant="ghost" onClick={onClose}>
                  Cancel
                </Button>
                <Button type="submit" variant="primary" disabled={create.isPending || !username.trim() || password.length < 10}>
                  Add user
                </Button>
              </div>
            </form>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}

function ResetPasswordDialog({ user, onClose }: { user: UserView; onClose: () => void }) {
  const update = useUpdateUser();
  const [password, setPassword] = useState(generatePassword);
  const [done, setDone] = useState(false);
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent title={`New password for ${user.username}`} description="They will be signed out everywhere.">
        <div className="flex flex-col gap-4 px-5 pb-5 pt-4">
          <div className="flex gap-2">
            <Input value={password} onChange={(e) => setPassword(e.target.value)} className="font-mono text-xs" disabled={done} aria-label="New password" />
            {done ? (
              <CopyButton text={password} />
            ) : (
              <Button variant="secondary" onClick={() => setPassword(generatePassword())}>
                Generate
              </Button>
            )}
          </div>
          {!done && <PasswordMeter value={password} />}
          {update.error && <p className="rounded-md bg-error-soft px-3 py-2 text-sm text-error">{update.error.message}</p>}
          <div className="flex justify-end gap-2 border-t border-border pt-4">
            {done ? (
              <Button variant="primary" onClick={onClose}>
                Done
              </Button>
            ) : (
              <>
                <Button variant="ghost" onClick={onClose}>
                  Cancel
                </Button>
                <Button variant="primary" disabled={update.isPending || password.length < 10} onClick={() => update.mutate({ id: user.id, password }, { onSuccess: () => setDone(true) })}>
                  Set password
                </Button>
              </>
            )}
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
}
