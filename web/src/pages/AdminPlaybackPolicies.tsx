import { useState } from "react";
import { Link, useSearchParams } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { captureProfileRequestContext } from "@/api/client";
import {
  adminAuthorityScope,
  captureAdminAuthority,
  requireAdminAuthority,
  type AdminAuthority,
} from "@/api/v2/adminAuthority";
import { listAdminDevices } from "@/api/v2/adminDevices";
import { v2, V2ProblemError, type V2Body, type V2Result } from "@/api/v2/request";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useT, type MessageKey } from "@/i18n";

type State = V2Result<"GET /api/v2/admin/playback-policy/engine">;
type Edit = V2Body<"PUT /api/v2/admin/playback-policy/engine">;
type ObjectRule = NonNullable<Edit["object"]>;
type Branch = NonNullable<Edit["branch"]>;
type Scope = Branch["scope"];
type Setting = NonNullable<ObjectRule["settings"]>[number];
type Submit = (edit: Omit<Edit, "generation">) => void;
type Panel = { state: State; save: Submit };
type Inspect = (id: string) => void;
const dot = " · ";
const slash = " / ";
const space = " ";
const unit = "kbps";
const arrow = " → ";
const dash = "—";
const forms = ["phone", "tv", "tablet", "desktop"];
const platforms = ["android", "ios", "tvos", "roku", "web", "windows", "macos", "linux", "firetv"];
const card = "min-w-0 rounded-xl border border-border bg-surface/30 p-4 space-y-3 wrap-anywhere";
const row = "flex flex-wrap items-center gap-2";
const selectClass = "w-full min-w-0 rounded-md border border-border bg-background p-2 text-sm";
const hint = "text-muted-foreground text-sm";
function useLabel() {
  const t = useT();
  return (key: string) => t(("web.admin.playbackEngine." + key) as MessageKey);
}
function useAdminRead<T>(
  keys: unknown[],
  read: (ctx: AdminAuthority) => Promise<T>,
  enabled = true,
) {
  const authority = captureProfileRequestContext();
  return useQuery({
    queryKey: ["admin", "playback-engine", adminAuthorityScope(authority), ...keys],
    enabled: !!authority && enabled,
    retry: false,
    staleTime: keys[0] === "state" ? Infinity : 0,
    refetchOnWindowFocus: false,
    queryFn: async () => {
      const ctx = authority ?? captureAdminAuthority();
      requireAdminAuthority(ctx);
      const value = await read(ctx);
      requireAdminAuthority(ctx);
      return value;
    },
  });
}
function scopeName(s: Scope, global: string) {
  return s.device
    ? `${s.account}:${s.device}`
    : [s.type, s.platform].filter(Boolean).join(" / ") || global;
}
function valueText(v: Setting, label: (s: string) => string) {
  return v.kbps
    ? `${v.kbps.toLocaleString()} kbps`
    : label(/^\d/.test(v.mode) ? "size" + v.mode.slice(0, -1) : v.mode);
}

export default function AdminPlaybackPolicies() {
  const label = useLabel();
  const client = useQueryClient();
  const authority = captureProfileRequestContext();
  const scope = adminAuthorityScope(authority);
  const [params, setParams] = useSearchParams();
  const id = params.get("attempt") ?? "";
  const [section, setSection] = useState("overview");
  const tab = id ? "results" : section;
  const [selected, select] = useState("");
  const read = useAdminRead(["state"], (profileContext) =>
    v2("GET /api/v2/admin/playback-policy/engine", { profileContext }),
  );
  const mutation = useMutation({
    retry: false,
    mutationFn: async (body: Edit) => {
      const profileContext = authority ?? captureAdminAuthority();
      requireAdminAuthority(profileContext);
      const res = await v2("PUT /api/v2/admin/playback-policy/engine", { profileContext, body });
      requireAdminAuthority(profileContext);
      return res;
    },
    onSuccess: (res, edit) => {
      if (edit.action === "object" && !edit.object?.id)
        select(res.config.objects?.at(-1)?.id ?? "");
      if (edit.action === "delete") select("");
      if (edit.action === "toggle") void read.refetch();
      else client.setQueryData(["admin", "playback-engine", scope, "state"], res);
    },
  });
  const state = read.data;
  const stale = mutation.error instanceof V2ProblemError && mutation.error.status === 409;
  function navigate(name: string) {
    if (id) setParams({});
    setSection(name);
    if (!mutation.isPending && !stale) mutation.reset();
  }
  function inspect(object: string) {
    select(object);
    navigate("objects");
  }
  function reload() {
    mutation.reset();
    select("");
    void client.invalidateQueries({ queryKey: ["admin", "playback-engine", scope] });
  }
  const save: Submit = (edit) => {
    if (state && !mutation.isPending && !stale && !read.isFetching)
      mutation.mutate({ ...edit, generation: state.config.generation });
  };
  return (
    <div className="mx-auto max-w-6xl space-y-5 p-4 md:p-6">
      <header className="space-y-1">
        <h1 className="text-2xl font-semibold">{label("title")}</h1>
        <p className={hint}>{label("intro")}</p>
      </header>
      <nav className={row} aria-label={label("title")}>
        {["overview", "management", "objects", "results"].map((name) => (
          <Button
            key={name}
            aria-pressed={tab === name}
            variant={tab === name ? "default" : "outline"}
            onClick={() => navigate(name)}
          >
            {label(name)}
          </Button>
        ))}
        <Button variant="ghost" disabled={read.isFetching || mutation.isPending} onClick={reload}>
          {label("reload")}
        </Button>
      </nav>
      {(read.isError || mutation.isError) && (
        <p role="alert">{label(stale ? "conflict" : "error")}</p>
      )}
      {mutation.isSuccess && <p role="status">{label("saved")}</p>}
      {read.isLoading && <p>{label("loading")}</p>}
      {state && !read.isError && (
        <fieldset
          className="min-w-0 space-y-4"
          disabled={stale || mutation.isPending || read.isFetching}
        >
          {state.config.invalid && <p role="alert">{label("invalid")}</p>}
          {tab === "overview" && <Overview state={state} save={save} inspect={inspect} />}
          {tab === "management" && <Management state={state} save={save} inspect={inspect} />}
          {tab === "objects" && (
            <Objects
              key={scope + state.config.generation}
              state={state}
              save={save}
              selected={selected}
              select={select}
            />
          )}
          {tab === "results" && (
            <Results
              key={id}
              attempt={id}
              lookup={(attempt) => {
                setSection("results");
                setParams({ attempt });
              }}
            />
          )}
        </fieldset>
      )}
    </div>
  );
}

function Overview({ state: { config }, save, inspect }: Panel & { inspect: Inspect }) {
  const label = useLabel();
  const [offset, page] = useState(0);
  const read = useAdminRead(
    ["coverage", config.generation, offset],
    (profileContext) =>
      v2("GET /api/v2/admin/playback-policy/engine/coverage", {
        profileContext,
        query: { offset },
      }),
    !config.invalid,
  );
  const objects = config.objects ?? [];
  const used = new Set(config.scopes?.flatMap((s) => s.links?.map((l) => l.object) ?? []));
  const coverage = read.data;
  return (
    <>
      <section className={card}>
        <div className={row}>
          <h2 className="grow text-xl font-semibold">{label(config.enabled ? "on" : "off")}</h2>
          <Button
            disabled={config.invalid && !config.enabled}
            onClick={() => save({ action: "toggle", enabled: !config.enabled })}
          >
            {label(config.enabled ? "turnOff" : "turnOn")}
          </Button>
        </div>
        <p className={hint}>
          {label("switchHelp")} {label("noFacts")}
        </p>
        <dl className="grid grid-cols-2 gap-2 sm:grid-cols-3">
          {[
            ["generation", config.generation],
            ["enabled", objects.filter((o) => o.enabled).length],
            ["unlinked", objects.filter((o) => !used.has(o.id ?? "")).length],
          ].map(([key, n]) => (
            <div className="bg-muted/50 rounded-lg p-3" key={key}>
              <dt className={hint}>{label(String(key))}</dt>
              <dd className="text-xl font-semibold">{n}</dd>
            </div>
          ))}
        </dl>
      </section>
      {read.isError && <p role="alert">{label("error")}</p>}
      {coverage && coverage.generation !== config.generation && (
        <p role="alert">{label("conflict")}</p>
      )}
      {coverage && coverage.generation === config.generation && (
        <section className={card}>
          <h2 className="text-lg font-semibold">{label("coverage")}</h2>
          <p className={hint}>{label("coverageHelp")}</p>
          {!coverage.rows?.length && <p>{label("empty")}</p>}
          {coverage.rows?.map((r) => {
            const fields = r.fields ?? [];
            const count = fields.filter((f) => f.winner).length;
            const uncertain = fields.filter((f) => f.conditional).length;
            const status = !r.active
              ? "dormant"
              : !config.enabled
                ? "off"
                : uncertain
                  ? "conditional"
                  : count === 0
                    ? "active"
                    : count === fields.length
                      ? "full"
                      : "partial";
            return (
              <details key={r.account + ":" + r.device} className="border-border border-t py-3">
                <summary className="cursor-pointer">
                  <strong>
                    {r.name}
                    {slash}
                    {r.receiver || r.device}
                  </strong>
                  {space}
                  {dot}
                  {count}
                  {slash}
                  {fields.length}
                  {dot}
                  {label(status)} {uncertain > 0 && uncertain}
                  {space}
                  {Array.from(new Set(fields.map((f) => f.winner?.name).filter(Boolean))).join(
                    ", ",
                  )}
                </summary>
                <p className={hint}>
                  {label("observed")}
                  {dot}
                  {r.observed ? new Date(r.observed).toLocaleString() : label("unknown")}
                  {dot}
                  {r.facts.type} {r.facts.platform}
                </p>
                {fields.map((f) => (
                  <div key={f.existing.key} className={row}>
                    <span>
                      {label(f.existing.key)}
                      {dot}
                      {valueText(f.existing, label)}
                    </span>
                    {f.conditional ? (
                      label("conditional")
                    ) : f.winner ? (
                      <>
                        <span>
                          {arrow}
                          {valueText(f.winner.value, label)} {f.same && label("same")}
                        </span>
                        <Button variant="outline" onClick={() => inspect(f.winner!.link.object)}>
                          {f.winner.name}
                        </Button>
                      </>
                    ) : (
                      label(!r.active ? "dormant" : "active")
                    )}
                  </div>
                ))}
                <Link
                  className="underline"
                  to={`/admin/devices/${r.account}/${encodeURIComponent(r.device)}`}
                >
                  {label("edit")}
                </Link>
              </details>
            );
          })}
          <div className={row}>
            <Button variant="outline" disabled={!offset} onClick={() => page(offset - 50)}>
              {label("previous")}
            </Button>
            <Button variant="outline" disabled={!coverage.more} onClick={() => page(offset + 50)}>
              {label("next")}
            </Button>
          </div>
        </section>
      )}
    </>
  );
}

function Objects({ state, save, selected, select }: Panel & { selected: string; select: Inspect }) {
  const label = useLabel();
  const objects = state.config.objects ?? [];
  const current = objects.find((o) => o.id === selected);
  return (
    <div className="grid gap-4 md:grid-cols-[15rem_1fr]">
      <aside className={card}>
        <Button variant="outline" onClick={() => select("")}>
          {label("newObject")}
        </Button>
        {objects.map((o) => (
          <button
            type="button"
            aria-pressed={o === current}
            className="hover:bg-muted aria-pressed:bg-muted block w-full rounded p-2 text-start"
            key={o.id}
            onClick={() => select(o.id ?? "")}
          >
            {o.name}
            <small className="block">{label(o.enabled ? "enabled" : "disabled")}</small>
          </button>
        ))}
      </aside>
      <Editor key={selected} state={state} save={save} current={current} />
    </div>
  );
}
function Editor({ state, save, current }: Panel & { current?: ObjectRule }) {
  const label = useLabel();
  const [draft, set] = useState<ObjectRule>(current ?? { name: "", enabled: false });
  const linked =
    state.config.scopes?.filter((b) => b.links?.some((l) => l.object === current?.id)) ?? [];
  const conditions = ["account", "receiver", "type", "platform", "location"];
  function update(key: string, mode: string, kbps?: number) {
    const settings = draft.settings?.filter((s) => s.key !== key) ?? [];
    if (mode) settings.push({ key, mode, kbps });
    set({ ...draft, settings });
  }
  return (
    <form
      className={card}
      onSubmit={(e) => {
        e.preventDefault();
        const data = new FormData(e.currentTarget);
        const values = (name: string) =>
          String(data.get(name) ?? "")
            .split(",")
            .map((s) => s.trim())
            .filter(Boolean);
        const filters = conditions
          .map((field) => ({
            field,
            include: values(field + "include"),
            exclude: values(field + "exclude"),
          }))
          .filter((c) => c.include.length || c.exclude.length);
        save({
          action: "object",
          object: { ...draft, name: draft.name.trim(), conditions: filters },
        });
      }}
    >
      <h2 className="text-lg font-semibold">{current?.name ?? label("newObject")}</h2>
      {!current ? (
        <p className={hint}>{label("newHelp")}</p>
      ) : (
        <p>
          {label("affects")}
          {dot}
          {linked.map((b) => scopeName(b.scope, label("global"))).join(", ") || label("unlinked")}
        </p>
      )}
      <label className="block">
        {label("name")}
        <Input
          required
          maxLength={80}
          value={draft.name}
          onChange={(e) => set({ ...draft, name: e.target.value })}
        />
      </label>
      <label className="block">
        {label("description")}
        <Input
          maxLength={512}
          value={draft.description ?? ""}
          onChange={(e) => set({ ...draft, description: e.target.value })}
        />
      </label>
      {current && (
        <label className={row}>
          <input
            type="checkbox"
            checked={draft.enabled}
            onChange={(e) => set({ ...draft, enabled: e.target.checked })}
          />
          {label("enabled")}
        </label>
      )}
      {["network", "video"].map((category) => (
        <fieldset key={category} className="min-w-0 space-y-4">
          <legend className="font-semibold">
            {label(category === "network" ? "bandwidth" : "video")}
          </legend>
          {state.templates
            ?.filter((t) => t.category === category)
            .map((t) => {
              const value = draft.settings?.find((s) => s.key === t.key);
              return (
                <div key={t.key} className="grid gap-2 sm:grid-cols-[1fr_12rem]">
                  <div>
                    <label htmlFor={t.key}>{label(t.key)}</label>
                    <p className={hint}>
                      {label(t.key + "Help")} {t.may_encode && label("encode")}
                    </p>
                  </div>
                  <div>
                    <select
                      id={t.key}
                      className={selectClass}
                      value={value?.mode ?? ""}
                      onChange={(e) => update(t.key, e.target.value)}
                    >
                      <option value="">{label("inherit")}</option>
                      {t.modes?.map((mode) => (
                        <option key={mode} value={mode}>
                          {valueText({ key: t.key, mode }, label)}
                        </option>
                      ))}
                    </select>
                    {value && value.mode === t.numeric_mode && (
                      <label className="block">
                        {unit}
                        <Input
                          type="number"
                          required
                          min={t.minimum}
                          max={t.maximum}
                          value={value.kbps ?? ""}
                          onChange={(e) =>
                            update(
                              t.key,
                              value.mode,
                              e.target.value ? Number(e.target.value) : undefined,
                            )
                          }
                        />
                      </label>
                    )}
                  </div>
                </div>
              );
            })}
        </fieldset>
      ))}
      <fieldset className="min-w-0 space-y-2">
        <legend className="font-semibold">{label("filters")}</legend>
        <p className={hint}>{label("filterHelp")}</p>
        {conditions.map((field) => {
          const condition = draft.conditions?.find((c) => c.field === field);
          return (
            <div key={field}>
              <p>{label(field)}</p>
              {(field === "platform" || field === "type") && (
                <p className={hint}>{(field === "platform" ? platforms : forms).join(", ")}</p>
              )}
              <div className="grid gap-2 sm:grid-cols-2">
                {(["include", "exclude"] as const).map((kind) => (
                  <label className={hint} key={kind}>
                    {label(kind)}
                    <Input
                      aria-label={label(kind) + space + label(field)}
                      name={field + kind}
                      defaultValue={condition?.[kind]?.join(", ")}
                    />
                  </label>
                ))}
              </div>
            </div>
          );
        })}
      </fieldset>
      <div className={row}>
        <Button type="submit" disabled={!draft.name.trim()}>
          {label("save")}
        </Button>
        {current && !linked.length && (
          <Button
            type="button"
            variant="outline"
            onClick={() => save({ action: "delete", id: current.id })}
          >
            {label("remove")}
          </Button>
        )}
      </div>
    </form>
  );
}

function Management({ state, save, inspect }: Panel & { inspect: Inspect }) {
  const label = useLabel();
  const devices = useAdminRead(["devices", state.config.generation], listAdminDevices);
  const [scope, set] = useState<Scope>({});
  const [choice, choose] = useState("");
  const name = (s: Scope) => scopeName(s, label("global"));
  const scopes = state.config.scopes ?? [];
  const objects = state.config.objects ?? [];
  const branch = scopes.find((b) => name(b.scope) === name(scope)) ?? { scope, blocked: false };
  const links = branch.links ?? [];
  const kind = scope.device
    ? "receiver"
    : scope.platform
      ? "platform"
      : scope.type
        ? "type"
        : "global";
  const available = objects.filter(
    (o) =>
      !links.some((l) => l.object === o.id) &&
      o.settings?.every((s) =>
        state.templates?.find((t) => t.key === s.key)?.scopes?.includes(kind),
      ) !== false,
  );
  const enabled = available.some((o) => o.id === choice);
  function write(next: typeof links, blocked = branch.blocked) {
    save({
      action: "scope",
      branch: { scope, blocked, links: next.map((l, i) => ({ ...l, order: i + 1 })) },
    });
  }
  function move(from: number, to: number) {
    const next = links.slice();
    const [item] = next.splice(from, 1);
    if (!item) return;
    next.splice(to, 0, item);
    write(next);
  }
  function pick(s: Scope, title = name(s)) {
    return (
      <button
        type="button"
        key={name(s)}
        aria-pressed={name(s) === name(scope)}
        onClick={() => {
          set(s);
          choose("");
        }}
        className="hover:bg-muted aria-pressed:bg-muted block w-full rounded p-2 text-start"
      >
        {title}
      </button>
    );
  }
  const inventory =
    devices.data?.map((d) => ({
      account: d.user_id,
      device: d.device_id,
      title: d.username + " / " + (d.device_name || d.device_id),
    })) ?? [];
  const parents = scopes.filter(
    (b) =>
      !b.scope.device &&
      name(b.scope) !== name(scope) &&
      kind !== "global" &&
      (!b.scope.type || (scope.platform && scope.type === b.scope.type && !b.scope.platform)),
  );
  const info = (id: string) => {
    const o = objects.find((item) => item.id === id);
    return (
      <div className="grow">
        <button type="button" className="font-semibold underline" onClick={() => inspect(id)}>
          {o?.name}
        </button>
        {space}
        {!o?.enabled && label("disabled")}
        <p className={hint}>
          {o?.settings?.map((s) => label(s.key) + dot + valueText(s, label)).join(" / ") ||
            label("inherit")}
        </p>
      </div>
    );
  };
  return (
    <div className="grid gap-4 md:grid-cols-[15rem_1fr]">
      <aside className={card}>
        <h2 className="font-semibold">{label("tree")}</h2>
        {pick({})}
        {forms.map((type) => (
          <details key={type}>
            <summary className="cursor-pointer">{type}</summary>
            <div className="ms-3">
              {pick({ type })}
              {platforms.map((platform) => pick({ type, platform }, platform))}
            </div>
          </details>
        ))}
        <h3 className="font-semibold">{label("receivers")}</h3>
        {devices.isError && <p role="alert">{label("error")}</p>}
        {inventory.map((d) => pick({ account: d.account, device: d.device }, d.title))}
        {scopes
          .filter((b) => b.scope.device && !inventory.some((d) => name(d) === name(b.scope)))
          .map((b) => pick(b.scope))}
      </aside>
      <section className={card}>
        <h2 className="text-lg font-semibold">{name(scope)}</h2>
        <p className={hint}>{label("orderHelp")}</p>
        {scope.device && <p className={hint}>{label("receiverHelp")}</p>}
        {scope.device && (links.length > 1 || branch.blocked) && (
          <Button variant="outline" onClick={() => write([], false)}>
            {label("unlink")}
            {dot}
            {name(scope)}
          </Button>
        )}
        {kind !== "global" && (
          <>
            <label className={row}>
              <input
                type="checkbox"
                checked={branch.blocked}
                onChange={(e) => write(links, e.target.checked)}
              />
              {label("blocked")}
            </label>
            <h3 className="font-semibold">{label("parents")}</h3>
            {parents.map((b) => (
              <div key={name(b.scope)}>
                {b.links?.map((l) => (
                  <div className={row} key={l.id}>
                    {name(b.scope)}
                    {dot}
                    {l.order} {info(l.object)}
                    {!l.enabled
                      ? label("disabled")
                      : l.enforced
                        ? label("enforced")
                        : branch.blocked || (!b.scope.type && parents.some((p) => p.blocked))
                          ? label("blockedLink")
                          : null}
                  </div>
                ))}
              </div>
            ))}
          </>
        )}
        <h3 className="font-semibold">{label("links")}</h3>
        {links.map((l, i) => (
          <div className={card} key={l.id}>
            <div className={row}>
              {l.order} {info(l.object)}
            </div>
            <div className={row}>
              {(["enabled", "enforced"] as const).map((key) => (
                <label key={key} className={row}>
                  <input
                    type="checkbox"
                    checked={l[key]}
                    onChange={(e) =>
                      write(
                        links.map((item) =>
                          item === l ? { ...item, [key]: e.target.checked } : item,
                        ),
                      )
                    }
                  />
                  {label(key)}
                </label>
              ))}
            </div>
            <div className={row}>
              <Button variant="outline" disabled={!i} onClick={() => move(i, i - 1)}>
                {label("up")}
              </Button>
              <Button
                variant="outline"
                disabled={i + 1 === links.length}
                onClick={() => move(i, i + 1)}
              >
                {label("down")}
              </Button>
              <Button variant="ghost" onClick={() => write(links.filter((item) => item !== l))}>
                {label("unlink")}
              </Button>
            </div>
          </div>
        ))}
        <select
          className={selectClass}
          aria-label={label("objects")}
          value={enabled ? choice : ""}
          onChange={(e) => choose(e.target.value)}
        >
          <option value="">{dash}</option>
          {available.map((o) => (
            <option key={o.id} value={o.id}>
              {o.name}
            </option>
          ))}
        </select>
        <Button
          disabled={!enabled}
          onClick={() =>
            write([
              ...links,
              { object: choice, order: links.length + 1, enabled: true, enforced: false },
            ])
          }
        >
          {label("link")}
        </Button>
      </section>
    </div>
  );
}

function Results({ attempt, lookup }: { attempt: string; lookup: (id: string) => void }) {
  const label = useLabel();
  const [input, set] = useState(attempt);
  const {
    data: d,
    isError,
    isLoading,
  } = useAdminRead(
    ["result", attempt],
    (profileContext) =>
      v2("GET /api/v2/admin/playback-policy/engine/result", { profileContext, query: { attempt } }),
    !!attempt,
  );
  const snapshot = d?.policy.engine;
  const trace = snapshot?.trace;
  const facts = trace?.facts;
  function rule(p: NonNullable<typeof snapshot>["baseline"]) {
    return [p.network, p.hevc, p.decoder_kbps || "", p.level_kbps || ""]
      .filter(Boolean)
      .join(" · ");
  }
  return (
    <section className={card}>
      <form
        className={row}
        onSubmit={(e) => {
          e.preventDefault();
          lookup(input.trim());
        }}
      >
        <label className="min-w-0 grow">
          {label("attempt")}
          <Input value={input} maxLength={256} onChange={(e) => set(e.target.value)} />
        </label>
        <Button type="submit" disabled={!input.trim()}>
          {label("lookup")}
        </Button>
      </form>
      {isError && <p role="alert">{label("unavailable")}</p>}
      {isLoading && <p>{label("loading")}</p>}
      {d && (
        <>
          <h2 className="text-lg font-semibold">{label("historical")}</h2>
          {snapshot && trace && facts ? (
            <>
              <p>
                {label("generation")} {trace.generation}
                {dot}
                {label("facts")}
                {dot}
                {[facts.account, facts.device, facts.type, facts.platform, facts.location]
                  .filter(Boolean)
                  .join(" / ")}
              </p>
              <p>
                {label("baseline")}
                {dot}
                {rule(snapshot.baseline)}
                {dot}
                {snapshot.network_source}
                {slash}
                {snapshot.decoder_source}
              </p>
              <h3 className="font-semibold">{label("winners")}</h3>
              {trace.winners?.map((w) => (
                <div key={w.value.key} className={card}>
                  <strong>
                    {label(w.value.key)}
                    {dot}
                    {valueText(w.value, label)}
                  </strong>
                  <p>
                    {w.name}
                    {dot}
                    {scopeName(w.scope, label("global"))}
                    {dot}
                    {w.link.order}
                    {space}
                    {w.link.enforced && label("enforced")}
                    {dot}
                    {label(w.reason)}
                  </p>
                  <small>
                    {w.link.object}
                    {slash}
                    {w.link.id}
                  </small>
                </div>
              ))}
              <details>
                <summary className="cursor-pointer">{label("skipped")}</summary>
                {trace.reasons?.map((reason, i) => (
                  <p key={i}>
                    {reason.link}
                    {dot}
                    {reason.code}
                  </p>
                ))}
                {trace.truncated && label("truncated")}
              </details>
            </>
          ) : (
            <p>{label("old")}</p>
          )}
          <p>
            {label("effective")}
            {dot}
            {rule(d.policy)}
          </p>
          <p>
            {label("constraints")}
            {dot}
            {d.quality || dash}
            {slash}
            {d.viewer_cap_kbps || dash}
            {slash}
            {d.server_cap_kbps || dash}
            {space}
            {unit}
          </p>
          <p>
            {label("delivery")}
            {dot}
            {d.decision}
            {dot}
            {d.delivery}
            {dot}
            {label(d.video_copied ? "copy" : "notCopied")}
            {dot}
            {d.adaptation}
          </p>
        </>
      )}
    </section>
  );
}
