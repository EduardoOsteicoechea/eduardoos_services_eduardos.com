import { describe, expect, it } from "vitest";
import { GRADE3_PROGRAM_GAPS } from "./eoschool-grade3-gaps";
import { GRADE3_STANDARDS_CROSSWALK } from "./eoschool-grade3-standards-crosswalk";
import { homeschoolDecision, placesForRow } from "./eoschool-grade3-decision";
import { foreignStars, venezuelaStars } from "./eoschool-grade3-standards-score";

const rows = GRADE3_STANDARDS_CROSSWALK.areas.flatMap((area) => area.rows);

describe("homeschool programme decision", () => {
  it("keeps the Venezuela learning when the other programmes do not add a demand", () => {
    const row = rows.find((item) => [item.us, item.uk, item.au].every((cell) => cell.fit === "nacional" || cell.fit === "anterior"));
    expect(row).toBeTruthy();
    expect(homeschoolDecision(row!.learning, [row!.us, row!.uk, row!.au], false)).toBe(row!.learning);
  });

  it("starts from the whole Venezuela learning and appends a direct extra demand", () => {
    const row = rows[0];
    const decision = homeschoolDecision(row.learning, [row.us, row.uk, row.au], false);
    expect(decision.startsWith(row.learning.replace(/\.\s*$/, ""))).toBe(true);
    expect(decision).toContain("Además");
    expect(decision.toLowerCase()).toContain("pasos");
  });

  it("gives a gap row to Homeschool Venezuela and leaves out programmes that do not state it", () => {
    const row = GRADE3_PROGRAM_GAPS.areas.flatMap((area) => area.rows).find((item) => item.unitTitle === "Perímetro");
    expect(row).toBeTruthy();
    const places = placesForRow(
      row!.unitTitle,
      row!,
      {
        vzla: 0,
        us: foreignStars(row!.us),
        uk: foreignStars(row!.uk),
        au: foreignStars(row!.au),
      },
      true,
    );
    expect(places.map((place) => place.title)).toEqual([
      "Venezuela",
      "Estados Unidos",
      "Inglaterra",
      "Australia",
      "Homeschool Venezuela",
    ]);
    expect(places[0].empty).toBe(true);
    expect(places[1].empty).toBe(false);
    expect(places[1].text.toLowerCase()).toContain("perímetro");
    expect(places[2].empty).toBe(false);
    expect(places[3].empty).toBe(true);
    expect(places[4].empty).toBe(false);
    expect(places[4].text.toLowerCase()).toContain("perímetro");
    expect(places[4].text.toLowerCase()).not.toContain("no está");
    expect(venezuelaStars(row!.us, row!.uk, row!.au)).toBeGreaterThan(0);
  });
});
