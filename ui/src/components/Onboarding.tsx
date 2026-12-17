import { useRef, useState } from "react";
import { Async } from "./Async";
import { Ltr } from "./Ltr";
import { ChannelEditor } from "./settings/ChannelEditor";
import { DigestFields } from "./settings/DigestFields";
import { ProjectsEditor } from "./settings/ProjectsEditor";
import { Seg } from "./settings/LanguageSection";
import { TestChannel } from "./settings/TestChannel";
import { WriteNotice } from "./settings/WriteNotice";
import { Link } from "../lib/router";
import { dataOf } from "../lib/feed";
import { useApps, useOverview, useSettingsView, useStatus } from "../lib/hooks";
import { count } from "../lib/format";
import { CHANNEL_TYPES, emptyChannel, needsOnboarding, type ChannelForm } from "../lib/settings";
import { buildLanguage, buildNotify, buildProjects, markOnboarded, notifyDraft } from "../lib/settingsBuild";
import { saveSettings } from "../lib/write";
import { useWrite } from "../lib/useWrite";
import { t, type Key, type Lang } from "../i18n";
import type { ProjectSettings, SettingsView } from "../lib/types";

const STEPS = ["language", "found", "projects", "channel", "weekly"] as const;
type Step = (typeof STEPS)[number];

function Found() {
  const status = useStatus();
  const overview = useOverview();
  const apps = useApps();
  const s = dataOf(status);
  const o = dataOf(overview);
  const list = dataOf(apps) ?? [];
  const sites = list.filter((a) => a.kind === "site").length;
  const programs = list.filter((a) => a.kind !== "site" && !a.system).length;
  return (
    <Async state={status} skeletonHeight={100}>
      {() => (
        <ul className="found-list">
          {s?.hostname && (
            <li>
              {t("onb.found.host")}: <Ltr>{s.hostname}</Ltr>
            </li>
          )}
          {s?.os_name && (
            <li>
              {t("onb.found.os")}: <Ltr>{s.os_name}</Ltr>
            </li>
          )}
          {s && (
            <li>
              {t("onb.found.version")}: <Ltr>{s.version}</Ltr>
            </li>
          )}
          <li>{t("onb.found.apps", { n: count(programs) })}</li>
          <li>{t("onb.found.sites", { n: count(sites) })}</li>
          {o && o.app_counts.broken > 0 && <li>{t("onb.found.broken", { n: count(o.app_counts.broken) })}</li>}
        </ul>
      )}
    </Async>
  );
}

function ChannelStep({ view }: { view: SettingsView }) {
  const channels = view.settings.alerts.channels ?? [];
  const [form, setForm] = useState<ChannelForm | null>(null);
  const [saved, setSaved] = useState<string | null>(null);
  if (saved) {
    return (
      <div className="stack-v">
        <p className="set-help">{t("onb.channel.saved")}</p>
        <div className="btn-row">
          <TestChannel id={saved} />
        </div>
      </div>
    );
  }
  if (form) {
    return (
      <ChannelEditor
        key={form.type}
        view={view}
        initial={form}
        onClose={() => setForm(null)}
        onSaved={setSaved}
      />
    );
  }
  return (
    <div className="stack-v">
      <p className="set-help">{channels.length > 0 ? t("onb.channel.have", { n: count(channels.length) }) : t("onb.channel.help")}</p>
      <div className="type-pick" role="group" aria-label={t("channel.add")}>
        {CHANNEL_TYPES.map((ty) => (
          <button
            key={ty}
            type="button"
            className="btn btn-ghost edge-light btn-sm"
            onClick={() =>
              setForm(
                emptyChannel(
                  ty,
                  channels.map((c) => c.id),
                ),
              )
            }
          >
            {t(`channel.type.${ty}` as Key)}
          </button>
        ))}
      </div>
    </div>
  );
}

function Panel({ view }: { view: SettingsView }) {
  const latest = view.settings;
  const apps = useApps();
  const [step, setStep] = useState<Step>("language");
  const [lang, setLang] = useState<Lang>(latest.language);
  const [projects, setProjects] = useState<ProjectSettings[]>(() => (latest.projects ?? []).map((p) => ({ name: p.name, apps: p.apps ?? [] })));
  const [digest, setDigest] = useState(() => {
    const d = notifyDraft(latest);
    return { digestEnabled: true, weekday: d.weekday, hour: d.hour };
  });
  const [finished, setFinished] = useState(false);
  const [closed, setClosed] = useState(false);
  const [open, setOpen] = useState(false);
  const w = useWrite();
  const n = STEPS.indexOf(step);
  const last = n === STEPS.length - 1;
  const next = () => setStep(STEPS[n + 1] ?? step);

  const finish = async (settings = latest) => {
    const r = await w.run(saveSettings(markOnboarded(settings), view.revision));
    if (r.kind === "ok") setFinished(true);
  };

  const advance = async () => {
    if (step === "language") {
      if (lang !== latest.language) {
        const r = await w.run(saveSettings(buildLanguage(latest, lang), view.revision));
        if (r.kind !== "ok") return;
      }
      return next();
    }
    if (step === "projects") {
      const named = projects.filter((p) => p.name.trim() !== "");
      if (named.length > 0) {
        const b = buildProjects(latest, named);
        if (!b.ok) return w.reject(t(b.error));
        const r = await w.run(saveSettings(b.settings, view.revision));
        if (r.kind !== "ok") return;
      }
      return next();
    }
    if (last) {
      const b = buildNotify(latest, { ...notifyDraft(latest), ...digest });
      if (!b.ok) return w.reject(t(b.error));
      return finish(b.settings);
    }
    next();
  };

  if (closed) return null;
  if (finished) {
    return (
      <section className="onboard surface-card" aria-labelledby="onb-done">
        <h2 id="onb-done">{t("onb.done")}</h2>
        <p className="set-help">{t("onb.doneHelp")}</p>
        <div className="btn-row">
          <Link to="/settings" className="btn btn-ghost edge-light">
            {t("onb.openSettings")}
          </Link>
          <button type="button" className="btn btn-ghost edge-light" onClick={() => setClosed(true)}>
            {t("common.close")}
          </button>
        </div>
      </section>
    );
  }

  if (!open) {
    return (
      <section className="onboard-banner surface-card" aria-labelledby="onb-b">
        <div className="onboard-banner-text">
          <h2 id="onb-b">{n === 0 ? t("onb.banner") : t("onb.bannerStep", { n: n + 1, total: STEPS.length })}</h2>
          <p className="set-help">{t("onb.bannerHelp")}</p>
        </div>
        <div className="btn-row">
          <button type="button" className="btn btn-primary" onClick={() => setOpen(true)}>
            {n === 0 ? t("onb.start") : t("onb.resume")}
          </button>
          <button type="button" className="btn btn-ghost edge-light" onClick={() => setClosed(true)}>
            {t("onb.later")}
          </button>
          <button type="button" className="btn btn-ghost edge-light" disabled={w.busy} onClick={() => void finish()}>
            {t("onb.skip")}
          </button>
        </div>
        <WriteNotice fail={w.fail} />
      </section>
    );
  }

  return (
    <section className="onboard surface-card" aria-labelledby="onb-h">
      <div className="onboard-head">
        <h2 id="onb-h">{t("onb.title")}</h2>
        <div className="btn-row">
          <button type="button" className="btn btn-ghost edge-light btn-sm" onClick={() => setOpen(false)}>
            {t("onb.later")}
          </button>
          <button type="button" className="btn btn-ghost edge-light btn-sm" disabled={w.busy} onClick={() => void finish()}>
            {t("onb.skip")}
          </button>
        </div>
      </div>
      <p className="set-help">{t("onb.bannerHelp")}</p>
      <ol className="onboard-steps" aria-label={t("onb.steps")}>
        {STEPS.map((s, i) => (
          <li key={s} aria-current={s === step ? "step" : undefined}>
            {i + 1}. {t(`onb.step.${s}` as Key)}
          </li>
        ))}
      </ol>
      <div className="stack-v">
        <h3 className="set-sub">{t(`onb.step.${step}` as Key)}</h3>
        {step === "language" && (
          <>
            <p className="set-help">{t("onb.language.help")}</p>
            <Seg value={lang} onChange={setLang} label={t("settings.reportLanguage")} />
          </>
        )}
        {step === "found" && (
          <>
            <p className="set-help">{t("onb.found.help")}</p>
            <Found />
          </>
        )}
        {step === "projects" && (
          <>
            <p className="set-help">{t("onb.projects.help")}</p>
            <Async state={apps} skeletonHeight={80}>
              {(a) => <ProjectsEditor value={projects} apps={a} onChange={setProjects} />}
            </Async>
          </>
        )}
        {step === "channel" && <ChannelStep view={view} />}
        {step === "weekly" && (
          <>
            <p className="set-help">{t("onb.weekly.help")}</p>
            <DigestFields value={digest} onChange={(p) => setDigest({ ...digest, ...p })} />
          </>
        )}
      </div>
      <div className="btn-row">
        <button type="button" className="btn btn-primary" disabled={w.busy} onClick={() => void advance()}>
          {w.busy ? t("common.saving") : last ? t("onb.finish") : step === "found" ? t("onb.confirm") : t("onb.next")}
        </button>
        {n > 0 && (
          <button type="button" className="btn btn-ghost edge-light" disabled={w.busy} onClick={() => setStep(STEPS[n - 1] ?? step)}>
            {t("onb.back")}
          </button>
        )}
      </div>
      <WriteNotice fail={w.fail} />
    </section>
  );
}

export function Onboarding() {
  const view = dataOf(useSettingsView());
  const shown = useRef(false);
  if (needsOnboarding(view)) shown.current = true;
  if (!view || !shown.current) return null;
  return <Panel view={view} />;
}
