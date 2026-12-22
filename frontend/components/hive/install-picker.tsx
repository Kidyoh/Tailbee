"use client";

// Pick where Tailbee runs; get the exact commands.
import { Boxes, Check, Container, Copy, Laptop, Layers, Server, Share2, Workflow } from "lucide-react";
import { useState } from "react";
import { CopyCommand } from "@/components/copy-command";
import { COMPOSE, DOCKER_RUN, INSTALL_SH } from "@/lib/site";

type Option = { id: string; label: string; icon: React.ReactNode; blurb: string; command?: string; file?: { name: string; body: string }; then: string[] };

const OPTIONS: Option[] = [
  {
    id: "linux",
    label: "Linux server",
    icon: <Server />,
    blurb: "Install the binary, then answer three questions: admin password, your domain, and how it runs.",
    command: `${INSTALL_SH}\nsudo tailbee setup`,
    then: ["Your domain gets HTTPS from Let's Encrypt, automatically", "Runs as a hardened systemd service", "Every container on the server appears within a second"],
  },
  {
    id: "mac",
    label: "Your computer",
    icon: <Laptop />,
    blurb: "Put it in front of any command, on a Mac or Linux. No Docker, no account.",
    command: `${INSTALL_SH}\ntailbee run npm run dev`,
    then: ["Your app runs as before; the link it prints opens its logs, signed in", "Run tailbee alone to see Docker containers and PM2 apps too"],
  },
  {
    id: "pm2",
    label: "PM2",
    icon: <Workflow />,
    blurb: "Already running Node apps with PM2? They are found by themselves.",
    command: `${INSTALL_SH}\ntailbee`,
    then: ["Every PM2 app appears by name, stdout and stderr together", "Crashes and restarts become events"],
  },
  {
    id: "docker",
    label: "Docker",
    icon: <Container />,
    blurb: "One container, the Docker socket read-only, a volume for the data.",
    command: DOCKER_RUN,
    then: ["Open http://localhost:7070", "The first visit asks for a setup code from docker logs tailbee"],
  },
  {
    id: "compose",
    label: "Compose",
    icon: <Layers />,
    blurb: "Add it next to your stack.",
    file: { name: "docker-compose.yml", body: COMPOSE },
    then: ["docker compose up -d", "Sign in as admin with the password you set"],
  },
  {
    id: "k8s",
    label: "Kubernetes",
    icon: <Boxes />,
    blurb: "Run the hub in your cluster; then add every node with one kubectl apply from Hosts → Add a host.",
    command: `kubectl create namespace tailbee\nkubectl -n tailbee create secret generic tailbee-admin --from-literal=password='choose-a-long-one'\nkubectl apply -f https://raw.githubusercontent.com/kidyoh/tailbee/main/deploy/kubernetes/hub.yaml`,
    then: ["A DaemonSet agent on every node reads pod logs read-only", "Restarts, OOM kills and rollouts become events"],
  },
  {
    id: "more",
    label: "More servers",
    icon: <Share2 />,
    blurb: "Already have a hub? Each extra server is one line, from Hosts → Add a host.",
    command: "curl -fsSL https://logs.example.com/join/tbee_join_… | sudo sh",
    then: ["The agent dials out over HTTPS: no ports to open", "Agents update themselves when you upgrade the hub", "Or install on many at once: tailbee hosts add root@web-1 root@web-2"],
  },
];

function FileBlock({ name, body }: { name: string; body: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <div className="relative overflow-hidden rounded-xl bg-ink text-[#e9e7f5]">
      <div className="flex items-center justify-between border-b border-white/10 px-4 py-2 font-mono text-[11.5px] text-white/50">
        {name}
        <button
          onClick={() => {
            void navigator.clipboard?.writeText(body);
            setCopied(true);
            setTimeout(() => setCopied(false), 1600);
          }}
          aria-label={copied ? "Copied" : "Copy file"}
          className="inline-flex size-7 items-center justify-center rounded-md hover:bg-white/10"
        >
          {copied ? <Check className="size-4 text-[#8fe3a6]" /> : <Copy className="size-4" />}
        </button>
      </div>
      <pre className="max-h-[300px] overflow-auto px-4 py-3 font-mono text-[12.5px] leading-6">{body}</pre>
    </div>
  );
}

export function InstallPicker() {
  const [sel, setSel] = useState("linux");
  const o = OPTIONS.find((x) => x.id === sel)!;
  return (
    <div className="grid gap-6 lg:grid-cols-[minmax(0,0.85fr)_minmax(0,1.15fr)] [&>*]:min-w-0">
      <div role="radiogroup" aria-label="Where will Tailbee run?" className="grid grid-cols-2 gap-2.5 sm:grid-cols-3 lg:grid-cols-2">
        {OPTIONS.map((x) => (
          <button
            key={x.id}
            role="radio"
            aria-checked={sel === x.id}
            onClick={() => setSel(x.id)}
            className={`flex items-center gap-2.5 rounded-2xl border-2 px-3.5 py-3 text-left text-[14.5px] font-semibold transition-all [&_svg]:size-5 ${
              sel === x.id ? "border-ink bg-ink text-yellow shadow-[0_6px_0_rgb(25_21_54/0.25)]" : "border-ink/10 bg-white hover:-translate-y-0.5 hover:border-ink/30"
            }`}
          >
            {x.icon}
            {x.label}
          </button>
        ))}
      </div>
      <div className="flex flex-col gap-4">
        <p className="text-[15.5px] leading-relaxed text-ink-2">{o.blurb}</p>
        {o.command && <CopyCommand command={o.command} />}
        {o.file && <FileBlock name={o.file.name} body={o.file.body} />}
        <ul className="flex flex-col gap-2">
          {o.then.map((t) => (
            <li key={t} className="flex items-start gap-2.5 text-[14.5px]">
              <span className="mt-0.5 flex size-5 shrink-0 items-center justify-center rounded-full bg-mint text-mint-ink">
                <Check className="size-3.5" />
              </span>
              {t}
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}
