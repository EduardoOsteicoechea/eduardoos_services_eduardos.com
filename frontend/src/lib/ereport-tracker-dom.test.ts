import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { JSDOM } from "jsdom";
import { afterEach, describe, expect, it } from "vitest";

const here = dirname(fileURLToPath(import.meta.url));
const html = readFileSync(join(here, "../../public/ereport-tracker.html"), "utf8");

let dom: JSDOM | null = null;

/** Boots the real tracker document so the canvas controls run against live state. */
async function boot() {
  dom = new JSDOM(html, {
    runScripts: "dangerously",
    pretendToBeVisual: true,
    url: "https://eduardoos.com/ereport-tracker.html",
    beforeParse(window) {
      // jsdom 26 lacks structuredClone; the tracker snapshots state with it.
      (window as any).structuredClone = (v: unknown) => JSON.parse(JSON.stringify(v));
      (window as any).confirm = () => true;
      (window as any).alert = () => {};
      (window as any).scrollTo = () => {};
      window.Element.prototype.scrollIntoView = function scrollIntoView() {};
    },
  });
  await tick(120);
  return dom.window as unknown as Window & typeof globalThis;
}

const tick = (ms = 30) => new Promise((r) => setTimeout(r, ms));

afterEach(() => {
  dom?.window.close();
  dom = null;
});

const all = (w: Window, sel: string) => [...w.document.querySelectorAll(sel)] as HTMLElement[];
const click = (el: Element | null | undefined) => {
  expect(el, "control is rendered").toBeTruthy();
  (el as HTMLElement & { onclick: () => void }).onclick();
};

describe("tracker canvas authoring", () => {
  it("boots and renders the seed report with an add-section control", async () => {
    const w = await boot();
    expect(all(w, ".section-block").length).toBe(1);
    expect(all(w, '.app-actions [data-act="add-section"]').length).toBe(1);
  });

  it("adds a main section, a subsection, an open issue and a row", async () => {
    const w = await boot();
    click(all(w, '.app-actions [data-act="add-section"]')[0]);
    expect(all(w, ".section-block").length).toBe(2);

    const sid = all(w, ".section-block")[1].dataset.section as string;
    const section = () => w.document.querySelector(`[data-section="${sid}"]`) as HTMLElement;
    expect(section().querySelectorAll(".group-block").length).toBe(0);

    click(section().querySelector('[data-act="add-group"]'));
    expect(section().querySelectorAll(".group-block").length).toBe(1);

    click(section().querySelector('[data-act="add-section-item"]'));
    expect(section().querySelectorAll(".section-open .item-card").length).toBe(1);

    const gid = section().querySelector(".group-block")?.getAttribute("data-group") as string;
    expect(section().querySelector(`[data-group="${gid}"]`)?.querySelectorAll(".item-card").length).toBe(0);
    click(section().querySelector('[data-act="add-item"]'));
    expect(section().querySelector(`[data-group="${gid}"]`)?.querySelectorAll(".item-card").length).toBe(1);
  });

  it("retypes a section between funcionalidades and subartículos", async () => {
    const w = await boot();
    const hint = () => w.document.querySelector(".section-actions .hint")?.textContent?.trim();
    expect(hint()).toBe("Por funcionalidad");
    click(w.document.querySelector('[data-act="toggle-kind"]'));
    expect(hint()).toBe("Por subartículo");
  });

  it("deletes a subsection and a whole section", async () => {
    const w = await boot();
    click(all(w, '.app-actions [data-act="add-section"]')[0]);
    const sid = all(w, ".section-block")[1].dataset.section as string;
    click(w.document.querySelector(`[data-section="${sid}"] [data-act="add-group"]`));
    const groups = all(w, ".group-block").length;

    click(w.document.querySelector(`[data-section="${sid}"] [data-act="del-group"]`));
    expect(all(w, ".group-block").length).toBe(groups - 1);

    click(w.document.querySelector(`[data-section="${sid}"] [data-act="del-section"]`));
    expect(all(w, ".section-block").length).toBe(1);
  });

  it("hides delete controls when the host sets canDelete false", async () => {
    const w = await boot();
    expect(all(w, '[data-act="del-section"]').length).toBeGreaterThan(0);
    expect(all(w, '[data-act="remove"]').length).toBeGreaterThan(0);
    w.postMessage(
      {
        target: "ereport-tracker",
        type: "config",
        uploadUrl: "",
        csrf: "",
        canDelete: false,
      },
      "*",
    );
    await tick(40);
    expect(all(w, '[data-act="del-section"]').length).toBe(0);
    expect(all(w, '[data-act="clear-section"]').length).toBe(0);
    expect(all(w, '[data-act="del-group"]').length).toBe(0);
    expect(all(w, '[data-act="clear-group"]').length).toBe(0);
    expect(all(w, '[data-act="remove"]').length).toBe(0);
    expect(all(w, '.app-actions [data-act="add-section"]').length).toBe(1);
    expect(all(w, '[data-act="add-section-item"]').length).toBeGreaterThan(0);
    expect(all(w, '[data-act="add-item"]').length).toBeGreaterThan(0);
  });
});

describe("tracker validation criteria", () => {
  it("adds criteria chips and keeps them removable", async () => {
    const w = await boot();
    const addCriterion = (label: string) => {
      const input = w.document.getElementById("criteria-add-input") as HTMLInputElement;
      input.value = label;
      click(w.document.getElementById("criteria-add-btn"));
    };
    addCriterion("RVT2025");
    addCriterion("RVT2026");
    expect(all(w, ".criteria-chip").length).toBe(2);

    click(all(w, '.criteria-chip [data-act="crit-remove"]')[0]);
    expect(all(w, ".criteria-chip").length).toBe(1);
  });
});

describe("tracker checklist status", () => {
  it("derives reject / warning / approved from checklist checks", async () => {
    const w = await boot();
    const card = () => all(w, ".item-card")[0];
    expect(card().classList.contains("is-reprobado")).toBe(true);

    click(card().querySelector('[data-act="item-tab"][data-tab="checklist"]'));
    expect(card().querySelectorAll(".checklist-row").length).toBe(1);
    click(card().querySelector('[data-act="add-check"]'));
    expect(card().querySelectorAll(".checklist-row").length).toBe(2);
    expect(card().classList.contains("is-reprobado")).toBe(true);

    click(card().querySelectorAll('[data-act="toggle-check"]')[0]);
    expect(card().classList.contains("is-none")).toBe(true);

    click(card().querySelectorAll('[data-act="toggle-check"]')[1]);
    expect(card().classList.contains("is-aprobado")).toBe(true);
  });

  it("heals legacy items without UX checklist into UX cumplidas (including former reprobado)", async () => {
    const w = await boot();
    w.postMessage(
      {
        target: "ereport-tracker",
        type: "load",
        payload: {
          reportName: "Legacy",
          orgName: "Org",
          theme: "dark",
          validationCriteria: [],
          sections: [
            {
              id: "sec-legacy",
              title: "1. Legacy",
              kind: "funcionalidades",
              productHistory: "",
              items: [],
              groups: [
                {
                  id: "g-legacy",
                  title: "General",
                  productHistory: "",
                  items: [
                    {
                      id: "legacy-ok",
                      nombre: "Was approved",
                      incidencia: "old approved issue",
                      status: "aprobado",
                      checklist: [],
                      solucion: "",
                      imagesIncidencia: [],
                      imagesSolucion: [],
                      images: [],
                    },
                    {
                      id: "legacy-bad",
                      nombre: "Was flipped to reject",
                      incidencia: "autosave corrupted",
                      status: "reprobado",
                      checklist: [],
                      solucion: "",
                      imagesIncidencia: [],
                      imagesSolucion: [],
                      images: [],
                    },
                  ],
                },
              ],
            },
          ],
        },
      },
      "*",
    );
    await tick(80);
    const cards = all(w, ".item-card");
    expect(cards[0].classList.contains("is-aprobado")).toBe(true);
    expect(cards[1].classList.contains("is-aprobado")).toBe(true);
    click(cards[1].querySelector('[data-act="item-tab"][data-tab="checklist"]'));
    const labels = all(w, ".checklist-label").map((el) => (el as HTMLInputElement).value);
    expect(labels).toContain("UX cumplidas");
  });

  it("opens product history from section and group concept buttons", async () => {
    const w = await boot();
    click(w.document.querySelector('.section-title-main [data-act="product-history"]'));
    expect(w.document.getElementById("history-modal")?.classList.contains("open")).toBe(true);
    (w.document.getElementById("history-text") as HTMLTextAreaElement).value = "Section history";
    click(w.document.getElementById("history-save"));
    expect(w.document.getElementById("history-modal")?.classList.contains("open")).toBe(false);

    click(w.document.querySelector('.group-head-main [data-act="product-history"]'));
    expect(w.document.getElementById("history-modal")?.classList.contains("open")).toBe(true);
    (w.document.getElementById("history-text") as HTMLTextAreaElement).value = "Item history";
    click(w.document.getElementById("history-save"));
    expect(w.document.getElementById("history-modal")?.classList.contains("open")).toBe(false);
  });

  it("keeps the open textarea when a branch save paints session marks", async () => {
    const w = await boot();
    w.postMessage(
      {
        target: "ereport-tracker",
        type: "config",
        uploadUrl: "",
        csrf: "",
        canDelete: true,
        readOnly: false,
        activeSessionId: "sess-1",
        highlightSessionId: "",
      },
      "*",
    );
    await tick(40);
    const view = w.document.querySelector(".inplace-incidencia .inplace-view");
    click(view);
    const field = w.document.querySelector(".inplace-incidencia textarea") as HTMLTextAreaElement;
    expect(field).toBeTruthy();
    field.value = "sigo escribiendo";
    const card = field.closest(".item-card") as HTMLElement;
    w.postMessage(
      {
        target: "ereport-tracker",
        type: "patch-marks",
        payload: {
          sections: [
            {
              id: card.dataset.section,
              groups: [
                {
                  id: card.dataset.group,
                  items: [{ id: card.dataset.item, sessionMarks: [{ sessionId: "sess-1", at: "t" }] }],
                },
              ],
            },
          ],
        },
      },
      "*",
    );
    await tick(40);
    const still = w.document.querySelector(".inplace-incidencia textarea") as HTMLTextAreaElement;
    expect(still?.value).toBe("sigo escribiendo");
    expect(card.querySelector(".session-badge")?.textContent).toBe("Sesión");
    expect(w.document.body.classList.contains("is-readonly")).toBe(false);
    expect(all(w, '[data-act="add-item"]').length).toBeGreaterThan(0);
  });

  it("badges the active session and locks the sheet when read-only", async () => {
    const w = await boot();
    w.postMessage(
      {
        target: "ereport-tracker",
        type: "load",
        payload: {
          reportName: "Rama",
          sections: [
            {
              id: "sec-1",
              title: "Sec",
              kind: "funcionalidades",
              sessionMarks: [{ sessionId: "sess-1", at: "t" }],
              groups: [
                {
                  id: "grp-1",
                  title: "Grupo",
                  items: [
                    {
                      id: "item-1",
                      nombre: "N",
                      incidencia: "editada",
                      checklist: [{ id: "c1", label: "Se ve el botón", checked: false }],
                      sessionMarks: [{ sessionId: "sess-1", at: "t" }],
                    },
                  ],
                },
              ],
            },
          ],
        },
      },
      "*",
    );
    await tick(40);
    w.postMessage(
      {
        target: "ereport-tracker",
        type: "config",
        uploadUrl: "",
        csrf: "",
        canDelete: true,
        readOnly: false,
        activeSessionId: "sess-1",
        highlightSessionId: "",
      },
      "*",
    );
    await tick(40);
    expect(all(w, ".session-badge").length).toBeGreaterThan(0);
    const search = w.document.getElementById("issue-search") as HTMLInputElement;
    expect(search.disabled).toBe(false);
    w.postMessage(
      {
        target: "ereport-tracker",
        type: "config",
        uploadUrl: "",
        csrf: "",
        canDelete: false,
        readOnly: true,
        activeSessionId: "sess-1",
        highlightSessionId: "",
      },
      "*",
    );
    await tick(40);
    expect(w.document.body.classList.contains("is-readonly")).toBe(true);
    const toggle = w.document.querySelector('[data-act="toggle-check"]') as HTMLElement | null;
    expect(toggle).toBeTruthy();
    expect(w.getComputedStyle(toggle as HTMLElement).display).not.toBe("none");
    toggle?.click();
    expect(toggle?.classList.contains("is-checked")).toBe(false);
    const orgName = w.document.getElementById("org-name") as HTMLInputElement;
    expect(orgName.disabled).toBe(true);
    expect(search.disabled).toBe(false);
    expect(all(w, '[data-act="del-section"]').length).toBe(0);
  });

  it("places a per-issue lock immediately left of copy id", async () => {
    const w = await boot();
    w.postMessage(
      {
        target: "ereport-tracker",
        type: "load",
        payload: {
          reportName: "Rama",
          sections: [
            {
              id: "sec-1",
              title: "Sec",
              kind: "funcionalidades",
              groups: [
                {
                  id: "grp-1",
                  title: "Grupo",
                  items: [
                    { id: "item-a", nombre: "PROYECTO", incidencia: "una" },
                    { id: "item-b", nombre: "OTRA", incidencia: "dos" },
                  ],
                },
              ],
            },
          ],
        },
      },
      "*",
    );
    await tick(40);
    w.postMessage(
      {
        target: "ereport-tracker",
        type: "config",
        uploadUrl: "",
        csrf: "",
        canDelete: true,
        readOnly: false,
        canLock: true,
        reportLocked: false,
      },
      "*",
    );
    await tick(40);
    const cardA = w.document.querySelector('[data-item="item-a"]') as HTMLElement;
    const cardB = w.document.querySelector('[data-item="item-b"]') as HTMLElement;
    const lock = cardA.querySelector('[data-act="lock-item"]') as HTMLButtonElement;
    const copy = cardA.querySelector('[data-act="copy-id"]') as HTMLButtonElement;
    const buttons = [...cardA.querySelectorAll(".item-top button")];
    expect(buttons.indexOf(lock)).toBe(buttons.indexOf(copy) - 1);
    const posted: unknown[] = [];
    const origPost = w.parent.postMessage.bind(w.parent);
    w.parent.postMessage = ((msg: unknown, origin?: string) => {
      posted.push(msg);
      origPost(msg, origin);
    }) as typeof w.parent.postMessage;
    lock.click();
    expect(posted).toEqual([{ source: "ereport-tracker", type: "lock-item", itemId: "item-a", locked: true }]);
    w.postMessage({ target: "ereport-tracker", type: "item-lock", itemId: "item-a", locked: true }, "*");
    await tick(40);
    const lockedA = w.document.querySelector('[data-item="item-a"]') as HTMLElement;
    const openB = w.document.querySelector('[data-item="item-b"]') as HTMLElement;
    expect(lockedA.classList.contains("is-item-locked")).toBe(true);
    expect(openB.classList.contains("is-item-locked")).toBe(false);
    expect((lockedA.querySelector("input, textarea") as HTMLInputElement | null)?.disabled).toBe(true);
    expect((openB.querySelector(".fecha-incidencia") as HTMLInputElement | null)?.disabled).toBe(false);
  });
});

describe("tracker id search", () => {
  it("shows only the issue or the group whose id was typed", async () => {
    const w = await boot();
    w.postMessage(
      {
        target: "ereport-tracker",
        type: "load",
        payload: {
          sections: [
            {
              id: "sec-1",
              title: "Sección",
              groups: [
                {
                  id: "group-yn4yix",
                  title: "Subsección",
                  items: [
                    { id: "group-yn4yix-1cbg7ai", nombre: "La incidencia" },
                    { id: "group-yn4yix-other", nombre: "Otra" },
                  ],
                },
                {
                  id: "group-other",
                  title: "Otra subsección",
                  items: [{ id: "group-other-item", nombre: "Ajena" }],
                },
              ],
            },
          ],
        },
      },
      "*",
    );
    await tick(40);
    const search = w.document.getElementById("issue-search") as HTMLInputElement;
    const ids = () => all(w, ".item-card").map((el) => el.dataset.item);
    const typeId = async (value: string) => {
      search.value = value;
      search.dispatchEvent(new w.Event("input"));
      await tick(200);
    };
    await typeId("group-yn4yix-1cbg7ai");
    expect(ids()).toEqual(["group-yn4yix-1cbg7ai"]);
    expect(all(w, ".group-block").map((el) => el.dataset.group)).toEqual(["group-yn4yix"]);
    await typeId("group-yn4yix");
    expect(ids().sort()).toEqual(["group-yn4yix-1cbg7ai", "group-yn4yix-other"]);
    expect(all(w, ".group-block").map((el) => el.dataset.group)).toEqual(["group-yn4yix"]);
  });
});

describe("tracker date filter", () => {
  it("shows only issues from today, yesterday, this week, or this month while the filter is on", async () => {
    const w = await boot();
    const today = new Date();
    const pad = (n: number) => String(n).padStart(2, "0");
    const stamp = (d: Date) =>
      `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T12:00`;
    const yesterday = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 1);
    w.postMessage(
      {
        target: "ereport-tracker",
        type: "load",
        payload: {
          sections: [
            {
              id: "sec-1",
              title: "Sección",
              groups: [
                {
                  id: "grp-now",
                  title: "Actual",
                  items: [
                    { id: "hoy", nombre: "De hoy", fechaIncidencia: stamp(today) },
                    { id: "ayer", nombre: "De ayer", fechaIncidencia: stamp(yesterday) },
                  ],
                },
                {
                  id: "grp-old",
                  title: "Viejo",
                  items: [{ id: "viejo", nombre: "De antes", fechaIncidencia: "2000-01-01T12:00" }],
                },
              ],
            },
          ],
        },
      },
      "*",
    );
    await tick(40);
    const ids = () => all(w, ".item-card").map((el) => el.dataset.item);
    expect(ids().sort()).toEqual(["ayer", "hoy", "viejo"]);
    const select = w.document.getElementById("issue-date-filter") as HTMLSelectElement;
    const choose = async (value: string) => {
      select.value = value;
      select.dispatchEvent(new w.Event("change"));
      await tick(30);
    };
    await choose("today");
    expect(ids()).toEqual(["hoy"]);
    expect(all(w, ".group-block").map((el) => el.dataset.group)).toEqual(["grp-now"]);
    await choose("yesterday");
    expect(ids()).toEqual(["ayer"]);
    await choose("week");
    expect(ids()).toContain("hoy");
    expect(ids()).not.toContain("viejo");
    await choose("month");
    expect(ids()).toContain("hoy");
    expect(ids()).not.toContain("viejo");
    await choose("");
    expect(ids().sort()).toEqual(["ayer", "hoy", "viejo"]);
  });

  it("stamps today when an issue is edited so this week includes that edit", async () => {
    const w = await boot();
    const today = new Date();
    const pad = (n: number) => String(n).padStart(2, "0");
    const todayPrefix = `${today.getFullYear()}-${pad(today.getMonth() + 1)}-${pad(today.getDate())}`;
    w.postMessage(
      {
        target: "ereport-tracker",
        type: "load",
        payload: {
          sections: [
            {
              id: "sec-1",
              title: "Sección",
              groups: [
                {
                  id: "grp-1",
                  title: "Grupo",
                  items: [{ id: "viejo", nombre: "Viejo", fechaIncidencia: "2000-01-01T12:00" }],
                },
              ],
            },
          ],
        },
      },
      "*",
    );
    await tick(40);
    const dateInput = () => w.document.querySelector(".fecha-incidencia") as HTMLInputElement;
    dateInput().value = "1999-05-05T08:30";
    dateInput().onchange?.(new w.Event("change"));
    await tick(20);
    expect(dateInput().value).toBe("1999-05-05T08:30");
    click(w.document.querySelector(".inplace-nombre .inplace-view"));
    const field = w.document.querySelector(".inplace-nombre input") as HTMLInputElement;
    field.value = "Editado hoy";
    field.dispatchEvent(new w.Event("blur"));
    await tick(40);
    expect(dateInput().value.startsWith(todayPrefix)).toBe(true);
    const select = w.document.getElementById("issue-date-filter") as HTMLSelectElement;
    select.value = "week";
    select.dispatchEvent(new w.Event("change"));
    await tick(30);
    expect(all(w, ".item-card").map((el) => el.dataset.item)).toEqual(["viejo"]);
  });
});

describe("tracker host commands", () => {
  const send = async (w: Window, command: string) => {
    w.postMessage({ target: "ereport-tracker", type: "command", command }, "*");
    await tick(60);
  };

  it("adds a subsection and an open issue from the host", async () => {
    const w = await boot();
    const groups = all(w, ".group-block").length;
    await send(w, "add-group");
    expect(all(w, ".group-block").length).toBe(groups + 1);

    const issues = all(w, ".section-open .item-card").length;
    await send(w, "add-open-issue");
    expect(all(w, ".section-open .item-card").length).toBe(issues + 1);
  });

  it("collapses and expands the whole report", async () => {
    const w = await boot();
    await send(w, "add-section");
    await send(w, "collapse-all");
    expect(all(w, ".section-block.is-collapsed").length).toBe(all(w, ".section-block").length);
    await send(w, "expand-all");
    expect(all(w, ".section-block.is-collapsed").length).toBe(0);
  });
});
