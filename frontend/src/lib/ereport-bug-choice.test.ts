import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterEach, describe, expect, it } from "vitest";

const here = dirname(fileURLToPath(import.meta.url));

type ShotFlow = {
  openChoice: (opts: { onDetails?: () => void; onScreenshot?: () => void }) => void;
  askIssueText: (opts: { onSave?: (fields: { title: string; description: string }) => void }) => void;
};

function loadShotFlow(): ShotFlow {
  const existing = (window as unknown as { EduardoOSEreportShot?: ShotFlow }).EduardoOSEreportShot;
  if (existing) return existing;
  const code = readFileSync(join(here, "../../public/ereport/shot-flow.js"), "utf8");
  window.eval(code);
  const flow = (window as unknown as { EduardoOSEreportShot?: ShotFlow }).EduardoOSEreportShot;
  if (!flow) throw new Error("shot flow missing");
  return flow;
}

afterEach(() => {
  document.querySelectorAll("[data-eos-shot]").forEach((node) => node.remove());
});

describe("eReport bug choice", () => {
  it("asks details or screenshot before opening a report", () => {
    const flow = loadShotFlow();
    let picked = "";
    flow.openChoice({
      onDetails: () => {
        picked = "details";
      },
      onScreenshot: () => {
        picked = "screenshot";
      },
    });
    expect(document.querySelector("[data-eos-shot-details]")?.textContent).toBe("Details");
    expect(document.querySelector("[data-eos-shot-screenshot]")?.textContent).toBe("Screenshot");
    (document.querySelector("[data-eos-shot-screenshot]") as HTMLButtonElement).click();
    expect(picked).toBe("screenshot");
    expect(document.querySelector("[data-eos-shot]")).toBeNull();
  });

  it("asks for a title and then reveals description", async () => {
    const flow = loadShotFlow();
    let saved: { title: string; description: string } | null = null;
    flow.askIssueText({
      onSave: (fields) => {
        saved = fields;
      },
    });
    const title = document.querySelector("[data-eos-shot-title]") as HTMLInputElement;
    const add = document.querySelector("[data-eos-shot-add-desc]") as HTMLButtonElement;
    const descWrap = document.querySelector("[data-eos-shot-desc-wrap]") as HTMLElement;
    const save = document.querySelector("[data-eos-shot-save]") as HTMLButtonElement;
    expect(add.hidden).toBe(true);
    expect(save.disabled).toBe(true);
    title.value = "Menu clips";
    title.dispatchEvent(new Event("input"));
    expect(add.hidden).toBe(false);
    add.click();
    expect(descWrap.hidden).toBe(false);
    const desc = document.querySelector("[data-eos-shot-desc]") as HTMLTextAreaElement;
    desc.value = "The header covers the title.";
    save.click();
    await Promise.resolve();
    expect(saved).toEqual({ title: "Menu clips", description: "The header covers the title." });
  });
});
