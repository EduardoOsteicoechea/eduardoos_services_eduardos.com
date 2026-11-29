import { describe, expect, it } from "vitest";
import {
  HOMEWORK_GUTTER,
  HOMEWORK_MARGIN,
  HOMEWORK_PAGE_H,
  HOMEWORK_PAGE_W,
  clipStroke,
  homeworkColumns,
  homeworkInkAllowed,
  inkSvg,
  inkSvgFromLayers,
  layersFromInk,
  pathsFromInk,
} from "./eoschool-homework-sheet";

describe("homework sheet geometry", () => {
  it("keeps ink inside the two columns and out of the 1 cm margin and 2 cm center", () => {
    const [left, right] = homeworkColumns();
    expect(left.x).toBe(HOMEWORK_MARGIN);
    expect(left.y).toBe(HOMEWORK_MARGIN);
    expect(right.x - (left.x + left.w)).toBeCloseTo(HOMEWORK_GUTTER, 5);
    expect(left.x + left.w + HOMEWORK_GUTTER + right.w).toBeCloseTo(HOMEWORK_PAGE_W - HOMEWORK_MARGIN, 5);
    expect(left.y + left.h).toBeCloseTo(HOMEWORK_PAGE_H - HOMEWORK_MARGIN, 5);

    expect(homeworkInkAllowed(left.x + 1, left.y + 1)).toBe(true);
    expect(homeworkInkAllowed(right.x + right.w, right.y + right.h)).toBe(true);
    expect(homeworkInkAllowed(5, 100)).toBe(false);
    expect(homeworkInkAllowed(left.x + 1, 5)).toBe(false);
    expect(homeworkInkAllowed(left.x + 1, HOMEWORK_PAGE_H - 5)).toBe(false);
    expect(homeworkInkAllowed(left.x + left.w + HOMEWORK_GUTTER / 2, 100)).toBe(false);
  });

  it("splits a stroke that crosses the center gap", () => {
    const [left, right] = homeworkColumns();
    const runs = clipStroke([
      { x: left.x + 10, y: 80 },
      { x: left.x + 20, y: 80 },
      { x: left.x + left.w + 5, y: 80 },
      { x: right.x + 10, y: 90 },
      { x: right.x + 20, y: 90 },
    ]);
    expect(runs).toHaveLength(2);
    expect(runs[0].every((point) => homeworkInkAllowed(point.x, point.y))).toBe(true);
    expect(runs[1].every((point) => homeworkInkAllowed(point.x, point.y))).toBe(true);
  });

  it("round-trips the ink svg", () => {
    const [left] = homeworkColumns();
    const points = [
      { x: left.x + 4, y: left.y + 8 },
      { x: left.x + 12, y: left.y + 9 },
    ];
    const saved = inkSvg([{ d: `M ${points[0].x.toFixed(2)} ${points[0].y.toFixed(2)} L ${points[1].x.toFixed(2)} ${points[1].y.toFixed(2)}`, width: 0.45, points }]);
    const loaded = pathsFromInk(saved);
    expect(loaded).toHaveLength(1);
    expect(loaded[0].points[0].x).toBeCloseTo(points[0].x, 2);
    expect(loaded[0].points[1].y).toBeCloseTo(points[1].y, 2);
    expect(pathsFromInk(`<svg><path d="M 1 1 L 2 2"/><script></script></svg>`)).toHaveLength(1);
  });

  it("keeps L1 L2 and L3 in separate groups", () => {
    const [left] = homeworkColumns();
    const point = { x: left.x + 6, y: left.y + 6 };
    const path = { d: pathD(point), width: 0.45, points: [point, { x: point.x + 4, y: point.y }] };
    const saved = inkSvgFromLayers({
      original: [path],
      translation1: [],
      translation2: [{ ...path, d: pathD({ x: point.x + 8, y: point.y + 8 }) }],
    });
    const loaded = layersFromInk(saved);
    expect(loaded.original).toHaveLength(1);
    expect(loaded.translation1).toHaveLength(0);
    expect(loaded.translation2).toHaveLength(1);
    expect(saved).toContain('data-layer="original"');
    expect(saved).toContain('data-layer="translation2"');
  });
});

function pathD(point: { x: number; y: number }): string {
  return `M ${point.x.toFixed(2)} ${point.y.toFixed(2)} L ${(point.x + 4).toFixed(2)} ${(point.y + 4).toFixed(2)}`;
}
