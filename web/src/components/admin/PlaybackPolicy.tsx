import { Link } from "react-router";
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { captureProfileRequestContext } from "@/api/client";
import {
  adminAuthorityScope,
  captureAdminAuthority,
  requireAdminAuthority,
} from "@/api/v2/adminAuthority";
import { v2, type V2Result } from "@/api/v2/request";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useT, type MessageKey, type Translate } from "@/i18n";

type View = V2Result<"GET /api/v2/admin/playback-policy">;
type Rule = View["local"]["rule"];
type Scope = { user?: number; device?: string };
const base = "web.admin.playbackPolicy." as const;
const empty: Rule = { network: "", hevc: "", decoder_kbps: 0, level_kbps: 0 };
const network = ["", "automatic", "advisory", "disabled"] as const;
const hevc = ["", "reported", "override", "unlimited"] as const;
const scopeKeys = ["global", "device", "account", "upstream", "unregistered"];
function label(t: Translate, value: string) {
  if (!value) return t("web.admin.playbackPolicy.inherit");
  return scopeKeys.includes(value) || [...network, ...hevc].some((item) => item === value)
    ? t((base + value) as MessageKey)
    : value;
}
function Summary({ policy, features }: { policy: View["effective"]; features?: View }) {
  const t = useT();
  return (
    <div className="text-muted-foreground flex flex-wrap gap-x-3 gap-y-1 text-sm">
      {features?.bandwidth_available !== false && (
        <span>
          {label(t, policy.network)} <small>{label(t, policy.network_scope)}</small>
        </span>
      )}
      {features?.hevc_available !== false && (
        <span>
          {label(t, policy.hevc)} {policy.decoder_kbps || null}
          <small className="ms-1">{label(t, policy.decoder_scope)}</small>
        </span>
      )}
      {policy.level_kbps > 0 && (
        <span>
          {t("web.admin.playbackPolicy.levelRate")} {policy.level_kbps}
        </span>
      )}
      <span>
        {t("web.admin.playbackPolicy.revision")} {policy.revision}
      </span>
    </div>
  );
}

export function PlaybackPolicy(scope: Scope) {
  const t = useT();
  const [shown, setShown] = useState(false);
  const kind = scope.device ? "device" : scope.user ? "account" : "global";
  return (
    <details
      className="border-border bg-surface/30 my-3 rounded-lg border p-4"
      onToggle={(event) => setShown(event.currentTarget.open)}
    >
      <summary className="cursor-pointer text-sm font-semibold">
        {t("web.admin.playbackPolicy.title")}
        <span className="text-muted-foreground ms-2">{label(t, kind)}</span>
      </summary>
      {shown && <PolicyPanel {...scope} />}
    </details>
  );
}

function PolicyPanel({ user, device }: Scope) {
  const t = useT();
  const client = useQueryClient();
  const authority = captureProfileRequestContext();
  const key = ["admin", "playback-policy", adminAuthorityScope(authority), user, device];
  const query = { user_id: user ? String(user) : undefined, device_id: device };
  const read = useQuery({
    queryKey: key,
    enabled: !!authority,
    retry: false,
    queryFn: async () => {
      const profileContext = authority ?? captureAdminAuthority();
      requireAdminAuthority(profileContext);
      const response = await v2("GET /api/v2/admin/playback-policy", { profileContext, query });
      requireAdminAuthority(profileContext);
      return response;
    },
  });
  const save = useMutation({
    retry: false,
    mutationFn: async (body: View["local"]) => {
      const profileContext = authority ?? captureAdminAuthority();
      requireAdminAuthority(profileContext);
      const response = await v2("PUT /api/v2/admin/playback-policy", {
        profileContext,
        query,
        body,
      });
      requireAdminAuthority(profileContext);
      return response;
    },
    onSuccess: (data) => {
      client.setQueryData(key, data);
      void client.invalidateQueries({ queryKey: key.slice(0, 3) });
    },
  });
  if (read.isError)
    return (
      <div role="alert">
        {t("web.admin.playbackPolicy.load")}
        <Button variant="outline" onClick={() => void read.refetch()}>
          {t("web.admin.playbackPolicy.reload")}
        </Button>
      </div>
    );
  if (!read.data) return null;
  const data = read.data;
  if (!data.hevc_available && !data.bandwidth_available)
    return <p>{t("web.admin.playbackPolicy.unavailable")}</p>;
  return (
    <div className="mt-4 space-y-3 text-sm">
      <p className="text-muted-foreground">
        {t("web.admin.playbackPolicy.warning")} {t("web.admin.playbackPolicy.scopeHint")}
      </p>
      {user && (
        <div>
          {t("web.admin.playbackPolicy.inherited")}
          <Summary features={data} policy={data.inherited} />
        </div>
      )}
      <div>
        {t("web.admin.playbackPolicy.effective")}
        <Summary features={data} policy={data.effective} />
      </div>
      <RuleEditor
        key={data.local.revision}
        initial={data.local.rule}
        hevcAvailable={data.hevc_available}
        bandwidthAvailable={data.bandwidth_available}
        device={!!device}
        registered={data.registered}
        pending={save.isPending}
        submit={(rule) => save.mutate({ revision: data.local.revision, rule })}
      />
      {save.isSuccess && <p role="status">{t("web.admin.playbackPolicy.saved")}</p>}
      {save.isError && (
        <div role="alert">
          {t("web.admin.playbackPolicy.error")}
          <Button
            variant="outline"
            onClick={() => {
              save.reset();
              void read.refetch();
            }}
          >
            {t("web.admin.playbackPolicy.reload")}
          </Button>
        </div>
      )}
    </div>
  );
}

function RuleEditor({
  initial,
  hevcAvailable,
  bandwidthAvailable,
  device,
  registered,
  pending,
  submit,
}: {
  initial: Rule;
  hevcAvailable: boolean;
  bandwidthAvailable: boolean;
  device: boolean;
  registered: boolean;
  pending: boolean;
  submit: (rule: Rule) => void;
}) {
  const t = useT();
  const [rule, setRule] = useState(initial);
  const [advanced, setAdvanced] = useState(rule.level_kbps > 0);
  const valid = (n: number) => Number.isInteger(n) && n >= 100 && n <= 1000000;
  const invalid =
    (rule.hevc === "override" && !valid(rule.decoder_kbps)) ||
    (advanced && !valid(rule.level_kbps));
  const locked = device && !registered;
  const inputClass =
    "bg-background border-input mt-1 block h-10 w-full rounded-md border px-2 text-sm";
  return (
    <div className="space-y-3">
      {locked && <p>{t("web.admin.playbackPolicy.registration")}</p>}
      <fieldset className="grid gap-3 sm:grid-cols-2" disabled={pending || locked}>
        {bandwidthAvailable && (
          <label>
            {t("web.admin.playbackPolicy.network")}
            <select
              className={inputClass}
              value={rule.network}
              onChange={(e) => setRule({ ...rule, network: e.target.value as Rule["network"] })}
            >
              {network.map((m) => (
                <option key={m} value={m}>
                  {label(t, m)}
                </option>
              ))}
            </select>
          </label>
        )}
        {hevcAvailable && (
          <label>
            {t("web.admin.playbackPolicy.hevc")}
            <select
              className={inputClass}
              value={rule.hevc}
              onChange={(e) =>
                setRule({ ...rule, hevc: e.target.value as Rule["hevc"], decoder_kbps: 0 })
              }
            >
              {hevc.map((m) => (
                <option key={m} value={m}>
                  {label(t, m)}
                </option>
              ))}
            </select>
          </label>
        )}
        {hevcAvailable && rule.hevc === "override" && (
          <label>
            {t("web.admin.playbackPolicy.decoderRate")}
            <Input
              type="number"
              min={100}
              max={1000000}
              value={rule.decoder_kbps || ""}
              onChange={(e) => setRule({ ...rule, decoder_kbps: Number(e.target.value) })}
            />
          </label>
        )}
        {hevcAvailable && device && (
          <label className="flex items-center gap-2 sm:col-span-2">
            <input
              type="checkbox"
              checked={advanced}
              onChange={(e) => {
                setAdvanced(e.target.checked);
                setRule({ ...rule, level_kbps: 0 });
              }}
            />
            {t("web.admin.playbackPolicy.level")}
          </label>
        )}
        {hevcAvailable && advanced && (
          <label>
            {t("web.admin.playbackPolicy.levelRate")}
            <Input
              type="number"
              min={100}
              max={1000000}
              value={rule.level_kbps || ""}
              onChange={(e) => setRule({ ...rule, level_kbps: Number(e.target.value) })}
            />
          </label>
        )}
      </fieldset>
      {invalid && <p role="alert">{t("web.admin.playbackPolicy.range")}</p>}
      <div className="flex flex-wrap gap-2">
        <Button type="button" disabled={pending || locked || invalid} onClick={() => submit(rule)}>
          {t("web.admin.playbackPolicy.save")}
        </Button>
        <Button type="button" variant="outline" disabled={pending} onClick={() => submit(empty)}>
          {t("web.admin.playbackPolicy.reset")}
        </Button>
      </div>
    </div>
  );
}

export function PlaybackPolicyDecision({ session }: { session: string }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const authority = captureProfileRequestContext();
  const { data: d, isError } = useQuery({
    queryKey: ["admin", "playback-decision", adminAuthorityScope(authority), session],
    enabled: open && !!authority,
    retry: false,
    refetchInterval: open ? 10000 : false,
    queryFn: async () => {
      const profileContext = authority ?? captureAdminAuthority();
      requireAdminAuthority(profileContext);
      const response = await v2("GET /api/v2/admin/playback-policy/sessions/{session_id}", {
        profileContext,
        path: { session_id: session },
      });
      requireAdminAuthority(profileContext);
      return response;
    },
  });
  const pair = (...xs: (number | string)[]) => xs.map((x) => x || "—").join(" / ");
  const facts = d
    ? {
        operation: pair(d.operation, d.failure),
        raw: pair(d.raw_estimate_kbps, d.observed_kbps, d.raw_source),
        stored: pair(d.probe_kbps, d.sample_kbps),
        learned: pair(d.learned_kbps, d.learned_until),
        budget: pair(d.effective_estimate_kbps, d.auto_budget_kbps),
        caps: pair(d.viewer_cap_kbps, d.server_cap_kbps),
        quality: d.quality,
        files: pair(d.requested_file, d.effective_file),
        source: pair(d.source_codec, d.source_kbps, d.source_level),
        decoder: pair(d.reported_decoder_kbps, d.effective_decoder_kbps),
        levelBounds: pair(d.decoder_level, d.reported_level_kbps, d.effective_level_kbps),
        hdr: pair(d.hdr10_kbps),
        evidence: d.decoder_evidence,
        route: pair(d.delivery, d.decision),
        adaptation: d.adaptation,
      }
    : {};
  return (
    <details
      onToggle={(e) => setOpen(e.currentTarget.open)}
      className="border-border m-4 rounded-md border p-3 text-sm"
    >
      <summary className="cursor-pointer font-semibold">
        {t("web.admin.playbackPolicy.title")}
      </summary>
      {(isError || (d && !d.operation)) && t("web.admin.playbackPolicy.load")}
      {d?.operation && (
        <div className="mt-3 space-y-2">
          <Summary policy={d.policy} />
          <Link
            className="underline"
            to={`/admin/playback/policies?attempt=${encodeURIComponent(session)}`}
          >
            {t("web.admin.playbackEngine.open")}
          </Link>
          {d.source_codec && (
            <strong>
              {d.video_copied
                ? t("web.admin.playbackPolicy.copy")
                : t("web.admin.playbackPolicy.encode")}
            </strong>
          )}
          {["disabled", "advisory"].includes(d.policy.network) && (
            <p>{t("web.admin.playbackPolicy.ignored")}</p>
          )}
          <p className="text-muted-foreground">{t("web.admin.playbackPolicy.unknown")}</p>
          <dl className="grid grid-cols-2 gap-2">
            {Object.entries(facts).map(
              ([k, value]) =>
                value && (
                  <div key={k} className="contents">
                    <dt className="text-muted-foreground">{t((base + k) as MessageKey)}</dt>
                    <dd className="break-words">{value}</dd>
                  </div>
                ),
            )}
          </dl>
        </div>
      )}
    </details>
  );
}
