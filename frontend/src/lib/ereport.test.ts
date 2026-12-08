import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { ereportWorkspaceIssueHref } from "./ereport-connector-modal";
import {
  isEreportOwnerPath,
  isPublicEreportInvitePath,
  prettyHubHref,
  prettyWorkspaceHref,
  readInviteParams,
  readPrettyEreportPath,
  TRACKER_SRC,
  trackerIframeSrc,
  workspaceHref,
} from "./ereport-routes";
import { bumpUiScale, handleTrackerMessage, SITE_TEXT_SCALE_STEPS, startTrackerHost, trackerConfigMessage, usesFilesystemImageRef } from "./ereport-workspace";
import { createEreportSavePump, exactReportById, reportMatchesQuery, type EreportSaveResult } from "./ereport";

const here = dirname(fileURLToPath(import.meta.url));

describe("report search", () => {
  const reports = [
    { id: "rep-alpha", tema: "Model QA", orgName: "Acme", orgId: "org-1" },
    { id: "rep-beta", tema: "Site bugs", orgName: "Acme", orgId: "org-1" },
  ];

  it("filters by name without matching the report id", () => {
    expect(reportMatchesQuery("model", reports[0], "name")).toBe(true);
    expect(reportMatchesQuery("rep-alpha", reports[0], "name")).toBe(false);
    expect(reportMatchesQuery("acme", reports[1], "name")).toBe(true);
  });

  it("filters by report id and finds the exact report", () => {
    expect(reportMatchesQuery("rep-beta", reports[0], "id")).toBe(false);
    expect(reportMatchesQuery("REP-BETA", reports[1], "id")).toBe(true);
    expect(exactReportById("rep-beta", reports)?.tema).toBe("Site bugs");
    expect(exactReportById("rep-", reports)).toBeUndefined();
  });
});

describe("createEreportSavePump", () => {
  it("keeps only the newest payload and never lets an older PUT finish last", async () => {
    const started: string[] = [];
    const finished: string[] = [];
    const pump = createEreportSavePump(async (body) => {
      const tema = String(body.tema || "");
      started.push(tema);
      await new Promise((r) => setTimeout(r, tema === "old" ? 40 : 5));
      finished.push(tema);
      return { status: 200, data: { meta: { id: "r", tema, orgId: "o" } }, requestId: tema } as EreportSaveResult;
    });
    const first = pump.enqueueAndWait({ tema: "old", payload: { reportName: "old" } });
    await new Promise((r) => setTimeout(r, 5));
    const second = pump.enqueueAndWait({ tema: "new", payload: { reportName: "new" } });
    const [a, b] = await Promise.all([first, second]);
    expect(started).toEqual(["old", "new"]);
    expect(finished).toEqual(["old", "new"]);
    expect(a?.data.meta?.tema).toBe("new");
    expect(b?.data.meta?.tema).toBe("new");
  });
});

describe("eReport public invite routing", () => {
  it("treats /ereport/invite as public and hub/workspace as owner UX", () => {
    expect(isPublicEreportInvitePath("/ereport/invite")).toBe(true);
    expect(isPublicEreportInvitePath("/ereport/invite/")).toBe(true);
    expect(isPublicEreportInvitePath("/ereport/invite/abc")).toBe(true);
    expect(isPublicEreportInvitePath("/ereport")).toBe(false);
    expect(isPublicEreportInvitePath("/ereport/workspace")).toBe(false);
    expect(isEreportOwnerPath("/ereport")).toBe(true);
    expect(isEreportOwnerPath("/ereport/workspace")).toBe(true);
  });

  it("rebinds the hub after client navigation", () => {
    const hubSrc = readFileSync(join(here, "../pages/ereport/index.astro"), "utf8");
    expect(hubSrc).toContain("onBoundPageReady");
    expect(hubSrc).toContain("[data-ereport-hub]");
  });

  it("bleeds the workspace to the header with no extra main padding", () => {
    const css = readFileSync(join(here, "../styles/global.css"), "utf8");
    expect(css).toMatch(
      /html\[data-page="ereport-workspace"\] main,\s*html\[data-page="ereport-invite"\] main,\s*html\[data-page="latin-institutes"\] main,\s*html\[data-page="scrib-sheet"\] main[\s\S]*?\{\s*padding: 0;/,
    );
    expect(css).toMatch(
      /html\[data-page="homescool-workspace"\] main[\s\S]*?padding-left: var\(--homescool-dhs-width/,
    );
    expect(css).toMatch(/html\[data-page="ereport-workspace"\] \.ereport-workspace,\s*html\[data-page="ereport-invite"\] \.ereport-workspace \{\s*position: relative;\s*gap: 0;/);
    expect(css).not.toMatch(
      /html\[data-page="ereport-workspace"\] main,\s*html\[data-page="ereport-invite"\] main \{[\s\S]*?padding: var\(--main-padding\) var\(--space-padding\) 0 var\(--space-padding\);/,
    );
  });

  it("switches hub views from ?view= and offers a way back to the dashboard", () => {
    const hubSrc = readFileSync(join(here, "../pages/ereport/index.astro"), "utf8");
    expect(hubSrc).toContain('data-view="register"');
    expect(hubSrc).toContain('data-view="recent"');
    expect(hubSrc).toContain('data-view="orgs"');
    expect(hubSrc).toContain('data-view="new-report"');
    expect(hubSrc).toContain('data-view="manage"');
    expect(hubSrc).toContain('data-view="manage-reports"');
    expect(hubSrc).toContain("data-register-form");
    expect(hubSrc).toContain("data-recent-list");
    expect(hubSrc).toContain("data-manage-reports-list");
    expect(hubSrc).toContain("data-assign-dialog");
    expect(hubSrc).toContain("patchReportSiteConnector");
    expect(hubSrc).toContain("data-hub-back");
    expect(hubSrc).toContain('searchParams.delete("view")');
    expect(hubSrc).toContain('data-hub-view="manage-reports"');
    expect(hubSrc).toContain("deleteOrgReport");
    expect(hubSrc).toContain("deleteReportOrg");
  });

  it("builds the hub from 073 dashboard cards and the .btn system", () => {
    const hubSrc = readFileSync(join(here, "../pages/ereport/index.astro"), "utf8");
    expect(hubSrc).toContain("product-dash__card");
    expect(hubSrc).toContain("product-dash__card--active");
    expect(hubSrc).toContain("btn btn--primary");
    expect(hubSrc).toContain("btn btn--red");
    expect(hubSrc).toContain("data-dashboard-recent-cards");
    expect(hubSrc).toContain("ereport-hub__options");
    expect(hubSrc).toContain("eReport options");
    expect(hubSrc).not.toContain("page-title-sr");
    expect(hubSrc).not.toContain('"Signed in."');
    const layoutSrc = readFileSync(join(here, "../layouts/Layout.astro"), "utf8");
    expect(layoutSrc).toContain('class="page-title"');
    expect(layoutSrc).toContain("data-page-title");
    const css = readFileSync(join(here, "../styles/ereport-chrome.css"), "utf8");
    expect(css).toContain("--font-base: 1rem");
    expect(css).toContain("font-size: calc(0.875rem * var(--site-text-scale))");
    expect(css).toContain("--p3: 1rem");
    expect(css).toContain("--m2: 0.75rem");
    expect(css).toMatch(/\.btn--red,[\s\S]{0,80}\.btn--danger/);
    expect(css).toContain("ereport-hub__recents-grid");
    expect(css).toContain("ereport-hub__options");
    expect(css).toMatch(/@media \(max-width: 47\.999rem\)[\s\S]*\.btn \{[\s\S]*max-height: none/);
    const globalCss = readFileSync(join(here, "../styles/global.css"), "utf8");
    expect(globalCss).not.toMatch(/\.site-footer\s*\{/);
    expect(globalCss).not.toMatch(/html\[data-page\^="ereport"\] \.site-footer/);
    expect(globalCss).not.toContain('html[data-page="ereport-workspace"] .ereport-workspace > h1');
    const workspaceSrc = readFileSync(join(here, "../pages/ereport/workspace.astro"), "utf8");
    expect(workspaceSrc).not.toContain("<h1>eReport workspace</h1>");
  });

  it("does not AuthGate the invite page", () => {
    const inviteSrc = readFileSync(join(here, "../pages/ereport/invite.astro"), "utf8");
    expect(inviteSrc).not.toContain("requireAuth");
    expect(inviteSrc).toContain("isPublicEreportInvitePath");
  });

  it("reads invite id and secret from query without using email as a path key", () => {
    expect(readInviteParams("?invite=abc&t=secret", "/ereport/invite")).toEqual({
      inviteId: "abc",
      secret: "secret",
    });
    expect(workspaceHref("org-1", "rep-1", "a_at_b.com")).toBe(
      "/ereport/workspace?org=org-1&report=rep-1&user=a_at_b.com",
    );
    expect(workspaceHref("org-1", "rep-1", "a_at_b.com", { itemId: "issue-9" })).toBe(
      "/ereport/workspace?org=org-1&report=rep-1&user=a_at_b.com&item=issue-9",
    );
    expect(
      ereportWorkspaceIssueHref({
        orgId: "org-1",
        reportId: "rep-1",
        itemId: "issue-9",
        ownerSafe: "a_at_b.com",
        baseUrl: "https://eduardoos.com",
      }),
    ).toBe("https://eduardoos.com/ereport/workspace?org=org-1&report=rep-1&user=a_at_b.com&item=issue-9");
  });
});

describe("tracker host bridge", () => {
  it("accepts same-origin cloud-save and rejects other origins", () => {
    const saved: Record<string, unknown>[] = [];
    const ok = handleTrackerMessage(
      { origin: "https://eduardoos.com", data: { source: "ereport-tracker", type: "cloud-save", payload: { reportName: "A" } } } as MessageEvent,
      "https://eduardoos.com",
      { onCloudSave: (payload) => saved.push(payload), onError: () => undefined },
    );
    const blocked = handleTrackerMessage(
      { origin: "https://evil.example", data: { source: "ereport-tracker", type: "cloud-save", payload: { reportName: "Nope" } } } as MessageEvent,
      "https://eduardoos.com",
      { onCloudSave: (payload) => saved.push(payload), onError: () => undefined },
    );
    expect(ok).toBe(true);
    expect(blocked).toBe(false);
    expect(saved).toEqual([{ reportName: "A" }]);
  });

  it("configures filesystem image uploads instead of new base64 writes", () => {
    expect(trackerConfigMessage("/api/ereport/orgs/o/reports/r/images", "csrf")).toEqual({
      target: "ereport-tracker",
      type: "config",
      uploadUrl: "/api/ereport/orgs/o/reports/r/images",
      csrf: "csrf",
      canDelete: true,
      readOnly: false,
      activeSessionId: "",
      highlightSessionId: "",
      canLock: false,
      reportLocked: false,
    });
    expect(trackerConfigMessage("/api/x", "c", { canDelete: false, readOnly: true, activeSessionId: "s1", canLock: true, reportLocked: true })).toEqual({
      target: "ereport-tracker",
      type: "config",
      uploadUrl: "/api/x",
      csrf: "c",
      canDelete: false,
      readOnly: true,
      activeSessionId: "s1",
      highlightSessionId: "",
      canLock: true,
      reportLocked: true,
    });
    expect(usesFilesystemImageRef({ id: "img-1", url: "/api/ereport/orgs/o/reports/r/images/img-1" })).toBe(true);
    expect(usesFilesystemImageRef({ dataUrl: "data:image/png;base64,aaa" })).toBe(false);
  });

  it("queues host commands until the tracker iframe boots", () => {
    const posted: unknown[] = [];
    const iframe = document.createElement("iframe");
    document.body.append(iframe);
    const win = iframe.contentWindow;
    if (!win) {
      document.body.replaceChildren();
      throw new Error("expected iframe contentWindow");
    }
    win.postMessage = ((msg: unknown) => {
      posted.push(msg);
    }) as typeof win.postMessage;
    const host = startTrackerHost(iframe, {
      origin: "https://eduardoos.com",
      uploadUrl: "/api/ereport/orgs/o/reports/r/images",
      csrf: "csrf",
      payload: null,
      handlers: { onCloudSave: () => undefined, onError: () => undefined },
    });
    host.post({ target: "ereport-tracker", type: "command", command: "tutorial" });
    expect(posted).toEqual([]);
    window.dispatchEvent(
      new MessageEvent("message", {
        origin: "https://eduardoos.com",
        source: win,
        data: { source: "ereport-tracker", type: "booted" },
      }),
    );
    expect(posted.some((msg) => (msg as { command?: string }).command === "tutorial")).toBe(true);
    host.destroy();
    document.body.replaceChildren();
  });

  it("collect resolves from same-iframe state and ignores foreign sources", async () => {
    const iframe = document.createElement("iframe");
    document.body.append(iframe);
    const win = iframe.contentWindow;
    if (!win) {
      document.body.replaceChildren();
      throw new Error("expected iframe contentWindow");
    }
    win.postMessage = (() => undefined) as typeof win.postMessage;
    const host = startTrackerHost(iframe, {
      origin: "https://eduardoos.com",
      uploadUrl: "/api/ereport/orgs/o/reports/r/images",
      csrf: "csrf",
      payload: null,
      handlers: { onCloudSave: () => undefined, onError: () => undefined },
    });
    window.dispatchEvent(
      new MessageEvent("message", {
        origin: "https://eduardoos.com",
        source: win,
        data: { source: "ereport-tracker", type: "booted" },
      }),
    );
    const pending = host.collect(500);
    window.dispatchEvent(
      new MessageEvent("message", {
        origin: "https://eduardoos.com",
        source: window,
        data: { source: "ereport-tracker", type: "state", payload: { reportName: "foreign" } },
      }),
    );
    window.dispatchEvent(
      new MessageEvent("message", {
        origin: "https://eduardoos.com",
        source: win,
        data: { source: "ereport-tracker", type: "state", payload: { reportName: "Mine" } },
      }),
    );
    await expect(pending).resolves.toEqual({ reportName: "Mine" });
    host.destroy();
    await expect(host.collect(50)).rejects.toThrow(/destroyed/i);
    document.body.replaceChildren();
  });
});

describe("eReport workspace chrome", () => {
  it("orders HDS as Sidebar -> Tablero -> Abrir -> Save -> Download -> History -> Compartir -> IDs and drops clear-all", () => {
    const workspaceSrc = readFileSync(join(here, "../pages/ereport/workspace.astro"), "utf8");
    expect(workspaceSrc).not.toContain("clear-all");
    expect(workspaceSrc).not.toContain("Limpiar todo");
    expect(workspaceSrc).not.toContain("data-site-scale");
    expect(workspaceSrc).not.toContain("ereport-hds-cloud-save");
    expect(workspaceSrc).not.toContain('data-modal="hub"');
    expect(workspaceSrc).toContain("Volver al Tablero");
    expect(workspaceSrc).toContain('href="/ereport"');
    expect(workspaceSrc).toContain('data-open-modal="open"');
    expect(workspaceSrc).toContain('data-open-source="device"');
    expect(workspaceSrc).toContain('data-open-source="cloud"');
    expect(workspaceSrc).toContain("data-workspace-save");
    expect(workspaceSrc).toContain('data-tracker-cmd="save-export"');
    expect(workspaceSrc).toContain('data-open-modal="history"');
    expect(workspaceSrc).toContain('data-open-modal="share"');
    expect(workspaceSrc).toContain('data-open-modal="ids"');
    expect(workspaceSrc).toContain('data-tracker-cmd="toggle-sidebar"');
    const sidebar = workspaceSrc.indexOf('data-tracker-cmd="toggle-sidebar"');
    const tablero = workspaceSrc.indexOf("Volver al Tablero");
    const abrir = workspaceSrc.indexOf('data-open-modal="open"');
    const save = workspaceSrc.indexOf("data-workspace-save");
    const descargar = workspaceSrc.indexOf('data-tracker-cmd="save-export"');
    const history = workspaceSrc.indexOf('data-open-modal="history"');
    const compartir = workspaceSrc.indexOf('data-open-modal="share"');
    const ids = workspaceSrc.indexOf('data-open-modal="ids"');
    const cargar = workspaceSrc.indexOf("data-installer-upload");
    const descargarMsi = workspaceSrc.indexOf("data-installer-download");
    expect(sidebar).toBeGreaterThan(-1);
    expect(tablero).toBeGreaterThan(sidebar);
    expect(abrir).toBeGreaterThan(tablero);
    expect(save).toBeGreaterThan(abrir);
    expect(descargar).toBeGreaterThan(save);
    expect(history).toBeGreaterThan(descargar);
    expect(compartir).toBeGreaterThan(history);
    expect(ids).toBeGreaterThan(compartir);
    expect(cargar).toBeGreaterThan(ids);
    expect(descargarMsi).toBeGreaterThan(cargar);
    expect(workspaceSrc).toContain('viewerRole !== "admin"');
    const inviteSrc = readFileSync(join(here, "../pages/ereport/invite.astro"), "utf8");
    expect(inviteSrc).toContain("data-installer-download");
    expect(inviteSrc).not.toContain("data-installer-upload");
    const css = readFileSync(join(here, "../styles/ereport-chrome.css"), "utf8");
    expect(css).toContain("--br: 0.215rem");
    expect(css).toContain("--bmh: 2.25rem");
    expect(css).toContain("--bmw: 2.25rem");
    expect(css).toContain("#f2f3f6");
    expect(css).toContain("Kumbh Sans");
  });

  it("autosaves local vs cloud and listens for global menu font/theme on window", () => {
    const workspaceSrc = readFileSync(join(here, "../pages/ereport/workspace.astro"), "utf8");
    expect(workspaceSrc).toContain('saveTarget: "cloud" | "local"');
    expect(workspaceSrc).toContain("openLocalEreportFile");
    expect(workspaceSrc).toContain("saveLocalEreportFile");
    expect(workspaceSrc).toContain("persistLocal");
    expect(workspaceSrc).toContain("persistCloud");
    expect(workspaceSrc).toContain('onWin("ereport-ui-scale"');
    expect(workspaceSrc).toContain('onWin("ereport-theme"');
    expect(workspaceSrc).toContain("data-ids-org");
    expect(workspaceSrc).toContain("data-ids-branch");
    expect(workspaceSrc).toContain("EDUARDOOS_BRANCH_ID");
    expect(workspaceSrc).toContain('branchUserId.trim() || "main"');
    expect(workspaceSrc).not.toContain("Abre una rama para ver su ID");
    expect(workspaceSrc).toContain("fillIdsFields");
    expect(workspaceSrc).toContain("createReportInvite(");
    expect(workspaceSrc).toContain('name="hours"');
    expect(workspaceSrc).toContain('name="message"');
    expect(workspaceSrc).toContain('name="emails"');
    expect(workspaceSrc).toContain("data-share-copy");
  });

  it("wires invite HDS with sidebar/save/download and claims editable sessions", () => {
    const inviteSrc = readFileSync(join(here, "../pages/ereport/invite.astro"), "utf8");
    expect(inviteSrc).not.toContain("clear-all");
    expect(inviteSrc).not.toContain("data-site-scale");
    expect(inviteSrc).not.toContain('data-tracker-cmd="upload"');
    expect(inviteSrc).toContain("canDelete");
    expect(inviteSrc).toContain("const canDelete = opts.canEdit");
    expect(inviteSrc).toContain('data-tracker-cmd="save-export"');
    expect(inviteSrc).toContain('data-tracker-cmd="toggle-sidebar"');
    expect(inviteSrc).toContain("data-invite-save");
    expect(inviteSrc).toContain("claimInviteSession");
    expect(inviteSrc).toContain("inviteImageUploadPath");
    expect(inviteSrc).toContain("data-invite-editor-banner");
    expect(inviteSrc).toContain("createEreportSavePump");
    expect(inviteSrc).toContain("persistInvite");
    expect(inviteSrc).toContain("Background autosave: banner only");
    expect(inviteSrc).toContain("invite_session_expired");
    expect(inviteSrc).toContain('window.addEventListener("ereport-ui-scale"');
    expect(inviteSrc).toContain('window.addEventListener("ereport-theme"');
  });

  it("wires hub HDS view switches", () => {
    const hubSrc = readFileSync(join(here, "../pages/ereport/index.astro"), "utf8");
    for (const view of ["dashboard", "orgs", "register", "new-report", "recent", "manage"]) {
      expect(hubSrc).toContain(`data-hub-view="${view}"`);
    }
    expect(hubSrc).toContain("setView(");
  });

  it("reads pretty hub and workspace URLs without shadowing real routes", () => {
    expect(prettyHubHref("a_at_b.com")).toBe("/ereport/a_at_b.com");
    expect(prettyHubHref("")).toBe("/ereport");
    expect(prettyWorkspaceHref("a_at_b.com", "rep-1")).toBe("/ereport/a_at_b.com/rep-1");
    expect(readPrettyEreportPath("/ereport/a_at_b.com")).toEqual({ ownerSafe: "a_at_b.com", reportId: "" });
    expect(readPrettyEreportPath("/ereport/a_at_b.com/rep-1")).toEqual({ ownerSafe: "a_at_b.com", reportId: "rep-1" });
    for (const reserved of ["/ereport", "/ereport/workspace", "/ereport/invite", "/ereport/invite/abc", "/ereport/tracker.html"]) {
      expect(readPrettyEreportPath(reserved)).toEqual({ ownerSafe: "", reportId: "" });
    }
    expect(isEreportOwnerPath("/ereport/a_at_b.com")).toBe(true);
    expect(isPublicEreportInvitePath("/ereport/invite/abc")).toBe(true);
  });

  it("serves the pretty URLs from nginx without swallowing the tracker or invite", () => {
    const conf = readFileSync(join(here, "../../../docs/nginx/eduardoos.com.conf"), "utf8");
    expect(conf).toContain("location = /ereport/tracker.html");
    expect(conf).toContain('location ~ "^/ereport/invite/[^/]+$"');
    expect(conf).toContain('location ~ "^/ereport/(?!workspace$|invite$|tracker\\.html$)[^/]+$"');
    expect(conf).toContain('location ~ "^/ereport/(?!workspace/|invite/)[^/]+/[^/]+$"');
    // Exact and invite locations must be declared before the catch-all pretty regexes.
    expect(conf.indexOf("location = /ereport/tracker.html")).toBeLessThan(conf.indexOf('location ~ "^/ereport/(?!workspace$'));
    expect(conf.indexOf('location ~ "^/ereport/invite/[^/]+$"')).toBeLessThan(
      conf.indexOf('location ~ "^/ereport/(?!workspace/|invite/)'),
    );
    expect(conf).not.toContain("location /media/");
  });

  it("saves a personal branch without writing main", () => {
    const src = readFileSync(join(here, "../pages/ereport/workspace.astro"), "utf8");
    expect(src).toContain("saveReportBranch");
    expect(src).toContain("if (branchUserId) return persistBranch");
    expect(src).toContain('data-open-modal="branches"');
    expect(src).toContain("if (saveTarget !== \"cloud\" || disposed || branchUserId) return");
  });

  it("merges the owner branch into main from the branches modal", () => {
    const src = readFileSync(join(here, "../pages/ereport/workspace.astro"), "utf8");
    const client = readFileSync(join(here, "ereport.ts"), "utf8");
    expect(src).toContain("data-branch-merge data-owner-only");
    expect(src).toContain("mergeReportBranch");
    expect(src).toContain('node.hidden = isShared');
    expect(client).toContain("/branches/merge");
    expect(client).not.toContain("/shared/orgs/${orgId}/reports/${reportId}/branches/merge");
  });

  it("cache-busts the tracker canvas from one shared constant", () => {
    expect(TRACKER_SRC).toMatch(/^\/ereport-tracker\.html\?v=\w+$/);
    expect(trackerIframeSrc()).toMatch(/^\/ereport-tracker\.html\?v=\w+&_=\d+$/);
    for (const page of ["workspace", "invite"]) {
      const src = readFileSync(join(here, `../pages/ereport/${page}.astro`), "utf8");
      expect(src).toContain("iframe.src = trackerIframeSrc()");
      expect(src).not.toContain('iframe.src = "/ereport-tracker.html"');
      expect(src).toContain("onNeedConfig");
      expect(src).toContain("trackerConfigMessage");
      expect(src).toContain("pushConfig()");
      expect(src).toContain("getCsrf(true)");
    }
  });

  it("routes need-config from the tracker to the host handler", () => {
    let needed = 0;
    const ok = handleTrackerMessage(
      {
        origin: "https://eduardoos.com",
        data: { source: "ereport-tracker", type: "need-config" },
      } as MessageEvent,
      "https://eduardoos.com",
      {
        onCloudSave: () => undefined,
        onError: () => undefined,
        onNeedConfig: () => {
          needed += 1;
        },
      },
    );
    expect(ok).toBe(true);
    expect(needed).toBe(1);
  });

  it("tears down workspace bind keys on navigation", () => {
    const workspaceSrc = readFileSync(join(here, "../pages/ereport/workspace.astro"), "utf8");
    expect(workspaceSrc).toContain("delete root.dataset.boundKey");
    expect(workspaceSrc).toContain("astro:before-swap");
    expect(workspaceSrc).toContain("host?.destroy()");
    expect(workspaceSrc).toContain("clearLocalEreportFile");
  });

  it("keeps tracker theme under the site toggle and shows date icons in dark mode", () => {
    const css = readFileSync(join(here, "../styles/ereport-chrome.css"), "utf8");
    expect(css).toMatch(/html\[data-page\^="ereport"\] \{[\s\S]*color-scheme:\s*dark/);
    expect(css).toMatch(/html\[data-page\^="ereport"\]\[data-theme="light"\] \{[\s\S]*color-scheme:\s*light/);
    const tracker = readFileSync(join(here, "../../public/ereport-tracker.html"), "utf8");
    expect(tracker).toContain("color-scheme: dark");
    expect(tracker).toContain("adoptHostTheme");
    expect(tracker).toContain("::-webkit-calendar-picker-indicator");
    expect(tracker).toContain("filter: invert(1)");
    const host = readFileSync(join(here, "./ereport-workspace.ts"), "utf8");
    expect(host).toMatch(
      /onBooted:\s*\(\)\s*=>\s*\{[\s\S]*?type:\s*"theme"[\s\S]*?trackerLoadMessage/,
    );
    expect(host).toContain("opts.handlers.onNeedConfig?.()");
    expect(host).toContain("onLoaded:");
    const inviteSrc = readFileSync(join(here, "../pages/ereport/invite.astro"), "utf8");
    expect(inviteSrc).toContain("ereport-theme");
    expect(inviteSrc).toContain("siteIsDark");
  });

  it("steps site text scale on 073 bounds without touching tracker hex", () => {
    document.documentElement.dataset.page = "ereport-workspace";
    document.documentElement.style.setProperty("--site-text-scale", "1");
    expect(bumpUiScale(1)).toBe(1.05);
    expect(bumpUiScale(-20)).toBe(SITE_TEXT_SCALE_STEPS[0]);
    document.documentElement.removeAttribute("data-page");
    document.documentElement.style.removeProperty("--site-text-scale");
    localStorage.removeItem("site-text-scale");
  });
});
