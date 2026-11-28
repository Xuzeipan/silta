import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { concealedBody, keptEnglish, localErrorBody, sources } from "../src/fixtures.ts";
import { createInitialState, reducer } from "../src/reducer.ts";
import type { State } from "../src/types.ts";

function start(): State {
  return createInitialState("dark");
}

describe("shortcut", () => {
  it("gives a short term only a brief gloss and copies the English", () => {
    const next = reducer(start(), { type: "shortcut" });
    assert.equal(next.sampleId, "term");
    assert.equal(next.float?.kind, "brief");
    assert.equal(next.float?.source, sources.term);
    assert.equal(next.float?.body, "操作在规定时限内没有完成。");
    assert.ok(next.float && next.float.body.length <= 24);
    assert.equal(next.float?.modeMarker, "local");
    assert.equal(next.clipboard[0]?.text, sources.term);
    assert.equal(next.clipboard[0]?.concealed, false);
    assert.ok(next.clipboard.some((item) => item.concealed));
  });

  it("translates one log line and keeps function names and error keywords in English", () => {
    let state = reducer(start(), { type: "select", sampleId: "logline" });
    state = reducer(state, { type: "shortcut" });
    assert.equal(state.float?.kind, "full");
    assert.equal(state.float?.title, "全文翻译");
    assert.equal(state.float?.source, sources.logline);
    for (const token of keptEnglish.logline) {
      assert.ok(state.float?.body.includes(token), token);
    }
    assert.equal(state.clipboard[0]?.text, sources.logline);
  });

  it("translates a longer log in full and keeps English keywords", () => {
    let state = reducer(start(), { type: "select", sampleId: "paragraph" });
    state = reducer(state, { type: "shortcut" });
    assert.equal(state.float?.kind, "full");
    assert.equal(state.float?.source, sources.paragraph);
    for (const token of keptEnglish.paragraph) {
      assert.ok(state.float?.body.includes(token), token);
    }
    assert.match(state.float?.body ?? "", /订单服务结账失败/);
    assert.equal(state.clipboard[0]?.text, sources.paragraph);
  });

  it("skips concealed clipboard content and does not copy a secret", () => {
    let state = reducer(start(), { type: "select", sampleId: "concealed" });
    const before = state.clipboard.map((item) => item.text);
    state = reducer(state, { type: "shortcut" });
    assert.equal(state.float?.kind, "concealed");
    assert.equal(state.float?.body, concealedBody);
    assert.match(state.float?.body ?? "", /不会翻译/);
    assert.deepEqual(
      state.clipboard.map((item) => item.text),
      before,
    );
    assert.equal(JSON.stringify(state).includes("password"), false);
    assert.equal(state.mode, "local");
  });

  it("uses the same gloss online, with an online marker", () => {
    let state = reducer(start(), { type: "set-mode", mode: "online" });
    state = reducer(state, { type: "shortcut" });
    assert.equal(state.mode, "online");
    assert.equal(state.float?.kind, "brief");
    assert.equal(state.float?.body, "操作在规定时限内没有完成。");
    assert.equal(state.float?.modeMarker, "online");
    assert.equal(state.float?.provenance, "在线");
    assert.doesNotMatch(JSON.stringify(state.float), /本地/);
  });
});

describe("mode and local failure", () => {
  it("relabels every channel marker to the mode in use", () => {
    let state = reducer(start(), { type: "shortcut" });
    const body = state.float?.body;
    state = reducer(state, { type: "set-mode", mode: "online" });
    assert.equal(state.mode, "online");
    assert.equal(state.float?.modeMarker, "online");
    assert.equal(state.float?.provenance, "在线");
    assert.equal(state.float?.body, body);
    assert.doesNotMatch(JSON.stringify(state.float), /本地/);
  });

  it("drops local failure wording when the mode becomes online", () => {
    let state = reducer(start(), { type: "simulate-local-failure" });
    state = reducer(state, { type: "set-mode", mode: "online" });
    assert.equal(state.mode, "online");
    assert.equal(state.float?.provenance, "在线");
    assert.doesNotMatch(JSON.stringify(state.float), /本地/);
  });

  it("shows a local error in place and does not fall back online", () => {
    let state = reducer(start(), { type: "shortcut" });
    state = reducer(state, { type: "simulate-local-failure" });
    assert.equal(state.mode, "local");
    assert.equal(state.float?.kind, "local-error");
    assert.equal(state.float?.modeMarker, "local");
    assert.equal(state.float?.body, localErrorBody);
    assert.match(state.float?.body ?? "", /没有改用在线接口/);
    assert.doesNotMatch(state.float?.body ?? "", /订单服务|操作在规定时限/);
    assert.match(state.float?.provenance ?? "", /本地/);
    assert.doesNotMatch(state.float?.provenance ?? "", /OpenAI/);
  });

  it("ignores the local failure control while online", () => {
    let state = reducer(start(), { type: "set-mode", mode: "online" });
    state = reducer(state, { type: "shortcut" });
    const body = state.float?.body;
    state = reducer(state, { type: "simulate-local-failure" });
    assert.equal(state.mode, "online");
    assert.equal(state.float?.kind, "brief");
    assert.equal(state.float?.body, body);
    assert.match(state.dockNote, /没有切换模式/);
    assert.match(state.dockNote, /没有显示在线结果/);
  });

  it("dismisses the float and leaves mode and selection alone", () => {
    let state = reducer(start(), { type: "select", sampleId: "paragraph" });
    state = reducer(state, { type: "shortcut" });
    state = reducer(state, { type: "dismiss" });
    assert.equal(state.float, null);
    assert.equal(state.mode, "local");
    assert.equal(state.sampleId, "paragraph");
    assert.equal(state.clipboard[0]?.text, sources.paragraph);
  });
});

describe("settings", () => {
  it("rejects key-like input and does not keep it", () => {
    const state = reducer(start(), {
      type: "edit-online-base-url",
      value: "sk-example",
    });
    assert.equal(state.onlineBaseUrl, "");
    assert.match(state.settingsError, /不接受密钥/);
  });

  it("rejects credentials embedded in a URL", () => {
    const state = reducer(start(), {
      type: "edit-local-endpoint",
      value: "http://user:s3cret@127.0.0.1:11434",
    });
    assert.equal(state.localEndpoint, "");
    assert.match(state.settingsError, /不接受密钥/);
  });
});

