import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import ScribBibleModal from "../Scrib/ScribBibleModal";
import ScribInstitutesModal from "../Scrib/ScribInstitutesModal";
import { apiSend } from "../../lib/api";
import { getAuthEmailFromToken, isPlatformAdmin, refreshAuthSession } from "../../lib/auth";
import { DEFAULT_CURRICULUM_STUDENT_KEY, fetchCurriculumStudents } from "../../lib/eoschool-curriculum-api";
import {
  HOMEWORK_LAYER_IDS,
  HOMEWORK_PAGE_H,
  HOMEWORK_PAGE_W,
  clipStroke,
  emptyHomeworkLayers,
  homeworkInkAllowed,
  inkSvgFromLayers,
  layersFromInk,
  pathFromPoints,
  type HomeworkLayerId,
  type HomeworkLayers,
  type HomeworkPath,
  type HomeworkPayload,
} from "../../lib/eoschool-homework-sheet";
import { showErrorModal } from "../../lib/error-modal";

const SUBJECTS: { id: string; label: string }[] = [
  { id: "bib", label: "Biblia" },
  { id: "len", label: "Lenguaje" },
  { id: "ide", label: "Identidad" },
  { id: "cie", label: "Ciencias" },
  { id: "mat", label: "Matemáticas" },
  { id: "ia", label: "IA" },
];

const STROKE_WIDTHS = [0.3, 0.45, 0.7, 1.1];
const ERASER_RADIUS = 2.5;

type Tool = "zoom" | "draw" | "erase";
type DayRow = { planDay: number; sections: { id: string; sheets: number }[] };

function readRoute(): { email: string; day: string; section: string } {
  if (typeof location === "undefined") return { email: "", day: "", section: "" };
  const parts = location.pathname.split("/").filter(Boolean);
  const at = parts.indexOf("editor");
  return {
    email: decodeURIComponent(parts[at + 1] || ""),
    day: parts[at + 2] || "",
    section: parts[at + 3] || "",
  };
}

function subjectLabel(id: string): string {
  return SUBJECTS.find((item) => item.id === id)?.label || id;
}

function cloneLayers(layers: HomeworkLayers): HomeworkLayers {
  return {
    original: layers.original.map((path) => ({ ...path, points: path.points.map((point) => ({ ...point })) })),
    translation1: layers.translation1.map((path) => ({ ...path, points: path.points.map((point) => ({ ...point })) })),
    translation2: layers.translation2.map((path) => ({ ...path, points: path.points.map((point) => ({ ...point })) })),
  };
}

export default function HomeworkTaskEditor() {
  const route = readRoute();
  const rootRef = useRef<HTMLElement>(null);
  const stageRef = useRef<HTMLDivElement>(null);
  const bgRef = useRef<HTMLDivElement>(null);
  const drawRef = useRef<HomeworkPath | null>(null);
  const saveTimer = useRef<number>(0);
  const [gate, setGate] = useState<"loading" | "session" | "email" | "ok">("loading");
  const [studentKey, setStudentKey] = useState(DEFAULT_CURRICULUM_STUDENT_KEY);
  const [payload, setPayload] = useState<HomeworkPayload | null>(null);
  const [sheetIndex, setSheetIndex] = useState(1);
  const [layers, setLayers] = useState<HomeworkLayers>(emptyHomeworkLayers());
  const [undo, setUndo] = useState<HomeworkLayers[]>([]);
  const [tool, setTool] = useState<Tool>("draw");
  const [layerId, setLayerId] = useState<HomeworkLayerId>("original");
  const [strokeAt, setStrokeAt] = useState(1);
  const [scale, setScale] = useState(1);
  const [userZoom, setUserZoom] = useState(1);
  const [picker, setPicker] = useState<"closed" | "day" | "section">("closed");
  const [days, setDays] = useState<DayRow[]>([]);
  const [pickedDay, setPickedDay] = useState(0);
  const [bible, setBible] = useState(false);
  const [institutes, setInstitutes] = useState(false);
  const [draft, setDraft] = useState<HomeworkPath | null>(null);

  const locked = Boolean(payload?.locked);
  const canLock = Boolean(payload?.canLock);
  const sheet = payload?.sheets.find((item) => item.index === sheetIndex) ?? payload?.sheets[0];

  const openTask = useCallback((email: string, day: number, section: string) => {
    location.assign(`/homeschoolvzla/actividades/editor/${encodeURIComponent(email)}/${day}/${section}`);
  }, []);

  useEffect(() => {
    let gone = false;
    void refreshAuthSession().then(async () => {
      const email = (getAuthEmailFromToken() || "").toLowerCase();
      const wanted = route.email.trim().toLowerCase();
      if (!email) {
        if (!gone) setGate("session");
        return;
      }
      if (wanted && email !== wanted && !isPlatformAdmin()) {
        if (!gone) setGate("email");
        return;
      }
      const students = await fetchCurriculumStudents();
      const first = students.ok ? students.data.students?.[0]?.studentKey : "";
      if (!gone) {
        if (first) setStudentKey(first);
        setGate("ok");
      }
    });
    return () => {
      gone = true;
    };
  }, [route.email]);

  const loadSheet = useCallback(async () => {
    const day = Number(route.day);
    if (!Number.isFinite(day) || !route.section) return;
    const q = new URLSearchParams({ studentKey, planDay: String(day), section: route.section });
    const { status, data, requestId } = await apiSend<HomeworkPayload>(`/eoschool/curriculum/homework?${q}`, { method: "GET" });
    if (status < 200 || status >= 300) {
      showErrorModal({ message: data.message || "No se pudo abrir la tarea.", requestId });
      return;
    }
    setPayload(data);
    const first = data.sheets[0]?.index ?? 1;
    setSheetIndex(first);
    const ink = data.inks.find((item) => item.index === first);
    setLayers(ink ? layersFromInk(ink.svg) : emptyHomeworkLayers());
    setUndo([]);
  }, [route.day, route.section, studentKey]);

  useEffect(() => {
    if (gate !== "ok") return;
    void loadSheet();
  }, [gate, loadSheet]);

  useEffect(() => {
    const host = bgRef.current;
    if (!host) return;
    host.innerHTML = sheet?.backgroundSvg || "";
    const svg = host.querySelector("svg");
    if (svg) {
      svg.setAttribute("width", `${HOMEWORK_PAGE_W}mm`);
      svg.setAttribute("height", `${HOMEWORK_PAGE_H}mm`);
    }
  }, [sheet]);

  useEffect(() => {
    const stage = stageRef.current;
    if (!stage) return;
    const fit = () => {
      const width = stage.clientWidth;
      const height = stage.clientHeight;
      if (!width || !height) return;
      const sheetWidth = (HOMEWORK_PAGE_W / 10) * 37.795;
      const sheetHeight = (HOMEWORK_PAGE_H / 10) * 37.795;
      setScale(Math.min(width / sheetWidth, height / sheetHeight));
    };
    fit();
    const observer = new ResizeObserver(fit);
    observer.observe(stage);
    return () => observer.disconnect();
  }, [gate]);

  const scheduleSave = useCallback((next: HomeworkLayers, index: number) => {
    if (locked) return;
    window.clearTimeout(saveTimer.current);
    saveTimer.current = window.setTimeout(() => {
      void apiSend("/eoschool/curriculum/homework", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          studentKey,
          planDay: Number(route.day),
          section: route.section,
          sheet: index,
          svg: inkSvgFromLayers(next),
        }),
      }).then(({ status, data, requestId }) => {
        if (status === 409) {
          setPayload((prev) => (prev ? { ...prev, locked: true } : prev));
          showErrorModal({ message: "La tarea ya está corregida.", requestId });
          return;
        }
        if (status < 200 || status >= 300) {
          showErrorModal({ message: data.message || "No se pudo guardar el dibujo.", requestId });
        }
      });
    }, 400);
  }, [locked, route.day, route.section, studentKey]);

  function remember(next: HomeworkLayers) {
    setUndo((stack) => [...stack.slice(-30), cloneLayers(layers)]);
    setLayers(next);
    scheduleSave(next, sheetIndex);
  }

  function mmFromEvent(event: React.PointerEvent<SVGSVGElement>): { x: number; y: number } | null {
    const rect = event.currentTarget.getBoundingClientRect();
    if (!rect.width || !rect.height) return null;
    return {
      x: ((event.clientX - rect.left) / rect.width) * HOMEWORK_PAGE_W,
      y: ((event.clientY - rect.top) / rect.height) * HOMEWORK_PAGE_H,
    };
  }

  function onPointerDown(event: React.PointerEvent<SVGSVGElement>) {
    if (locked || tool === "zoom") return;
    const point = mmFromEvent(event);
    if (!point || !homeworkInkAllowed(point.x, point.y)) return;
    event.currentTarget.setPointerCapture(event.pointerId);
    drawRef.current = { d: "", width: STROKE_WIDTHS[strokeAt] ?? 0.45, points: [point] };
    setDraft(drawRef.current);
  }

  function onPointerMove(event: React.PointerEvent<SVGSVGElement>) {
    const current = drawRef.current;
    if (!current) return;
    const point = mmFromEvent(event);
    if (!point) return;
    current.points.push(point);
    current.d = pathFromPoints(current.points);
    setDraft({ ...current, points: current.points.slice() });
  }

  function onPointerUp() {
    const current = drawRef.current;
    drawRef.current = null;
    setDraft(null);
    if (!current || locked) return;
    if (tool === "erase") {
      const next = cloneLayers(layers);
      next[layerId] = next[layerId].filter((path) => !path.points.some((point) => current.points.some((hit) => Math.hypot(point.x - hit.x, point.y - hit.y) <= ERASER_RADIUS)));
      remember(next);
      return;
    }
    const runs = clipStroke(current.points);
    if (!runs.length) return;
    const next = cloneLayers(layers);
    for (const run of runs) {
      next[layerId].push({ d: pathFromPoints(run), width: current.width, points: run });
    }
    remember(next);
  }

  function showSheet(index: number) {
    setSheetIndex(index);
    const ink = payload?.inks.find((item) => item.index === index);
    setLayers(ink ? layersFromInk(ink.svg) : emptyHomeworkLayers());
    setUndo([]);
    setDraft(null);
  }

  async function setLocked(next: boolean) {
    const { status, data, requestId } = await apiSend<{ locked?: boolean; message?: string }>("/eoschool/curriculum/homework/lock", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ studentKey, planDay: Number(route.day), section: route.section, locked: next }),
    });
    if (status < 200 || status >= 300) {
      showErrorModal({ message: data.message || "No se pudo cambiar la corrección.", requestId });
      return;
    }
    setPayload((prev) => (prev ? { ...prev, locked: next } : prev));
  }

  async function openPicker() {
    const q = new URLSearchParams({ studentKey });
    const { status, data, requestId } = await apiSend<{ days?: DayRow[]; message?: string }>(`/eoschool/curriculum/homework?${q}`, { method: "GET" });
    if (status < 200 || status >= 300) {
      showErrorModal({ message: data.message || "No se pudieron leer los días.", requestId });
      return;
    }
    setDays(data.days ?? []);
    setPicker("day");
  }

  const inkPaths = useMemo(() => {
    const visible = HOMEWORK_LAYER_IDS.flatMap((id) => layers[id]);
    return draft ? [...visible, draft] : visible;
  }, [draft, layers]);

  if (gate === "loading") return <p className="homework-task__status">Cargando…</p>;
  if (gate === "session") return <p className="homework-task__status">Inicia sesión para abrir la tarea.</p>;
  if (gate === "email") return <p className="homework-task__status">Esta tarea es de otra cuenta.</p>;

  const picked = days.find((day) => day.planDay === pickedDay);

  return (
    <section className="homework-task" ref={rootRef}>
      <div className="homework-task__stage" ref={stageRef}>
        <div
          className="homework-task__fit"
          style={{ transform: `scale(${scale * userZoom})` }}
          onWheel={(event) => {
            if (tool !== "zoom") return;
            event.preventDefault();
            setUserZoom((zoom) => Math.min(4, Math.max(0.4, zoom * (event.deltaY > 0 ? 0.9 : 1.1))));
          }}
        >
          <div className="homework-task__sheet">
            <div className="homework-task__bg" ref={bgRef} />
            <svg
              className="homework-task__ink"
              viewBox={`0 0 ${HOMEWORK_PAGE_W} ${HOMEWORK_PAGE_H}`}
              onPointerDown={onPointerDown}
              onPointerMove={onPointerMove}
              onPointerUp={onPointerUp}
            >
              {inkPaths.map((path, index) => (
                <path key={index} d={path.d} fill="none" stroke="#111111" strokeWidth={path.width} strokeLinecap="round" strokeLinejoin="round" />
              ))}
            </svg>
          </div>
        </div>
      </div>
      <aside className="homework-task__rail" aria-label="Herramientas de la tarea">
        <button type="button" title="Elegir día y materia" aria-label="Elegir día y materia" onClick={() => void openPicker()}>Día</button>
        <button type="button" title="Zoom" aria-label="Zoom" aria-pressed={tool === "zoom"} onClick={() => setTool("zoom")}>Zoom</button>
        <button type="button" title="Lápiz" aria-label="Lápiz" aria-pressed={tool === "draw"} disabled={locked} onClick={() => setTool("draw")}>Lápiz</button>
        <button type="button" title="Más grueso" aria-label="Más grueso" disabled={locked} onClick={() => setStrokeAt((n) => Math.min(STROKE_WIDTHS.length - 1, n + 1))}>+</button>
        <button type="button" title="Más fino" aria-label="Más fino" disabled={locked} onClick={() => setStrokeAt((n) => Math.max(0, n - 1))}>−</button>
        <button type="button" title="Goma" aria-label="Goma" aria-pressed={tool === "erase"} disabled={locked} onClick={() => setTool("erase")}>Goma</button>
        {HOMEWORK_LAYER_IDS.map((id, index) => (
          <button key={id} type="button" title={`Capa L${index + 1}`} aria-label={`Capa L${index + 1}`} aria-pressed={layerId === id} disabled={locked} onClick={() => setLayerId(id)}>{`L${index + 1}`}</button>
        ))}
        <button type="button" title="Deshacer" aria-label="Deshacer" disabled={locked || undo.length === 0} onClick={() => {
          const prev = undo[undo.length - 1];
          if (!prev) return;
          setUndo((stack) => stack.slice(0, -1));
          setLayers(prev);
          scheduleSave(prev, sheetIndex);
        }}>Volver</button>
        {(payload?.sheets ?? []).map((item) => (
          <button key={item.index} type="button" title={`Hoja ${item.index}`} aria-label={`Hoja ${item.index}`} aria-pressed={sheetIndex === item.index} onClick={() => showSheet(item.index)}>{`H${item.index}`}</button>
        ))}
        <button type="button" title="Pantalla completa" aria-label="Pantalla completa" onClick={() => void rootRef.current?.requestFullscreen?.()}>Pant.</button>
        <button type="button" title="Imprimir" aria-label="Imprimir" onClick={() => window.print()}>Impr.</button>
        <button type="button" title="Biblia" aria-label="Biblia" aria-pressed={bible} onClick={() => { setBible((open) => !open); setInstitutes(false); }}>Biblia</button>
        <button type="button" title="Institutos" aria-label="Institutos" aria-pressed={institutes} onClick={() => { setInstitutes((open) => !open); setBible(false); }}>Inst.</button>
        {canLock && !locked ? <button type="button" title="Corregir" aria-label="Corregir" onClick={() => void setLocked(true)}>Corr.</button> : null}
        {canLock && locked ? <button type="button" title="Habilitar" aria-label="Habilitar" onClick={() => void setLocked(false)}>Hab.</button> : null}
      </aside>
      {picker !== "closed" ? (
        <div className="homework-task__modal" role="presentation" onClick={() => setPicker("closed")}>
          <div className="homework-task__dialog" role="dialog" aria-modal="true" aria-label={picker === "day" ? "Día" : "Materia"} onClick={(event) => event.stopPropagation()}>
            <h2>{picker === "day" ? "Día" : `Día ${pickedDay}`}</h2>
            <div className="homework-task__choices">
              {picker === "day"
                ? days.map((day) => (
                    <button key={day.planDay} type="button" onClick={() => { setPickedDay(day.planDay); setPicker("section"); }}>
                      {`Día ${day.planDay}`}
                    </button>
                  ))
                : (picked?.sections ?? []).map((section) => (
                    <button key={section.id} type="button" onClick={() => openTask(route.email || getAuthEmailFromToken() || "", pickedDay, section.id)}>
                      {`${subjectLabel(section.id)} · ${section.sheets} hojas`}
                    </button>
                  ))}
            </div>
            <button type="button" onClick={() => setPicker(picker === "section" ? "day" : "closed")}>{picker === "section" ? "Volver" : "Cerrar"}</button>
          </div>
        </div>
      ) : null}
      <ScribBibleModal open={bible} dockSide="right" />
      <ScribInstitutesModal open={institutes} dockSide="right" />
    </section>
  );
}
