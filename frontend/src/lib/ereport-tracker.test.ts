import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const here = dirname(fileURLToPath(import.meta.url));
const tracker = readFileSync(join(here, "../../public/ereport-tracker.html"), "utf8");

describe("vendored tracker assets", () => {
  it("does not load html2canvas or jsPDF from a CDN", () => {
    expect(tracker).not.toMatch(/cdn\.jsdelivr\.net|unpkg\.com|cdnjs\.cloudflare\.com/i);
    expect(tracker).toContain('src="/vendor/html2canvas.min.js"');
    expect(tracker).toContain('src="/vendor/jspdf.umd.min.js"');
  });

  it("can add a main section and a section-level open issue", () => {
    expect(tracker).toContain("function allowDelete(");
    expect(tracker).toContain("permissions.canDelete");
    expect(tracker).toContain("canDelete");
    expect(tracker).toContain('data-act="add-section"');
    expect(tracker).toContain("function addSection(");
    expect(tracker).toContain("function addSectionItem(");
    expect(tracker).toContain('data-act="add-section-item"');
    expect(tracker).toContain('const SECTION_ITEMS = "__section__"');
    expect(tracker).toContain("sec.items");
  });

  it("parses: every inline script compiles", () => {
    const blocks = [...tracker.matchAll(/<script(?![^>]*src=)([^>]*)>([\s\S]*?)<\/script>/g)];
    const js = blocks.filter(([, attrs]) => !/type=["']application\/json["']/.test(attrs));
    expect(js.length).toBeGreaterThan(0);
    for (const [, , code] of js) {
      expect(() => new Function(code)).not.toThrow();
    }
  });

  it("can add, retype and delete subsections and sections from the canvas", () => {
    for (const act of ["add-group", "del-group", "del-section", "toggle-kind"]) {
      expect(tracker).toContain(`data-act="${act}"`);
      expect(tracker).toContain(`root.querySelectorAll('[data-act="${act}"]')`);
    }
    expect(tracker).toContain("function addGroup(");
    expect(tracker).toContain("items: []");
    expect(tracker).not.toContain("items: [normalizeItem({ id: uid(id) }, { newIssue: true })]");
    expect(tracker).toContain("function removeGroup(");
    expect(tracker).toContain("function removeSection(");
    expect(tracker).toContain("function toggleSectionKind(");
  });

  it("keeps the add-section control in the canvas, not in the host header", () => {
    expect(tracker).toMatch(/<div class="app-actions">[\s\S]{0,300}data-act="add-section"/);
  });

  it("runs every documented host command", () => {
    for (const command of ["add-section", "add-group", "add-open-issue", "criteria", "collapse-all", "expand-all"]) {
      expect(tracker).toContain(`case "${command}":`);
    }
    expect(tracker).toContain("function currentSectionId(");
    expect(tracker).toContain("function setAllCollapsed(");
  });

  it("drops a removed validation criterion from open issues too", () => {
    expect(tracker).toContain("(sec.items || []).forEach(dropCriterion)");
    expect(tracker).toContain("(grp.items || []).forEach(dropCriterion)");
  });

  it("uploads new images as files and keeps legacy dataUrl only as a display fallback", () => {
    expect(tracker).toContain("uploadImageFile");
    expect(tracker).toContain("imageSrc");
    expect(tracker).toContain("fileToDataUrl");
    expect(tracker).toContain("ingestImageFiles");
    expect(tracker).toContain("bindThumbSources");
    expect(tracker).toContain("ensureImageUploadConfig");
    expect(tracker).toContain("imageUploadConfigured");
    expect(tracker).toContain("need-config");
    expect(tracker).toContain("bindColumnImageDrop");
    expect(tracker).toContain('data-act="pick-img"');
    expect(tracker).toContain("img-pick");
    expect(tracker).toContain('document.addEventListener("paste"');
    expect(tracker).toContain("thumb-load-bar");
    expect(tracker).toContain("im.dataUrl || im.url");
    // Require both uploadUrl and CSRF before treating config as ready.
    expect(tracker).toContain("imageUpload.url && imageUpload.csrf");
    expect(tracker).not.toContain("reader.readAsDataURL(file)");
    expect(tracker).not.toMatch(/aws-sdk|S3_BUCKET/i);
  });

  it("pastes clipboard screenshots into the focused issue with an immediate base64 preview", () => {
    expect(tracker).toContain("clipboardImageFiles");
    expect(tracker).toContain("resolvePasteImageTarget");
    expect(tracker).toContain("rememberPasteImageTarget");
    expect(tracker).toContain("markImageReadyThenPersist");
    expect(tracker).toContain("sanitizePayloadForSave");
    expect(tracker).toContain("height: 0.3125rem");
  });

  it("searches and sorts issues by alpha, date, or custom order", () => {
    expect(tracker).toContain('id="issue-search"');
    expect(tracker).toContain('id="issue-date-filter"');
    expect(tracker).toContain("function itemMatchesDateFilter(");
    expect(tracker).toContain("function stampIssueEdited(");
    expect(tracker).toContain('value="today"');
    expect(tracker).toContain('value="yesterday"');
    expect(tracker).toContain('value="week"');
    expect(tracker).toContain('value="month"');
    expect(tracker).toContain('id="issue-sort-mode"');
    expect(tracker).toContain('id="issue-sort-reverse"');
    expect(tracker).toContain("function sortReportContents(");
    expect(tracker).toContain("function reverseManualLists(");
    expect(tracker).toContain("issueSortMode");
    expect(tracker).toContain('value="custom"');
    expect(tracker).toContain("function itemMatchesSearch(");
    expect(tracker).toContain("function groupMatchesSearch(");
    expect(tracker).toContain("sensitivity: \"base\", numeric: true");
    expect(tracker).toContain("is-search-hidden");
  });

  it("uses checklist tabs and product-history concept buttons", () => {
    expect(tracker).toContain('data-act="product-history"');
    expect(tracker).toContain("function openProductHistory(");
    expect(tracker).toContain("function effectiveStatus(");
    expect(tracker).toContain('data-act="item-tab"');
    expect(tracker).toContain('data-act="add-check"');
    expect(tracker).toContain("function addChecklistItem(");
    expect(tracker).toContain("UX cumplidas");
    expect(tracker).toContain("newIssue");
    expect(tracker).toContain('priorStatus !== "no_aplica"');
    expect(tracker).not.toContain("btn-status-main");
  });

  it("scroll-spies the main column at 15% from its top", () => {
    expect(tracker).toContain(".main-col");
    expect(tracker).toContain("overflow: auto");
    expect(tracker).toContain("function mainScrollEl(");
    expect(tracker).toContain("scroller.clientHeight * 0.15");
    expect(tracker).toContain('mainScroller.addEventListener("scroll", onScrollSpyScroll');
    expect(tracker).not.toMatch(/function scrollSpyTopOffset\(\)\s*\{\s*return 58;\s*\}/);
  });

  it("persists main-column scroll position in localStorage across reload", () => {
    expect(tracker).toContain("function scrollStorageKey(");
    expect(tracker).toContain("function readStoredScrollTop(");
    expect(tracker).toContain("function saveMainScroll(");
    expect(tracker).toContain('localStorage.setItem(scrollStorageKey()');
    expect(tracker).toContain("pendingScrollTop = readStoredScrollTop()");
    expect(tracker).toContain('window.addEventListener("pagehide", saveMainScroll)');
  });

  it("embeds API images into exports and builds PDF with native jsPDF (no html2canvas capture)", () => {
    expect(tracker).toContain("function embedImagesInPayload(");
    expect(tracker).toContain("function buildNativeJsPdf(");
    expect(tracker).toContain("async function buildNativeJsPdf(");
    expect(tracker).toContain('credentials: "include"');
    expect(tracker).toContain("pdf.save(base + \".pdf\")");
    expect(tracker).toContain("splitTextToSize");
    expect(tracker).not.toContain("function mountPdfCaptureHost(");
    expect(tracker).not.toContain("function inlineImagesForPdf(");
    expect(tracker).not.toContain("html2canvas(report");
    expect(tracker).not.toContain("translate(-120vw,-120vh)");
    expect(tracker).toContain("color-scheme: light !important");
  });

  it("stacks tracker columns through tablet landscape widths", () => {
    expect(tracker).toContain("@media (max-width: 90rem)");
    expect(tracker).toContain(".qa-pair { grid-template-columns: 1fr; }");
  });

  it("keeps optional severity sliders additive (no legacy backfill)", () => {
    expect(tracker).toContain("function parseSeverity(");
    expect(tracker).toContain("function renderSeverityControl(");
    expect(tracker).toContain("function applySeverityFromDom(");
    expect(tracker).toContain("severidadIncidencia");
    expect(tracker).toContain("severidadSolucion");
    expect(tracker).toContain('data-act="clear-severity"');
    expect(tracker).toContain("bindSeverityControl");
    expect(tracker).toContain("delete item[key]");
    expect(tracker).not.toMatch(/severidadIncidencia:\s*0/);
    expect(tracker).not.toMatch(/severidadIncidencia:\s*3/);
    expect(tracker).toContain('data-severity-set="${set ? "1" : "0"}"');
  });

  it("places severity on its own row under date and add-image", () => {
    expect(tracker).toContain("meta-stack");
    expect(tracker).toMatch(/<div class="meta-bar">[\s\S]*?meta-bar-time[\s\S]*?meta-bar-imgs[\s\S]*?<\/div>\s*\$\{renderSeverityControl/);
    expect(tracker).toContain("grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);");
  });

  it("reorders sections, groups and issues with adjacent up/down controls", () => {
    expect(tracker).toContain("function swapAdjacent(");
    expect(tracker).toContain("function moveSection(");
    expect(tracker).toContain("function moveGroup(");
    expect(tracker).toContain("function moveItem(");
    expect(tracker).toContain("function renderMoveButtons(");
    expect(tracker).toContain('data-act="move-section"');
    expect(tracker).toContain('data-act="move-group"');
    expect(tracker).toContain("padding: 1.25rem 1rem 1.25rem 1rem;");
    expect(tracker).toContain(".main-col { padding: 0.75rem 1rem 0.75rem 1rem; }");
    expect(tracker).toMatch(/\.issue-search-bar \{\s*display: flex;/);
    expect(tracker).toContain('data-act="copy-id"');
    expect(tracker).toContain('data-act="move-item"');
    expect(tracker.indexOf('data-act="copy-id"')).toBeLessThan(tracker.indexOf('data-act="move-item"'));
    expect(tracker).toContain("keyboard_arrow_up");
    expect(tracker).toContain("keyboard_arrow_down");
    expect(tracker).toContain('root.querySelectorAll(\'[data-act="move-section"]\')');
    expect(tracker).toContain('root.querySelectorAll(\'[data-act="move-group"]\')');
    expect(tracker).toContain('root.querySelectorAll(\'[data-act="move-item"]\')');
  });
});
