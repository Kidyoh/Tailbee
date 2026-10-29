import { Globe, Lock, ShieldCheck } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { RequestBuilder } from "@/components/docs/api/request-builder";
import { SchemaView } from "@/components/docs/api/schema-view";
import { Method } from "@/components/docs/mdx";
import { API_TAGS } from "@/lib/docs/nav";
import { example, operationsFor, resolve, typeLabel, type Access, type Operation, type Schema } from "@/lib/docs/openapi";

export const dynamicParams = false;

export function generateStaticParams() {
  return API_TAGS.map((t) => ({ tag: t.tag }));
}

export async function generateMetadata({ params }: { params: Promise<{ tag: string }> }): Promise<Metadata> {
  const { tag } = await params;
  const t = API_TAGS.find((x) => x.tag === tag);
  return { title: `${t?.title ?? tag} API`, description: t?.blurb ?? "", alternates: { canonical: `/docs/api/${tag}` } };
}

const ACCESS: Record<Access, { label: string; cls: string; Icon: typeof Lock }> = {
  public: { label: "Public", cls: "bg-mint text-mint-ink", Icon: Globe },
  user: { label: "Any signed-in user", cls: "bg-sky text-sky-ink", Icon: Lock },
  admin: { label: "Admin only", cls: "bg-peach text-coral-ink", Icon: ShieldCheck },
};

function events(s: Schema | undefined): { name: string; data?: Schema }[] {
  return (s?.items?.oneOf ?? []).map((o) => ({ name: String(o.properties?.event?.const ?? o.title ?? ""), ...(o.properties?.data ? { data: o.properties.data } : {}) }));
}

function Op({ op }: { op: Operation }) {
  const a = ACCESS[op.access];
  const ok = op.responses.find((r) => r.status.startsWith("2"));
  const builderParams = op.params
    .filter((p) => p.in === "path" || p.in === "query")
    .map((p) => {
      const s = resolve(p.schema);
      const ex = s?.examples?.[0] ?? s?.default;
      return {
        name: p.name,
        in: p.in,
        ...(p.required ? { required: true } : {}),
        ...(ex !== undefined ? { example: String(ex) } : p.in === "path" ? { example: "1" } : {}),
        ...(s?.enum ? { enum: s.enum.map(String) } : {}),
      };
    });
  return (
    <section className="border-t border-line pt-2">
      <h2 id={op.anchor}>{op.summary}</h2>
      <div className="not-prose -mt-2 flex flex-wrap items-center gap-2">
        <Method m={op.method} />
        <code className="rounded-lg bg-soft px-2 py-1 font-mono text-[13.5px] text-ink">{op.path}</code>
        <span className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[12px] font-semibold ${a.cls}`}>
          <a.Icon className="size-3" /> {a.label}
        </span>
        {ok?.stream && <span className="rounded-full bg-lilac px-2 py-0.5 text-[12px] font-semibold text-violet-ink">Server-Sent Events</span>}
      </div>
      {op.description && op.description !== op.summary && <p>{op.description}</p>}

      {op.params.length > 0 && (
        <>
          <h3 className="!mt-7 !text-[1.02rem]">Parameters</h3>
          <div className="docs-table">
            <table>
              <thead>
                <tr>
                  <th>Name</th>
                  <th>In</th>
                  <th>Type</th>
                  <th>Description</th>
                </tr>
              </thead>
              <tbody>
                {op.params.map((p) => {
                  const s = resolve(p.schema);
                  return (
                    <tr key={p.in + p.name}>
                      <td>
                        <code>{p.name}</code>
                        {p.required && <span className="ml-1 text-coral-ink">*</span>}
                      </td>
                      <td className="text-muted">{p.in}</td>
                      <td className="whitespace-nowrap font-mono text-[12.5px] text-violet-ink">{typeLabel(p.schema)}</td>
                      <td>
                        {p.description ?? s?.description}
                        {s?.enum && <span className="block font-mono text-[12px] text-muted">{s.enum.map((v) => String(v)).join(" · ")}</span>}
                        {s?.default !== undefined && <span className="block text-[12.5px] text-muted">Default: {JSON.stringify(s.default)}</span>}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </>
      )}

      {op.body && (
        <>
          <h3 className="!mt-7 !text-[1.02rem]">Request body</h3>
          <SchemaView schema={op.body} />
        </>
      )}

      {ok && (
        <>
          <h3 className="!mt-7 !text-[1.02rem]">
            Response <span className="font-mono text-[13px] font-semibold text-mint-ink">{ok.status}</span>
          </h3>
          {ok.stream ? (
            <ul>
              {events(ok.schema).map((e) => (
                <li key={e.name}>
                  <code>event: {e.name}</code> with <code>data</code> of type <code>{typeLabel(e.data)}</code>
                </li>
              ))}
            </ul>
          ) : ok.schema ? (
            <SchemaView schema={ok.schema} />
          ) : (
            <p className="text-muted">No content.</p>
          )}
        </>
      )}
      <RequestBuilder
        method={op.method}
        path={op.path}
        params={builderParams}
        {...(op.body ? { body: JSON.stringify(example(op.body), null, 2) } : {})}
        isPublic={op.access === "public"}
        stream={!!ok?.stream}
      />
    </section>
  );
}

export default async function ApiTagPage({ params }: { params: Promise<{ tag: string }> }) {
  const { tag } = await params;
  const t = API_TAGS.find((x) => x.tag === tag);
  if (!t) notFound();
  const ops = operationsFor(tag);
  return (
    <>
      <h1>{t.title} API</h1>
      <p>
        {t.blurb} Every endpoint needs an API token or a session unless marked public; see <Link href="/docs/api">the API overview</Link> for authentication,
        errors and pagination.
      </p>
      <div className="not-prose my-6 flex flex-col divide-y divide-line rounded-2xl border border-line">
        {ops.map((o) => (
          <a key={o.anchor} href={`#${o.anchor}`} className="flex items-center gap-3 px-4 py-2.5 hover:bg-soft">
            <span className="w-14 shrink-0">
              <Method m={o.method} />
            </span>
            <code className="min-w-0 flex-1 truncate font-mono text-[13px] text-ink">{o.path}</code>
            <span className="hidden text-[13px] text-muted sm:block">{o.summary}</span>
          </a>
        ))}
      </div>
      {ops.map((o) => (
        <Op key={o.anchor} op={o} />
      ))}
    </>
  );
}
