import { apiSend } from "./api";
import { DEFAULT_CURRICULUM_STUDENT_KEY } from "./eoschool-curriculum-api";
import { mustLog } from "./dev-log";
import { showErrorModal } from "./error-modal";

/** US Letter landscape. Mirrors backend/pkg/pdf/homework_sheet.go. */
export const HOMEWORK_PAGE_W = 279.4;
export const HOMEWORK_PAGE_H = 215.9;
export const HOMEWORK_MARGIN = 10;
export const HOMEWORK_GUTTER = 20;

const INK_WIDTH = 0.45;
const ERASER_RADIUS = 2.5;

export type HomeworkColumn = { x: number; y: number; w: number; h: number };
export type HomeworkPoint = { x: number; y: number };
export type HomeworkPath = { d: string; width: number; points: HomeworkPoint[] };

export const HOMEWORK_LAYER_IDS = ["original", "translation1", "translation2"] as const;
export type HomeworkLayerId = (typeof HOMEWORK_LAYER_IDS)[number];
export type HomeworkLayers = Record<HomeworkLayerId, HomeworkPath[]>;

export function emptyHomeworkLayers(): HomeworkLayers {
  return { original: [], translation1: [], translation2: [] };
}

export type HomeworkPayload = {
  planDay: number;
  section: string;
  pageWidthMm: number;
  pageHeightMm: number;
  marginMm: number;
  gutterMm: number;
  columns: HomeworkColumn[];
  sheets: { index: number; backgroundSvg: string }[];
  inks: { index: number; svg: string }[];
  locked?: boolean;
  canLock?: boolean;
};

export function homeworkColumns(): HomeworkColumn[] {
  const colW = (HOMEWORK_PAGE_W - 2 * HOMEWORK_MARGIN - HOMEWORK_GUTTER) / 2;
  const h = HOMEWORK_PAGE_H - 2 * HOMEWORK_MARGIN;
  return [
    { x: HOMEWORK_MARGIN, y: HOMEWORK_MARGIN, w: colW, h },
    { x: HOMEWORK_MARGIN + colW + HOMEWORK_GUTTER, y: HOMEWORK_MARGIN, w: colW, h },
  ];
}

export function homeworkInkAllowed(x: number, y: number, columns = homeworkColumns()): boolean {
  return columns.some((col) => x >= col.x && x <= col.x + col.w && y >= col.y && y <= col.y + col.h);
}

/** Split a stroke so a drag across the center gap does not draw through it. */
export function clipStroke(points: HomeworkPoint[], columns = homeworkColumns()): HomeworkPoint[][] {
  const runs: HomeworkPoint[][] = [];
  let cur: HomeworkPoint[] = [];
  for (const point of points) {
    if (homeworkInkAllowed(point.x, point.y, columns)) {
      cur.push(point);
      continue;
    }
    if (cur.length) {
      runs.push(cur);
      cur = [];
    }
  }
  if (cur.length) runs.push(cur);
  return runs.filter((run) => run.length >= 2);
}

export function pathFromPoints(points: HomeworkPoint[]): string {
  return points
    .map((point, index) => `${index === 0 ? "M" : "L"} ${point.x.toFixed(2)} ${point.y.toFixed(2)}`)
    .join(" ");
}

export function inkSvgFromLayers(layers: HomeworkLayers): string {
  const groups = HOMEWORK_LAYER_IDS.map((id) => {
    const body = layers[id]
      .map(
        (path) =>
          `<path d="${path.d}" fill="none" stroke="#111111" stroke-width="${path.width}" stroke-linecap="round" stroke-linejoin="round"/>`,
      )
      .join("");
    return `<g data-layer="${id}">${body}</g>`;
  }).join("");
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${HOMEWORK_PAGE_W} ${HOMEWORK_PAGE_H}">${groups}</svg>`;
}

export function inkSvg(paths: HomeworkPath[]): string {
  const layers = emptyHomeworkLayers();
  layers.original = paths;
  return inkSvgFromLayers(layers);
}

export function layersFromInk(svg: string): HomeworkLayers {
  const layers = emptyHomeworkLayers();
  if (!svg.includes("data-layer=")) {
    layers.original = pathsFromInk(svg);
    return layers;
  }
  const re = /<g\b[^>]*\bdata-layer="(original|translation1|translation2)"[^>]*>([\s\S]*?)<\/g>/gi;
  let match: RegExpExecArray | null;
  while ((match = re.exec(svg))) {
    const id = match[1] as HomeworkLayerId;
    layers[id] = pathsFromInk(`<svg>${match[2] ?? ""}</svg>`);
  }
  return layers;
}

export function pathsFromInk(svg: string): HomeworkPath[] {
  const out: HomeworkPath[] = [];
  const re = /<path\b([^>]*)\/?>/gi;
  let match: RegExpExecArray | null;
  while ((match = re.exec(svg))) {
    const attrs = match[1] ?? "";
    const d = /(?:\sd|^d)="([^"]+)"/.exec(` ${attrs}`)?.[1] ?? "";
    if (!/^[ML0-9\s.,-]+$/.test(d)) continue;
    const width = Number(/(?:\sstroke-width|^stroke-width)="([^"]+)"/.exec(` ${attrs}`)?.[1] ?? INK_WIDTH);
    const points = pointsFromPath(d);
    if (points.length < 2) continue;
    out.push({ d, width: Number.isFinite(width) ? width : INK_WIDTH, points });
  }
  return out;
}

function pointsFromPath(d: string): HomeworkPoint[] {
  const points: HomeworkPoint[] = [];
  const re = /[ML]\s*(-?\d+(?:\.\d+)?)\s+(-?\d+(?:\.\d+)?)/g;
  let match: RegExpExecArray | null;
  while ((match = re.exec(d))) {
    points.push({ x: Number(match[1]), y: Number(match[2]) });
  }
  return points;
}

function studentKey(): string {
  const root = document.querySelector<HTMLElement>("[data-curriculum-progress]");
  return root?.dataset.curriculumStudentKey || DEFAULT_CURRICULUM_STUDENT_KEY;
}

let loadSeq = 0;

export function showCurriculumHomework(modal: HTMLElement, card: HTMLElement, sectionId: string): void {
  const row = modal.querySelector<HTMLElement>("[data-curriculum-homework]");
  if (!row) return;
  const planDay = Number.parseInt(card.dataset.planDay || "0", 10);
  const seq = ++loadSeq;
  row.hidden = true;
  clearStage(row);
  if (!Number.isFinite(planDay) || planDay < 1) return;
  void loadHomework(modal, row, planDay, sectionId, seq);
}

function clearStage(row: HTMLElement): void {
  const tabs = row.querySelector<HTMLElement>("[data-curriculum-homework-tabs]");
  const stage = row.querySelector<HTMLElement>("[data-curriculum-homework-stage]");
  if (tabs) tabs.replaceChildren();
  if (stage) stage.replaceChildren();
}

async function loadHomework(
  modal: HTMLElement,
  row: HTMLElement,
  planDay: number,
  sectionId: string,
  seq: number,
): Promise<void> {
  const q = new URLSearchParams({
    studentKey: studentKey(),
    planDay: String(planDay),
    section: sectionId,
  });
  const { status, data, requestId } = await apiSend<HomeworkPayload>(`/eoschool/curriculum/homework?${q}`, {
    method: "GET",
  });
  if (seq !== loadSeq) return;
  if (status === 401 || status === 403) {
    if (mustLog) console.log("[curriculum-homework] hidden", { status, planDay, sectionId });
    return;
  }
  if (status < 200 || status >= 300) {
    showErrorModal({ message: data.message || "No se pudo abrir la hoja de tarea.", requestId });
    return;
  }
  if (!data.sheets?.length) {
    row.hidden = true;
    return;
  }
  row.hidden = false;
  paintHomework(modal, row, data, planDay, sectionId);
}

function paintHomework(
  modal: HTMLElement,
  row: HTMLElement,
  data: HomeworkPayload,
  planDay: number,
  sectionId: string,
): void {
  const tabs = row.querySelector<HTMLElement>("[data-curriculum-homework-tabs]");
  const stage = row.querySelector<HTMLElement>("[data-curriculum-homework-stage]");
  const tools = row.querySelector<HTMLElement>("[data-curriculum-homework-tools]");
  if (!tabs || !stage || !tools) return;
  bindTools(tools);
  tabs.replaceChildren();
  const inkBySheet = new Map(data.inks.map((ink) => [ink.index, ink.svg]));
  data.sheets.forEach((sheet, index) => {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "eoschool-homework__sheet-tab";
    button.dataset.homeworkSheetIndex = String(sheet.index);
    button.setAttribute("role", "tab");
    button.textContent = `Hoja ${sheet.index}`;
    button.addEventListener("click", () => {
      selectSheet(tabs, stage, data, sheet.index, inkBySheet.get(sheet.index) ?? "", planDay, sectionId);
    });
    if (index === 0) button.setAttribute("aria-selected", "true");
    tabs.append(button);
  });
  const first = data.sheets[0];
  if (first) selectSheet(tabs, stage, data, first.index, inkBySheet.get(first.index) ?? "", planDay, sectionId);
  modal.dataset.homeworkPlanDay = String(planDay);
  modal.dataset.homeworkSection = sectionId;
}

function bindTools(tools: HTMLElement): void {
  if (tools.dataset.bound === "true") return;
  tools.dataset.bound = "true";
  tools.querySelectorAll<HTMLButtonElement>("[data-homework-tool]").forEach((button) => {
    button.addEventListener("click", () => {
      const tool = button.dataset.homeworkTool === "eraser" ? "eraser" : "pen";
      tools.dataset.tool = tool;
      tools.querySelectorAll<HTMLButtonElement>("[data-homework-tool]").forEach((peer) => {
        peer.setAttribute("aria-pressed", peer === button ? "true" : "false");
      });
    });
  });
  if (!tools.dataset.tool) tools.dataset.tool = "pen";
}

function selectSheet(
  tabs: HTMLElement,
  stage: HTMLElement,
  data: HomeworkPayload,
  index: number,
  ink: string,
  planDay: number,
  sectionId: string,
): void {
  tabs.querySelectorAll<HTMLButtonElement>("[data-homework-sheet-index]").forEach((button) => {
    const on = button.dataset.homeworkSheetIndex === String(index);
    button.setAttribute("aria-selected", on ? "true" : "false");
  });
  const sheet = data.sheets.find((item) => item.index === index);
  if (!sheet) return;
  mountCanvas(stage, sheet.backgroundSvg, pathsFromInk(ink), data.columns?.length ? data.columns : homeworkColumns(), {
    planDay,
    sectionId,
    sheet: index,
  });
}

type SheetTarget = { planDay: number; sectionId: string; sheet: number };

function mountCanvas(
  stage: HTMLElement,
  background: string,
  paths: HomeworkPath[],
  columns: HomeworkColumn[],
  target: SheetTarget,
): void {
  stage.replaceChildren();
  const fit = document.createElement("div");
  fit.className = "eoschool-homework__fit";
  fit.dataset.homeworkFit = "";
  const sheet = document.createElement("div");
  sheet.className = "eoschool-homework__sheet";
  sheet.dataset.homeworkSheet = "";
  const bg = document.createElement("div");
  bg.className = "eoschool-homework__bg";
  mountBackground(bg, background);
  const ink = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  ink.setAttribute("class", "eoschool-homework__ink");
  ink.setAttribute("viewBox", `0 0 ${HOMEWORK_PAGE_W} ${HOMEWORK_PAGE_H}`);
  ink.setAttribute("width", `${HOMEWORK_PAGE_W}mm`);
  ink.setAttribute("height", `${HOMEWORK_PAGE_H}mm`);
  ink.dataset.homeworkInk = "";
  sheet.append(bg, ink);
  fit.append(sheet);
  stage.append(fit);
  const state = { paths: paths.slice(), drawing: [] as HomeworkPoint[], pointerId: -1 };
  paintInk(ink, state.paths);
  fitSheet(stage);
  window.requestAnimationFrame(() => fitSheet(stage));
  if (stage.dataset.fitBound !== "true") {
    stage.dataset.fitBound = "true";
    const watch = stage.parentElement ?? stage;
    window.addEventListener("resize", () => fitSheet(stage));
    if (typeof ResizeObserver !== "undefined") {
      const observer = new ResizeObserver(() => fitSheet(stage));
      observer.observe(watch);
    }
  }
  ink.addEventListener("pointerdown", (ev) => {
    if (!(ev instanceof PointerEvent)) return;
    ink.setPointerCapture(ev.pointerId);
    state.pointerId = ev.pointerId;
    state.drawing = [];
    takePoint(stage, ink, ev, state, columns, target);
  });
  ink.addEventListener("pointermove", (ev) => {
    if (!(ev instanceof PointerEvent) || ev.pointerId !== state.pointerId) return;
    takePoint(stage, ink, ev, state, columns, target);
  });
  const finish = (ev: PointerEvent) => {
    if (ev.pointerId !== state.pointerId) return;
    state.pointerId = -1;
    commitDrawing(stage, ink, state, columns, target);
  };
  ink.addEventListener("pointerup", finish);
  ink.addEventListener("pointercancel", finish);
}

function mountBackground(host: HTMLElement, svg: string): void {
  const doc = new DOMParser().parseFromString(svg, "image/svg+xml");
  const root = doc.documentElement;
  if (root.nodeName.toLowerCase() !== "svg") return;
  root.querySelectorAll("script, foreignObject, iframe").forEach((node) => node.remove());
  root.setAttribute("width", `${HOMEWORK_PAGE_W}mm`);
  root.setAttribute("height", `${HOMEWORK_PAGE_H}mm`);
  host.replaceChildren(document.importNode(root, true));
}

function takePoint(
  stage: HTMLElement,
  ink: SVGSVGElement,
  ev: PointerEvent,
  state: { paths: HomeworkPath[]; drawing: HomeworkPoint[]; pointerId: number },
  columns: HomeworkColumn[],
  target: SheetTarget,
): void {
  const point = eventToMm(ink, ev);
  const tool = stage.closest("[data-curriculum-homework]")?.querySelector<HTMLElement>("[data-curriculum-homework-tools]")
    ?.dataset.tool;
  if (tool === "eraser") {
    if (!homeworkInkAllowed(point.x, point.y, columns)) return;
    const before = state.paths.length;
    state.paths = state.paths.filter((path) => !pathHits(path, point, ERASER_RADIUS));
    if (state.paths.length !== before) {
      paintInk(ink, state.paths);
      void saveInk(state.paths, target);
    }
    return;
  }
  state.drawing.push(point);
  paintInk(ink, state.paths, clipStroke(state.drawing, columns));
}

function commitDrawing(
  stage: HTMLElement,
  ink: SVGSVGElement,
  state: { paths: HomeworkPath[]; drawing: HomeworkPoint[] },
  columns: HomeworkColumn[],
  target: SheetTarget,
): void {
  const tool = stage.closest("[data-curriculum-homework]")?.querySelector<HTMLElement>("[data-curriculum-homework-tools]")
    ?.dataset.tool;
  if (tool !== "eraser") {
    for (const run of clipStroke(state.drawing, columns)) {
      state.paths.push({ d: pathFromPoints(run), width: INK_WIDTH, points: run });
    }
  }
  state.drawing = [];
  paintInk(ink, state.paths);
  void saveInk(state.paths, target);
}

function pathHits(path: HomeworkPath, point: HomeworkPoint, radius: number): boolean {
  return path.points.some((sample) => {
    const dx = sample.x - point.x;
    const dy = sample.y - point.y;
    return dx * dx + dy * dy <= radius * radius;
  });
}

function paintInk(ink: SVGSVGElement, paths: HomeworkPath[], live: HomeworkPoint[][] = []): void {
  ink.replaceChildren();
  for (const path of paths) appendPath(ink, path.d, path.width);
  for (const run of live) appendPath(ink, pathFromPoints(run), INK_WIDTH);
}

function appendPath(ink: SVGSVGElement, d: string, width: number): void {
  const node = document.createElementNS("http://www.w3.org/2000/svg", "path");
  node.setAttribute("d", d);
  node.setAttribute("fill", "none");
  node.setAttribute("stroke", "#111111");
  node.setAttribute("stroke-width", String(width));
  node.setAttribute("stroke-linecap", "round");
  node.setAttribute("stroke-linejoin", "round");
  ink.append(node);
}

function eventToMm(ink: SVGSVGElement, ev: PointerEvent): HomeworkPoint {
  const rect = ink.getBoundingClientRect();
  const width = rect.width || 1;
  const height = rect.height || 1;
  return {
    x: ((ev.clientX - rect.left) / width) * HOMEWORK_PAGE_W,
    y: ((ev.clientY - rect.top) / height) * HOMEWORK_PAGE_H,
  };
}

let saveTimer = 0;
let saveToken = 0;

function saveInk(paths: HomeworkPath[], target: SheetTarget): void {
  window.clearTimeout(saveTimer);
  const token = ++saveToken;
  const svg = inkSvg(paths);
  saveTimer = window.setTimeout(() => {
    void putInk(svg, target, token);
  }, 400);
}

async function putInk(svg: string, target: SheetTarget, token: number): Promise<void> {
  const { status, data, requestId } = await apiSend<{ sheet: number; svg: string }>("/eoschool/curriculum/homework", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      studentKey: studentKey(),
      planDay: target.planDay,
      section: target.sectionId,
      sheet: target.sheet,
      svg,
    }),
  });
  if (token !== saveToken) return;
  if (mustLog) console.log("[curriculum-homework] save", { status, sheet: target.sheet, section: target.sectionId });
  if (status < 200 || status >= 300) {
    showErrorModal({ message: data.message || "No se pudo guardar el dibujo.", requestId });
  }
}

export function fitSheet(stage: HTMLElement): void {
  const fit = stage.querySelector<HTMLElement>("[data-homework-fit]");
  const sheet = stage.querySelector<HTMLElement>("[data-homework-sheet]");
  if (!fit || !sheet) return;
  sheet.style.transform = "none";
  const naturalW = sheet.offsetWidth;
  const naturalH = sheet.offsetHeight;
  const box = stage.clientWidth;
  if (!naturalW || !naturalH || !box) return;
  const scale = Math.min(1, box / naturalW);
  sheet.style.transform = `scale(${scale})`;
  sheet.style.transformOrigin = "top left";
  const root = Number.parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
  fit.style.width = `${(naturalW * scale) / root}rem`;
  fit.style.height = `${(naturalH * scale) / root}rem`;
}
