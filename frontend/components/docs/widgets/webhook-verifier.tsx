"use client";

import { CheckCircle2, ShieldCheck, XCircle } from "lucide-react";
import { useEffect, useState } from "react";

// What Tailbee sends: the alert message as compact JSON, fields in this order.
const SAMPLE = JSON.stringify({
  title: "Error spike in api",
  body: "api logged 312 errors in a minute; it normally logs about 4.0.",
  severity: "high",
  status: "firing",
  url: "https://logs.example.com/incidents/36",
  value: 312,
  ts: "2026-10-29T14:05:12Z",
  incidentId: 36,
});

async function sign(secret: string, body: string): Promise<string> {
  const enc = new TextEncoder();
  const key = await crypto.subtle.importKey("raw", enc.encode(secret), { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
  const mac = new Uint8Array(await crypto.subtle.sign("HMAC", key, enc.encode(body)));
  return "sha256=" + Array.from(mac, (b) => b.toString(16).padStart(2, "0")).join("");
}

export function WebhookVerifier() {
  const [body, setBody] = useState(SAMPLE);
  const [secret, setSecret] = useState("my-webhook-secret");
  const [received, setReceived] = useState("");
  const [sig, setSig] = useState("");
  useEffect(() => {
    let live = true;
    if (!crypto?.subtle) return;
    void sign(secret, body).then((s) => live && setSig(s));
    return () => {
      live = false;
    };
  }, [secret, body]);
  const check = received.trim();
  const ok = check && check === sig;
  return (
    <div className="not-prose my-8 overflow-hidden rounded-3xl border border-line shadow-[0_20px_50px_rgb(25_21_54/0.07)]">
      <div className="flex items-center gap-2 border-b border-line bg-sky/70 px-5 py-3 text-[13px] font-semibold text-sky-ink">
        <ShieldCheck className="size-4" /> Signature checker
        <span className="font-normal text-muted">· computed in your browser with WebCrypto; nothing leaves the page</span>
      </div>
      <div className="grid grid-cols-1 gap-4 p-5">
        <label className="flex flex-col gap-1.5">
          <span className="text-[13px] font-semibold text-ink">Raw request body, exactly as received</span>
          <textarea
            value={body}
            onChange={(e) => setBody(e.target.value)}
            rows={4}
            spellCheck={false}
            className="rounded-xl border border-line px-3 py-2 font-mono text-[12.5px] leading-6 text-ink outline-none focus:border-violet"
          />
        </label>
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <label className="flex flex-col gap-1.5">
            <span className="text-[13px] font-semibold text-ink">Channel secret</span>
            <input value={secret} onChange={(e) => setSecret(e.target.value)} className="rounded-xl border border-line px-3 py-2 font-mono text-[13px] outline-none focus:border-violet" />
          </label>
          <label className="flex flex-col gap-1.5">
            <span className="text-[13px] font-semibold text-ink">X-Tailbee-Signature you received (optional)</span>
            <input
              value={received}
              onChange={(e) => setReceived(e.target.value)}
              placeholder="sha256=…"
              className="rounded-xl border border-line px-3 py-2 font-mono text-[13px] outline-none focus:border-violet"
            />
          </label>
        </div>
        <div className="rounded-xl bg-ink px-4 py-3 font-mono text-[12.5px] text-[#e9e7f5]">
          <span className="text-[#b7b3cf]">X-Tailbee-Signature: </span>
          <span className="break-all">{sig || "…"}</span>
        </div>
        {check && (
          <p className={`flex items-center gap-2 text-[14px] font-semibold ${ok ? "text-mint-ink" : "text-coral-ink"}`}>
            {ok ? <CheckCircle2 className="size-5" /> : <XCircle className="size-5" />}
            {ok ? "Signatures match: the request came from Tailbee and the body is unchanged." : "No match. Check the secret, and sign the raw bytes before parsing the JSON."}
          </p>
        )}
      </div>
    </div>
  );
}
