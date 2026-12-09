import { apiRequest, uploadFile } from "./api";
import { mustLog } from "./dev-log";
import { showErrorModal } from "./error-modal";
import { EREPORT_API_TIMEOUT_MS, ownerImageUploadPath } from "./ereport";
import { openEreportConnectorModal, type EreportConnectorOpenOpts } from "./ereport-connector-modal";
import { probeEreportConnectorReady } from "./ereport-connector-ready";

const LOG_PREFIX = "[ereport-bug]";

type ShotFields = { title: string; description: string };

type ShotFlow = {
  openChoice: (opts: { onDetails?: () => void; onScreenshot?: () => void }) => void;
  editBlob: (blob: Blob, opts: { onDone?: (blob: Blob) => void; onCancel?: () => void }) => void;
  askIssueText: (opts: { onSave?: (fields: ShotFields) => Promise<void> | void }) => void;
};

declare global {
  interface Window {
    EduardoOSEreportShot?: ShotFlow;
  }
}

let shotLoader: Promise<ShotFlow> | null = null;

function loadShotFlow(): Promise<ShotFlow> {
  if (window.EduardoOSEreportShot) return Promise.resolve(window.EduardoOSEreportShot);
  if (shotLoader) return shotLoader;
  shotLoader = new Promise((resolve, reject) => {
    const script = document.createElement("script");
    script.src = "/ereport/shot-flow.js";
    script.async = true;
    script.onload = () => {
      if (window.EduardoOSEreportShot) resolve(window.EduardoOSEreportShot);
      else reject(new Error("Could not open the report dialog."));
    };
    script.onerror = () => reject(new Error("Could not open the report dialog."));
    document.head.append(script);
  });
  return shotLoader;
}

function todayDate(): string {
  return new Date().toISOString().slice(0, 10);
}

/** Visible page only: map the capture bitmap onto the current scroll viewport. */
export async function captureViewportBlob(): Promise<Blob> {
  const { domToBlob } = await import("modern-screenshot");
  const full = await domToBlob(document.documentElement, {
    scale: 1,
    backgroundColor: getComputedStyle(document.body).backgroundColor || "#121212",
    filter: (node: Node) => {
      if (!(node instanceof Element)) return true;
      return !node.closest("[data-eos-shot]");
    },
  });
  if (!full) throw new Error("Could not capture the page.");
  const bmp = await createImageBitmap(full);
  const docW = Math.max(document.documentElement.scrollWidth, 1);
  const docH = Math.max(document.documentElement.scrollHeight, 1);
  const rx = bmp.width / docW;
  const ry = bmp.height / docH;
  const sx = Math.max(0, window.scrollX * rx);
  const sy = Math.max(0, window.scrollY * ry);
  const sw = Math.max(1, Math.min(bmp.width - sx, document.documentElement.clientWidth * rx));
  const sh = Math.max(1, Math.min(bmp.height - sy, document.documentElement.clientHeight * ry));
  const canvas = document.createElement("canvas");
  canvas.width = Math.max(1, Math.round(sw));
  canvas.height = Math.max(1, Math.round(sh));
  const ctx = canvas.getContext("2d");
  if (!ctx) return full;
  ctx.drawImage(bmp, sx, sy, sw, sh, 0, 0, canvas.width, canvas.height);
  bmp.close();
  const cropped = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, "image/png"));
  return cropped || full;
}

async function saveScreenshotIssue(opts: EreportConnectorOpenOpts, blob: Blob, fields: ShotFields) {
  const orgId = (opts.orgId || "").trim();
  const reportId = (opts.reportId || "").trim();
  const ready = await probeEreportConnectorReady(
    orgId && reportId ? { orgId, reportId } : undefined,
  );
  if (!ready.ok) {
    throw Object.assign(new Error(ready.message), { requestId: ready.requestId, details: ready.reason });
  }
  const file = new File([blob], "screenshot.png", { type: "image/png" });
  const uploaded = await uploadFile<{ id?: string; url?: string; mime?: string; name?: string }>(
    ownerImageUploadPath(ready.binding.orgId, ready.binding.reportId),
    file,
  );
  if (uploaded.status !== 201 || !uploaded.data.id) {
    throw Object.assign(new Error(uploaded.data.message || "Could not upload the screenshot."), {
      requestId: uploaded.data.request_id || uploaded.requestId,
      details: uploaded.data.error || `HTTP ${uploaded.status}`,
    });
  }
  const image = {
    id: uploaded.data.id,
    url: uploaded.data.url || "",
    mime: uploaded.data.mime || "image/png",
    name: uploaded.data.name || "screenshot.png",
  };
  const created = await apiRequest<Record<string, unknown>>(
    `/ereport/orgs/${encodeURIComponent(ready.binding.orgId)}/reports/${encodeURIComponent(ready.binding.reportId)}/sections/${encodeURIComponent(ready.sectionId)}/groups/${encodeURIComponent(ready.groupId)}/items`,
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        nombre: fields.title,
        incidencia: fields.description,
        status: "reprobado",
        fechaIncidencia: todayDate(),
        imagesIncidencia: [image],
      }),
    },
    { timeoutMs: EREPORT_API_TIMEOUT_MS },
  );
  if (created.status !== 201 && created.status !== 200) {
    throw Object.assign(new Error(String(created.data.message || "Could not save issue.")), {
      requestId: String(created.data.request_id || created.requestId),
      details: String(created.data.error || `HTTP ${created.status}`),
    });
  }
  document.dispatchEvent(
    new CustomEvent("eos:ereport-report-mutated", {
      detail: { orgId: ready.binding.orgId, reportId: ready.binding.reportId },
    }),
  );
  if (mustLog) {
    console.log(LOG_PREFIX, "screenshot saved", {
      orgId: ready.binding.orgId,
      reportId: ready.binding.reportId,
      imageId: image.id,
    });
  }
}

function showSaveError(err: unknown) {
  const known = err as { message?: string; requestId?: string; details?: string };
  showErrorModal({
    message: known?.message || "Could not save issue.",
    requestId: known?.requestId,
    details: known?.details,
  });
}

async function startScreenshot(opts: EreportConnectorOpenOpts) {
  document.dispatchEvent(new CustomEvent("eos:close-trays"));
  await new Promise<void>((resolve) => {
    requestAnimationFrame(() => requestAnimationFrame(() => resolve()));
  });
  let blob: Blob;
  try {
    blob = await captureViewportBlob();
  } catch (err) {
    showSaveError(err instanceof Error ? err : new Error("Could not capture the page."));
    return;
  }
  const flow = await loadShotFlow();
  flow.editBlob(blob, {
    onDone: (edited) => {
      flow.askIssueText({
        onSave: async (fields) => {
          try {
            await saveScreenshotIssue(opts, edited, fields);
          } catch (err) {
            showSaveError(err);
            throw err instanceof Error ? err : new Error("Could not save issue.");
          }
          await openEreportConnectorModal(opts);
        },
      });
    },
  });
}

/** Header bug button: ask Details or Screenshot before the issue modal. */
export async function openEreportBugChoice(opts: EreportConnectorOpenOpts = {}) {
  let flow: ShotFlow;
  try {
    flow = await loadShotFlow();
  } catch (err) {
    showSaveError(err instanceof Error ? err : new Error("Could not open the report dialog."));
    return;
  }
  flow.openChoice({
    onDetails: () => {
      void openEreportConnectorModal(opts);
    },
    onScreenshot: () => {
      void startScreenshot(opts);
    },
  });
}
