// The notebook is private. Only counts and verified release numbers cross into
// the report. Even the app's public name and descriptions come from the person.
import { useState } from "react";
import type { LibretaItem } from "../api";
import { t, tn } from "../i18n";

function download(markdown: string) {
  const url = URL.createObjectURL(new Blob([markdown], { type: "text/markdown;charset=utf-8" }));
  const a = document.createElement("a");
  a.href = url;
  a.download = "rendimiento.md";
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export function InformeLibreta({ items }: { items: LibretaItem[] }) {
  const [release, setRelease] = useState(0);
  const [title, setTitle] = useState(t("Change report"));
  const [selected, setSelected] = useState([false, true, true, false]);
  const [built, setBuilt] = useState("");
  const [better, setBetter] = useState("");
  const verified = items.filter(it => it.status === "publicado" && Number.isSafeInteger(it.release) && it.release! > 0);
  const releases = [...new Set(verified.map(it => it.release!))].sort((a, b) => b - a);
  const shipped = release ? verified.filter(it => it.release === release) : verified;
  const integrated = release ? [] : items.filter(it => it.status === "integrado");
  const changes = [...shipped, ...integrated];
  const headings = [t("What was built"), t("What changed"), t("Data"), t("Improvements")];
  const lines = [
    built.trim(),
    [
      release ? t("Verified release #{n}.", { n: release }) : "",
      shipped.length ? tn(shipped.length, "One request shipped in a verified release.", "{n} requests shipped in verified releases.") : "",
      integrated.length ? tn(integrated.length, "One request was merged without a verified release yet.", "{n} requests were merged without a verified release yet.") : "",
    ].filter(Boolean).join(" "),
    [
      t("Requests in this report: {n}.", { n: changes.length }),
      t("Dependency updates tracked separately: {n}.", { n: changes.filter(it => it.source === "renovate").length }),
      t("Verified releases: {n}.", { n: new Set(shipped.map(it => it.release)).size }),
    ].join(" "),
    better.trim(),
  ];
  const source = release ? t("Source: app notebook, verified release #{n}.", { n: release }) : t("Source: app notebook, integrated and shipped requests.");
  const parts = lines.flatMap((line, i) => selected[i] ? ["## " + headings[i], line] : []);
  const markdown = ["# " + title.trim(), ...parts, source].join("\n\n") + "\n";
  const valid = title.trim() && parts.length > 0 && lines.every((line, i) => !selected[i] || line);
  return (
    <section className="card stack-sm libreta-informe" aria-label={t("Change report")}>
      <p className="small muted">{t("Choose public information only. Private request titles stay out. The file is made in this browser and goes nowhere until you share it.")}</p>
      <label className="field"><span>{t("Report scope")}</span>
        <select value={release} onChange={e => setRelease(Number(e.target.value))}>
          <option value={0}>{t("All integrated and shipped requests")}</option>
          {releases.map(n => <option key={n} value={n}>{t("Verified release #{n}", { n })}</option>)}
          {release > 0 && !releases.includes(release) && <option value={release} disabled>{t("Release no longer listed")}</option>}
        </select>
      </label>
      {!changes.length ? <p role="status">{t("No changes in this selection. Check the scope and Renovate filter or return once a request is integrated.")}</p> : <>
        <label className="field"><span>{t("Public report title")}</span>
          <input value={title} maxLength={160} onChange={e => setTitle(e.target.value)} />
        </label>
        <div className="row" role="group" aria-label={t("Report sections")}>
          {headings.map((heading, i) => <label key={heading} className="libreta-renovate">
            <input type="checkbox" checked={selected[i]} onChange={() => setSelected(selected.map((v, j) => i === j ? !v : v))} />
            {heading}
          </label>)}
        </div>
        {selected[0] && <label className="field"><span>{t("Describe what was built for your readers")}</span>
          <textarea rows={2} value={built} maxLength={2000} onChange={e => setBuilt(e.target.value)} />
        </label>}
        {selected[3] && <label className="field"><span>{t("Describe the improvement and how you checked it")}</span>
          <textarea rows={2} value={better} maxLength={2000} onChange={e => setBetter(e.target.value)} />
        </label>}
        <b>{t("Preview")}</b>
        <pre tabIndex={0} aria-label={t("Preview")}>{markdown}</pre>
        {!valid && <p role="status">{t("Enter a title, select at least one section and complete the selected text fields.")}</p>}
        <div><button className="primary" disabled={!valid} onClick={() => download(markdown)}>{t("Download Markdown")}</button></div>
      </>}
    </section>
  );
}
