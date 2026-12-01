import type { StandardCell } from "./eoschool-grade3-standards-crosswalk";

const STOP = new Set(
  `a al como con de del el en entre esa ese esta este esto la las lo los mas
   para por que se sin su sus un una sobre desde cuando donde cada todo toda
   muy pero tambien no ni si hay son esta grade year years key stage marco
   grados`.split(/\s+/),
);

const FRAME =
  /^(?:en\s+)?(?:grade\s+\d+|years?\s+\d+(?:\s*[–-]\s*\d+)?|key\s+stage\s+\d+|el\s+marco\s+c3,\s+grados\s+[\d\s–-]+,|los\s+grados\s+[\d\s–-]+)\s+/i;

const ABSENCE =
  /\bno\s+(?:está|estan|están|es\b|son\b|pide|piden|se\s+nombra|queda|quedan|hay|está\s+nombrad|están\s+nombrad)\b|\bno\s+es\s+un\b|\bno\s+están\b|\bno\s+está\s+en\b/i;

export type PlaceView = {
  title: string;
  text: string;
  cell: StandardCell | null;
  empty: boolean;
  stars: number;
};

function plain(value: string): string {
  return value
    .toLowerCase()
    .normalize("NFD")
    .replace(/\p{M}/gu, "")
    .replace(/[^a-z0-9\s]/g, " ");
}

function words(value: string): Set<string> {
  return new Set(plain(value).split(/\s+/).filter((word) => word.length > 3 && !STOP.has(word)));
}

function signature(value: string): string {
  return [...words(value)].sort().join(" ");
}

/** Drop the grade label and any sentence that only says the skill is absent. */
export function requirementOf(text: string): string {
  const kept = text
    .replace(/\s+/g, " ")
    .trim()
    .split(/(?<=\.)\s+/)
    .map((part) => part.trim())
    .filter((part) => part && !ABSENCE.test(part))
    .join(" ")
    .replace(FRAME, "")
    .trim();
  if (!kept) return "";
  return kept.charAt(0).toUpperCase() + kept.slice(1);
}

/** A programme holds the skill when it states it directly, not as a nearby or earlier topic. */
export function holdsSkill(cell: StandardCell): boolean {
  return cell.fit === "directo" && requirementOf(cell.text).length > 0;
}

function novelEnough(base: string, clause: string): boolean {
  const foreign = words(clause);
  if (foreign.size === 0) return false;
  const known = words(base);
  let shared = 0;
  for (const word of foreign) if (known.has(word)) shared += 1;
  const novel = foreign.size - shared;
  return novel >= 2 && shared / foreign.size < 0.55;
}

function uniqueClauses(clauses: string[]): string[] {
  const kept: string[] = [];
  for (const clause of clauses) {
    const sign = signature(clause);
    if (!sign) continue;
    const duplicate = kept.some((previous) => {
      const prev = new Set(signature(previous).split(" "));
      const next = new Set(sign.split(" "));
      let shared = 0;
      for (const word of next) if (prev.has(word)) shared += 1;
      const union = new Set([...prev, ...next]).size;
      return union > 0 && shared / union >= 0.7;
    });
    if (!duplicate) kept.push(clause.endsWith(".") ? clause : `${clause}.`);
  }
  return kept;
}

/** Extra demands a directo cell states beyond the Venezuela learning. */
export function additionsTo(learning: string, cells: StandardCell[]): string[] {
  const found: string[] = [];
  let acc = learning;
  for (const cell of cells) {
    if (!holdsSkill(cell)) continue;
    const clause = requirementOf(cell.text);
    if (!novelEnough(acc, clause)) continue;
    found.push(clause);
    acc = `${acc} ${clause}`;
  }
  return uniqueClauses(found);
}

export function homeschoolDecision(learning: string, cells: StandardCell[], gap: boolean): string {
  if (gap) return uniqueClauses(cells.filter(holdsSkill).map((cell) => requirementOf(cell.text))).join(" ");
  const extras = additionsTo(learning, cells);
  if (!extras.length) return learning;
  const base = learning.trim().replace(/[.。…]+$/, "");
  const tail = extras
    .map((extra) => {
      const sentence = extra.replace(/[.。]\s*$/, "");
      return sentence.charAt(0).toLowerCase() + sentence.slice(1);
    })
    .join("; ");
  return `${base}. Además, ${tail}.`;
}

export function placesForRow(
  learning: string,
  cells: { us: StandardCell; uk: StandardCell; au: StandardCell },
  stars: { vzla: number; us: number; uk: number; au: number },
  gap: boolean,
): PlaceView[] {
  const foreignCells = [cells.us, cells.uk, cells.au];
  const ours = homeschoolDecision(learning, foreignCells, gap);
  const added = !gap && ours !== learning;
  const oursStars = !ours ? 0 : gap || added ? 5 : stars.vzla;
  const foreign = (
    [
      ["Estados Unidos", cells.us, stars.us],
      ["Inglaterra", cells.uk, stars.uk],
      ["Australia", cells.au, stars.au],
    ] as const
  ).map(([title, cell, count]) => {
    const empty = gap && !holdsSkill(cell);
    return {
      title,
      text: empty ? "" : cell.text,
      cell: empty ? null : cell,
      empty,
      stars: empty ? 0 : count,
    };
  });
  return [
    {
      title: "Venezuela",
      text: gap ? "" : learning,
      cell: null,
      empty: gap,
      stars: gap ? 0 : stars.vzla,
    },
    ...foreign,
    {
      title: "Homeschool Venezuela",
      text: ours,
      cell: null,
      empty: !ours,
      stars: oursStars,
    },
  ];
}
