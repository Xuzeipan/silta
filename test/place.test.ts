import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { placeFloatBox } from "../src/place.ts";

const bounds = { left: 16, top: 60, right: 1424, bottom: 800 };

describe("float placement", () => {
  it("defaults to just below the selection", () => {
    const pos = placeFloatBox({
      selection: { left: 200, top: 200, right: 480, bottom: 222 },
      nextLine: null,
      width: 420,
      height: 160,
      bounds,
    });
    assert.equal(pos.left, 200);
    assert.equal(pos.top, 232);
  });

  it("moves above when below would cover the next line", () => {
    const pos = placeFloatBox({
      selection: { left: 180, top: 400, right: 520, bottom: 422 },
      nextLine: { left: 80, top: 422, right: 900, bottom: 444 },
      width: 420,
      height: 180,
      bounds,
    });
    assert.equal(pos.left, 180);
    assert.equal(pos.top, 210);
    assert.ok(pos.top + 180 <= 422);
  });

  it("stays above a long log instead of jumping to the far corner", () => {
    const pos = placeFloatBox({
      selection: { left: 220, top: 640, right: 1100, bottom: 760 },
      nextLine: null,
      width: 640,
      height: 360,
      bounds,
    });
    assert.equal(pos.left, 220);
    assert.equal(pos.top, 270);
    assert.ok(pos.left < 400);
  });

  it("uses the side when above leaves the screen and below covers the next line", () => {
    const pos = placeFloatBox({
      selection: { left: 80, top: 200, right: 280, bottom: 220 },
      nextLine: { left: 40, top: 220, right: 700, bottom: 242 },
      width: 200,
      height: 140,
      bounds,
    });
    assert.equal(pos.left, 290);
    assert.equal(pos.top, 70);
  });
});
