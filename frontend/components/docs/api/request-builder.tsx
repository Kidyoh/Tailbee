"use client";

import { Check, Copy, KeyRound, Play } from "lucide-react";
import { useEffect, useMemo, useState } from "react";

interface P {
  name: string;
  in: string;
  required?: boolean;
  example?: string;
  enum?: string[];
}

const KEY = "tailbee-docs-api";

function useShared() {
  const [base, setBase] = useState("http://localhost:7070");
  const [token, setToken] = useState("");
  useEffect(() => {
    try {
      const v = JSON.parse(localStorage.getItem(KEY) ?? "{}") as { base?: string; token?: string };
      if (v.base) setBase(v.base);
      if (v.token) setToken(v.token);
    } catch {}
    const on = (e: Event) => {
      const d = (e as CustomEvent<{ base: string; token: string }>).detail;
      setBase(d.base);
      setToken(d.token);
    };
    window.addEventListener(KEY, on);
    return () => window.removeEventListener(KEY, on);
  }, []);
  const save = (b: string, t: string) => {
    setBase(b);
    setToken(t);
    try {
      localStorage.setItem(KEY, JSON.stringify({ base: b, token: t }));
    } catch {}
    window.dispatchEvent(new CustomEvent(KEY, { detail: { base: b, token: t } }));
  };
  return { base, token, save };
}

const sh = (s: string) => `'${s.replace(/'/g, `'\\''`)}'`;

/**
 * Builds a ready-to-run request for one endpoint. Nothing is sent from this page: the token
 * stays in this browser (localStorage) and only appears in the generated command.
 */
export function RequestBuilder({ method, path, params, body, isPublic, stream }: { method: string; path: string; params: P[]; body?: string; isPublic: boolean; stream: boolean }) {
  const { base, token, save } = useShared();
  const [vals, setVals] = useState<Record<string, string>>({});
  const [json, setJson] = useState(body ?? "");
  const [lang, setLang] = useState<"curl" | "js" | "python">("curl");
  const [copied, setCopied] = useState(false);

  const url = useMemo(() => {
    let p = path;
    const q = new URLSearchParams();
    for (const prm of params) {
      const v = vals[prm.name] ?? "";
      if (prm.in === "path") p = p.replace(`{${prm.name}}`, encodeURIComponent(v || prm.example || `{${prm.name}}`));
      else if (prm.in === "query" && v) q.set(prm.name, v);
    }
    const qs = q.toString();
    return `${base.replace(/\/$/, "")}${p}${qs ? `?${qs}` : ""}`;
  }, [base, path, params, vals]);

  const auth = isPublic ? "" : token || "tbee_YOUR_TOKEN";
  const hasBody = !!body && method !== "GET";
  const code = useMemo(() => {
    if (lang === "curl") {
      const parts = [`curl${stream ? " -N" : ""}${method !== "GET" ? ` -X ${method}` : ""} ${sh(url)}`];
      if (auth) parts.push(`-H ${sh(`Authorization: Bearer ${auth}`)}`);
      if (hasBody) parts.push(`-H 'Content-Type: application/json'`, `-d ${sh(json)}`);
      return parts.join(" \\\n  ");
    }
    if (lang === "js") {
      const headers = [auth && `Authorization: "Bearer ${auth}"`, hasBody && `"Content-Type": "application/json"`].filter(Boolean);
      if (stream) {
        return `// Server-Sent Events: read the stream line by line
const res = await fetch("${url}", {
  headers: { ${headers.join(", ")} },
});
const reader = res.body.pipeThrough(new TextDecoderStream()).getReader();
for (;;) {
  const { value, done } = await reader.read();
  if (done) break;
  process.stdout.write(value); // "event: …" and "data: {…}" lines
}`;
      }
      return `const res = await fetch("${url}", {
  method: "${method}",
  headers: { ${headers.join(", ")} },${hasBody ? `\n  body: JSON.stringify(${json.trim()}),` : ""}
});
console.log(await res.json());`;
    }
    const hdr = [auth && `"Authorization": "Bearer ${auth}"`].filter(Boolean).join(", ");
    return `import requests

res = requests.${method.toLowerCase()}(
    "${url}",
    headers={${hdr}},${hasBody ? `\n    json=${json.trim().replace(/\btrue\b/g, "True").replace(/\bfalse\b/g, "False").replace(/\bnull\b/g, "None")},` : ""}${stream ? "\n    stream=True," : ""}
)
${stream ? "for line in res.iter_lines():\n    print(line.decode())" : "print(res.json())"}`;
  }, [lang, url, method, auth, hasBody, json, stream]);

  return (
    <div className="not-prose my-5 overflow-hidden rounded-2xl border border-line">
      <div className="flex flex-wrap items-center gap-2 border-b border-line bg-soft px-3 py-2.5">
        <Play className="size-4 text-violet-ink" />
        <span className="text-[13.5px] font-semibold text-ink">Try it</span>
        <span className="text-[12px] text-muted">builds the request; nothing is sent from this page</span>
      </div>
      <div className="grid grid-cols-1 gap-3 p-4 sm:grid-cols-2">
        <label className="flex flex-col gap-1 text-[12.5px] font-medium text-ink-2">
          Tailbee URL
          <input value={base} onChange={(e) => save(e.target.value, token)} className="rounded-lg border border-line px-3 py-2 font-mono text-[13px] text-ink outline-none focus:border-violet" />
        </label>
        {!isPublic && (
          <label className="flex flex-col gap-1 text-[12.5px] font-medium text-ink-2">
            <span className="flex items-center gap-1.5">
              <KeyRound className="size-3.5" /> API token (kept in this browser)
            </span>
            <input
              value={token}
              onChange={(e) => save(base, e.target.value)}
              placeholder="tbee_…"
              type="password"
              autoComplete="off"
              className="rounded-lg border border-line px-3 py-2 font-mono text-[13px] text-ink outline-none focus:border-violet"
            />
          </label>
        )}
        {params
          .filter((p) => p.in === "path" || p.in === "query")
          .map((p) => (
            <label key={p.name} className="flex flex-col gap-1 text-[12.5px] font-medium text-ink-2">
              <span>
                <code className="font-mono">{p.name}</code> <span className="font-normal text-muted">{p.in}</span>
                {p.required && <span className="ml-1 text-coral-ink">*</span>}
              </span>
              {p.enum ? (
                <select value={vals[p.name] ?? ""} onChange={(e) => setVals({ ...vals, [p.name]: e.target.value })} className="rounded-lg border border-line bg-white px-3 py-2 font-mono text-[13px]">
                  <option value="">—</option>
                  {p.enum.map((v) => (
                    <option key={v}>{v}</option>
                  ))}
                </select>
              ) : (
                <input
                  value={vals[p.name] ?? ""}
                  placeholder={p.example}
                  onChange={(e) => setVals({ ...vals, [p.name]: e.target.value })}
                  className="rounded-lg border border-line px-3 py-2 font-mono text-[13px] text-ink outline-none focus:border-violet"
                />
              )}
            </label>
          ))}
        {hasBody && (
          <label className="flex flex-col gap-1 text-[12.5px] font-medium text-ink-2 sm:col-span-2">
            JSON body
            <textarea
              value={json}
              onChange={(e) => setJson(e.target.value)}
              rows={Math.min(14, json.split("\n").length + 1)}
              spellCheck={false}
              className="rounded-lg border border-line px-3 py-2 font-mono text-[12.5px] leading-6 text-ink outline-none focus:border-violet"
            />
          </label>
        )}
      </div>
      <div className="border-t border-line">
        <div className="flex items-center gap-1 px-3 pt-2">
          {(["curl", "js", "python"] as const).map((l) => (
            <button
              key={l}
              type="button"
              onClick={() => setLang(l)}
              className={`rounded-md px-2.5 py-1 text-[12.5px] font-medium ${lang === l ? "bg-ink text-white" : "text-muted hover:text-ink"}`}
            >
              {l === "js" ? "JavaScript" : l === "python" ? "Python" : "curl"}
            </button>
          ))}
          <button
            type="button"
            onClick={() => {
              void navigator.clipboard?.writeText(code);
              setCopied(true);
              setTimeout(() => setCopied(false), 1500);
            }}
            className="ml-auto inline-flex items-center gap-1.5 rounded-md px-2 py-1 text-[12.5px] text-muted hover:text-ink"
          >
            {copied ? <Check className="size-3.5 text-mint-ink" /> : <Copy className="size-3.5" />} Copy
          </button>
        </div>
        <pre className="!my-0 overflow-x-auto bg-ink !px-4 !py-3 font-mono text-[12.5px] leading-6 text-[#e9e7f5]">{code}</pre>
      </div>
    </div>
  );
}
