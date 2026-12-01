import "./support/dom";
import { afterEach, expect, test } from "bun:test";
import { create, toJsonString, type MessageInitShape } from "@bufbuild/protobuf";
import { boot } from "../src/app";
import type { Session } from "../src/session";
import { ServerFrameSchema } from "../../contract/gen/ts/vtt/v1/commands_pb";
import { ActorKind, type EnvelopeSchema } from "../../contract/gen/ts/vtt/v1/events_pb";
import { record } from "./support/ceiling";
import { DERIVED_READ_LIMIT_MS } from "../src/metadata";

// SPEC-022: a window's reads of /api/derived for the actor its panel draws.

type FrameInit = NonNullable<MessageInitShape<typeof ServerFrameSchema>["frame"]>;
type Payload = NonNullable<MessageInitShape<typeof EnvelopeSchema>["payload"]>;
type Role = "dm" | "player" | "agent" | "spectator";

class FakeSocket {
  static all: FakeSocket[] = [];
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSING = 2;
  static readonly CLOSED = 3;
  readonly CONNECTING = 0;
  readonly OPEN = 1;
  readonly CLOSING = 2;
  readonly CLOSED = 3;
  readyState = 0;
  onopen: ((e: Event) => void) | null = null;
  onmessage: ((e: MessageEvent) => void) | null = null;
  onclose: ((e: CloseEvent) => void) | null = null;
  onerror: ((e: Event) => void) | null = null;
  private listeners = new Map<string, Array<(e: Event) => void>>();
  constructor(readonly url: string) {
    FakeSocket.all.push(this);
    setTimeout(() => {
      this.readyState = 1;
      this.fire("open", new Event("open"));
    }, 0);
  }
  addEventListener(type: string, fn: (e: Event) => void): void {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), fn]);
  }
  removeEventListener(type: string, fn: (e: Event) => void): void {
    this.listeners.set(type, (this.listeners.get(type) ?? []).filter((f) => f !== fn));
  }
  send(_data: string): void {}
  close(): void {
    this.readyState = 3;
  }
  deliver(frame: FrameInit): void {
    const text = toJsonString(ServerFrameSchema, create(ServerFrameSchema, { frame }));
    this.fire("message", new MessageEvent("message", { data: text }));
  }
  private fire(type: string, e: Event): void {
    const h = (this as unknown as Record<string, unknown>)["on" + type];
    if (typeof h === "function") (h as (e: Event) => void)(e);
    for (const fn of this.listeners.get(type) ?? []) fn(e);
  }
}

/** One GET /api/derived the window issued, held until the test settles it. */
interface Read {
  actor: string;
  settled: boolean;
  /** Answer a total for `uniform` with one part, about `about` or the actor asked for. */
  total(n: number, about?: string): void;
  absent(): void;
  fail(status?: number): void;
  drop(): void;
  /** Answer 200 with `derived` as the list, whatever it holds. */
  raw(derived: unknown): void;
  /** The signal the window sent the request with, if any. */
  signal: AbortSignal | undefined;
}

const realFetch = globalThis.fetch;
const realWS = globalThis.WebSocket;
const realTimeout = AbortSignal.timeout;
let session: Session | null = null;

afterEach(() => {
  session?.close();
  session = null;
  globalThis.fetch = realFetch;
  globalThis.WebSocket = realWS;
  AbortSignal.timeout = realTimeout;
  FakeSocket.all = [];
  localStorage.clear();
  sessionStorage.clear();
  document.body.innerHTML = "";
});

async function flush(): Promise<void> {
  for (let i = 0; i < 12; i++) await new Promise((r) => setTimeout(r, 0));
}

const RULESET = {
  id: "qa-rules", name: "QA rules", abilities: [], conditions: [], resources: ["tango"],
  properties: [
    { key: "alfa", type: "number", name: "Alfa", description: "" },
    { key: "tango", type: "resource", name: "Tango", description: "" },
    { key: "uniform", type: "derived", name: "Uniform", description: "Reads the sheet.", parts: [{ name: "Carried", expression: "sum(mike, quebec)" }] },
  ],
  places: [
    { key: "mike", name: "Mike", description: "", forms: ["zulu"], abilities: false, copies: true, states: [] },
    { key: "kilo", name: "Kilo", description: "", forms: ["zulu"], abilities: false, copies: true, states: [] },
  ],
};

interface Table {
  root: HTMLElement;
  reads: Read[];
  pending(): Read[];
  /** Deliver one event about the log now held. */
  event(payload: Payload): void;
  /** Tell a player's window it now follows `actorId`, and send that log from its start. */
  follow(actorId: string): void;
  /** The derived rows the panel draws: each total's text, then each part's. */
  rows(): string[][];
  /** The plain values the panel draws. */
  held(): string[];
  heading(): string;
  chip(name: string): HTMLButtonElement;
}

const ref = (entryId: string, place: string) => ({ entryId, place, state: "" });

/** Boot a window of `role` over a1 Lera and a2 Bram, both controlled by its participant. */
async function openTable(role: Role): Promise<Table> {
  localStorage.setItem("vtt.token", "qa-token");
  const reads: Read[] = [];
  globalThis.WebSocket = FakeSocket as unknown as typeof WebSocket;
  globalThis.fetch = ((input: RequestInfo | URL, init?: RequestInit) => {
    const u = typeof input === "string" ? input : input instanceof URL ? input.href : input.url;
    const [path, query = ""] = u.replace(/^[a-z]+:\/\/[^/]*/, "").replace(/^null/, "").split("?");
    if (path === "/api/me") return Promise.resolve(new Response(JSON.stringify({ participantId: "p1", name: "Pat", role })));
    if (path === "/api/ruleset") return Promise.resolve(new Response(JSON.stringify(RULESET)));
    if (path === "/api/adventures") return Promise.resolve(new Response(JSON.stringify({ adventures: [] })));
    if (path === "/api/maps") return Promise.resolve(new Response(JSON.stringify({ maps: [], cellPx: 64 })));
    if (path === "/api/derived") {
      const actor = new URLSearchParams(query).get("actor") ?? "";
      return new Promise<Response>((resolve, reject) => {
        const settle = (r: Response) => {
          read.settled = true;
          resolve(r);
        };
        const read: Read = {
          actor,
          settled: false,
          signal: init?.signal ?? undefined,
          raw: (derived) => settle(new Response(JSON.stringify({ actor, derived }))),
          total: (n, about = actor) => settle(new Response(JSON.stringify({
            actor: about, derived: [{ key: "uniform", total: n, parts: [{ name: "Carried", value: n }] }],
          }))),
          absent: () => settle(new Response(JSON.stringify({
            actor, derived: [{ key: "uniform", why: "the sheet holds no \"alfa\"", missing: "alfa" }],
          }))),
          fail: (status = 500) => settle(new Response("unavailable", { status })),
          drop: () => {
            read.settled = true;
            reject(new TypeError("network down"));
          },
        };
        init?.signal?.addEventListener("abort", () => {
          read.settled = true;
          reject(new DOMException("The operation timed out.", "TimeoutError"));
        });
        record(reads, read);
      });
    }
    return Promise.resolve(new Response("not found", { status: 404 }));
  }) as typeof fetch;

  document.body.innerHTML = '<div id="app"></div>';
  const root = document.getElementById("app") as HTMLElement;
  session = boot(root);
  await flush();
  const ws = FakeSocket.all[0];
  if (!ws) throw new Error("boot opened no socket");

  let seq = 0n;
  const event = (payload: Payload): void => {
    seq += 1n;
    ws.deliver({ case: "event", value: { eventId: `e-${seq}`, sequence: seq, payload } });
  };
  const replay = (): void => {
    seq = 0n;
    for (const [actorId, name] of [["a1", "Lera"], ["a2", "Bram"]] as const) {
      event({ case: "actorAdded", value: { actor: {
        actorId, name, attributes: { alfa: 3 }, resources: { tango: { current: 5, max: 5 } },
        references: { r1: ref("echo", "mike") },
      } } });
      event({ case: "actorControlGranted", value: { actorId, participantId: "p1", kind: ActorKind.PARTY_MEMBER } });
    }
  };
  const party = [{ actorId: "a1", name: "Lera", abilityIds: [] }, { actorId: "a2", name: "Bram", abilityIds: [] }];

  ws.deliver({ case: "catchUpHead", value: { headSequence: 0n } });
  ws.deliver({ case: "presenceSnapshot", value: { present: [] } });
  if (role === "player" || role === "spectator") ws.deliver({ case: "viewpointChanged", value: { actorId: "a1" } });
  replay();
  ws.deliver({ case: "watchableChanged", value: { actors: party, controlsNoPartyMember: false } });
  await flush();

  const panel = () => root.querySelector("section.player");
  return {
    root,
    reads,
    pending: () => reads.filter((r) => !r.settled),
    event,
    follow(actorId) {
      ws.deliver({ case: "viewpointChanged", value: { actorId } });
      replay();
    },
    rows: () => Array.from(panel()?.querySelectorAll(".value.derived") ?? [], (v) => Array.from(v.children, (c) => c.textContent ?? "")),
    held: () => Array.from(panel()?.querySelectorAll(".value:not(.derived)") ?? [], (v) => v.textContent ?? ""),
    heading: () => panel()?.querySelector("h2")?.textContent ?? "",
    chip(name) {
      const b = Array.from(panel()?.querySelectorAll("button.chip") ?? []).find((x) => x.textContent === name);
      if (!b) throw new Error(`the panel draws no chip ${name}`);
      return b as HTMLButtonElement;
    },
  };
}

const row = (n: number): string[][] => [[`Uniform ${n}`, `Carried ${n}`]];

/** Settle every read but the last as failed, and answer the last with a total. */
async function answerNewest(t: Table, n: number): Promise<void> {
  const open = t.pending();
  for (const r of open.slice(0, -1)) r.fail();
  open.at(-1)!.total(n);
  await flush();
}

// VTT-1196
test("the panel reads derived values again when a reference moves", async () => {
  const t = await openTable("player");
  expect(t.heading()).toBe("Lera");
  expect(t.reads.map((r) => r.actor)).toEqual(["a1"]);
  expect(t.rows()).toEqual([]);
  await answerNewest(t, 4);
  expect(t.rows()).toEqual(row(4));
  expect(t.pending()).toHaveLength(0);

  const changes: Array<[string, Payload]> = [
    ["added", { case: "referenceAdded", value: { actorId: "a1", referenceId: "r2", reference: ref("foxtrot", "mike") } }],
    ["moved to another place", { case: "referenceChanged", value: { actorId: "a1", referenceId: "r2", place: "kilo", state: "" } }],
    ["removed", { case: "referenceRemoved", value: { actorId: "a1", referenceId: "r2" } }],
    ["a resource changed", { case: "resourceChanged", value: { actorId: "a1", resource: "tango", delta: -2, newValue: 3 } }],
  ];
  let n = 4;
  for (const [what, payload] of changes) {
    const before = t.reads.length;
    t.event(payload);
    await flush();
    expect({ what, issued: t.reads.length - before, about: t.reads.at(-1)!.actor }).toEqual({ what, issued: 1, about: "a1" });
    expect({ what, rows: t.rows() }).toEqual({ what, rows: [] });
    n += 3;
    await answerNewest(t, n);
    expect({ what, rows: t.rows() }).toEqual({ what, rows: row(n) });
  }
  expect(t.held()).toEqual(["Alfa 3", "Tango 3/5"]);
});

// VTT-1196
test("the panel issues no read for an event that leaves the drawn actor's sheet as it was", async () => {
  const t = await openTable("player");
  await answerNewest(t, 4);
  const before = t.reads.length;

  t.event({ case: "referenceAdded", value: { actorId: "a2", referenceId: "r2", reference: ref("foxtrot", "mike") } });
  t.event({ case: "resourceChanged", value: { actorId: "a2", resource: "tango", delta: -1, newValue: 4 } });
  t.event({ case: "narrationAdded", value: { text: "Rain." } });
  await flush();
  expect(t.reads).toHaveLength(before);
  expect(t.rows()).toEqual(row(4));
});

// VTT-1197
test("a failed or older read draws no derived row", async () => {
  const t = await openTable("player");
  await answerNewest(t, 4);
  expect(t.rows()).toEqual(row(4));

  t.event({ case: "referenceAdded", value: { actorId: "a1", referenceId: "r2", reference: ref("foxtrot", "mike") } });
  await flush();
  const older = t.pending();
  expect(older).toHaveLength(1);
  expect(t.rows()).toEqual([]);
  t.event({ case: "referenceChanged", value: { actorId: "a1", referenceId: "r2", place: "kilo", state: "" } });
  await flush();
  expect(t.pending()).toEqual(older);

  older[0]!.total(9);
  await flush();
  expect(t.rows()).toEqual([]);
  const newest = t.pending();
  expect(newest.map((r) => r.actor)).toEqual(["a1"]);
  newest[0]!.total(6);
  await flush();
  expect(t.rows()).toEqual(row(6));
  expect(t.held()).toEqual(["Alfa 3", "Tango 5/5"]);

  t.event({ case: "resourceChanged", value: { actorId: "a1", resource: "tango", delta: -1, newValue: 4 } });
  await flush();
  await answerNewest(t, 7);
  expect(t.rows()).toEqual(row(7));

  for (const fail of [(r: Read) => r.fail(500), (r: Read) => r.fail(404), (r: Read) => r.drop(), (r: Read) => r.total(9, "a2")]) {
    t.event({ case: "resourceChanged", value: { actorId: "a1", resource: "tango", delta: 1, newValue: 5 } });
    await flush();
    expect(t.pending()).toHaveLength(1);
    await answerNewest(t, 7);
    expect(t.rows()).toEqual(row(7));

    t.event({ case: "resourceChanged", value: { actorId: "a1", resource: "tango", delta: -1, newValue: 4 } });
    await flush();
    expect(t.pending()).toHaveLength(1);
    const before = t.reads.length;
    fail(t.pending()[0]!);
    await flush();
    expect(t.rows()).toEqual([]);
    expect(t.held()).toEqual(["Alfa 3", "Tango 4/5"]);
    expect(t.pending()).toHaveLength(0);

    t.event({ case: "narrationAdded", value: { text: "Rain." } });
    await flush();
    expect(t.rows()).toEqual([]);
    expect(t.reads).toHaveLength(before);
  }
});

// VTT-1195
test("the panel draws no row for a derived value the read answers as absent", async () => {
  const t = await openTable("player");
  await answerNewest(t, 4);
  t.event({ case: "resourceChanged", value: { actorId: "a1", resource: "tango", delta: -1, newValue: 4 } });
  await flush();
  t.pending()[0]!.absent();
  await flush();
  expect(t.rows()).toEqual([]);
  expect(t.held()).toEqual(["Alfa 3", "Tango 4/5"]);
});

test("switching the drawn actor never shows the old actor's values", async () => {
  const t = await openTable("player");
  await answerNewest(t, 4);
  expect(t.rows()).toEqual(row(4));

  t.follow("a2");
  await flush();
  expect(t.heading()).toBe("Bram");
  expect(t.rows()).toEqual([]);
  expect(t.pending().map((r) => r.actor)).toEqual(["a2"]);
  await answerNewest(t, 8);
  expect(t.rows()).toEqual(row(8));

  t.event({ case: "resourceChanged", value: { actorId: "a2", resource: "tango", delta: -1, newValue: 4 } });
  await flush();
  const forBram = t.pending();
  expect(forBram.map((r) => r.actor)).toEqual(["a2"]);
  const before = t.reads.length;
  t.follow("a1");
  await flush();
  expect(t.heading()).toBe("Lera");
  expect(t.rows()).toEqual([]);
  expect(t.reads).toHaveLength(before);
  forBram[0]!.total(8);
  await flush();
  expect(t.rows()).toEqual([]);
  expect(t.reads.slice(before).map((r) => r.actor)).toEqual(["a1"]);
  t.pending()[0]!.total(4);
  await flush();
  expect(t.rows()).toEqual(row(4));
  expect(t.reads).toHaveLength(before + 1);
});

for (const role of ["dm", "agent"] as const) {
  test(`${role === "agent" ? "an" : "a"} ${role} selecting an actor in the panel reads that actor's derived values and never shows the other's`, async () => {
    const t = await openTable(role);
    expect(t.heading()).toBe("Lera");
    expect(t.reads.map((r) => r.actor)).toEqual(["a1"]);
    await answerNewest(t, 4);
    expect(t.rows()).toEqual(row(4));

    t.chip("Bram").click();
    await flush();
    expect(t.heading()).toBe("Bram");
    expect(t.rows()).toEqual([]);
    expect(t.pending().map((r) => r.actor)).toEqual(["a2"]);
    t.chip("Lera").click();
    await flush();
    expect(t.reads.map((r) => r.actor)).toEqual(["a1", "a2"]);
    t.pending()[0]!.total(8);
    await flush();
    expect(t.rows()).toEqual([]);
    expect(t.reads.map((r) => r.actor)).toEqual(["a1", "a2", "a1"]);
    t.pending()[0]!.total(4);
    await flush();
    expect(t.rows()).toEqual(row(4));
    expect(t.reads).toHaveLength(3);
  });
}

/** Lower a1's tango by one, n times from `from`, while whatever read is in flight stays held. */
async function burst(t: Table, n: number, from = 5): Promise<void> {
  for (let i = 1; i <= n; i++) {
    t.event({ case: "resourceChanged", value: { actorId: "a1", resource: "tango", delta: -1, newValue: from - i } });
    await flush();
  }
}

async function heldThroughABurst(first: "answers" | "fails"): Promise<void> {
  const t = await openTable("player");
  expect(t.reads.map((r) => r.actor)).toEqual(["a1"]);
  await answerNewest(t, 4);

  await burst(t, 4);
  expect(t.reads.map((r) => r.actor)).toEqual(["a1", "a1"]);
  expect(t.held()).toEqual(["Alfa 3", "Tango 1/5"]);
  expect(t.rows()).toEqual([]);

  const stale = t.pending()[0]!;
  if (first === "answers") stale.total(9);
  else stale.fail();
  await flush();
  expect(t.rows()).toEqual([]);
  expect(t.reads.map((r) => r.actor)).toEqual(["a1", "a1", "a1"]);
  expect(t.pending()).toHaveLength(1);

  t.pending()[0]!.total(6);
  await flush();
  expect(t.rows()).toEqual(row(6));
  expect(t.reads).toHaveLength(3);
  expect(t.pending()).toHaveLength(0);
}

// VTT-1196 VTT-1197
test("a burst of changes while one read is held issues one read, then one more for the last sheet once the first answers", () => heldThroughABurst("answers"));

// VTT-1196 VTT-1197
test("a burst of changes while one read is held issues one read, then one more for the last sheet once the first fails", () => heldThroughABurst("fails"));

// VTT-1196 VTT-1197
test("each read that settles stale is followed by one read for the sheet as it then stands", async () => {
  const t = await openTable("player");
  await burst(t, 3);
  expect(t.reads).toHaveLength(1);
  t.pending()[0]!.total(9);
  await flush();
  expect(t.rows()).toEqual([]);
  expect(t.reads).toHaveLength(2);
  await burst(t, 1, 2);
  expect(t.reads).toHaveLength(2);
  t.pending()[0]!.fail();
  await flush();
  expect(t.rows()).toEqual([]);
  expect(t.reads).toHaveLength(3);
  t.pending()[0]!.total(2);
  await flush();
  expect(t.rows()).toEqual(row(2));
  expect(t.reads).toHaveLength(3);
});

// VTT-1197 VTT-1219
test("a read held while the sheet changes and returns to what it was is dropped, and one more read is drawn", async () => {
  const t = await openTable("player");
  await answerNewest(t, 4);
  t.event({ case: "resourceChanged", value: { actorId: "a1", resource: "tango", delta: -1, newValue: 4 } });
  await flush();
  const before = t.reads.length;
  const held = t.pending();
  expect(held).toHaveLength(1);
  t.event({ case: "resourceChanged", value: { actorId: "a1", resource: "tango", delta: -1, newValue: 3 } });
  await flush();
  t.event({ case: "resourceChanged", value: { actorId: "a1", resource: "tango", delta: 1, newValue: 4 } });
  await flush();
  expect(t.held()).toEqual(["Alfa 3", "Tango 4/5"]);
  expect(t.rows()).toEqual([]);
  expect(t.reads).toHaveLength(before);

  held[0]!.total(99);
  await flush();
  expect(t.rows()).toEqual([]);
  expect(t.reads.slice(before).map((r) => r.actor)).toEqual(["a1"]);
  t.pending()[0]!.total(6);
  await flush();
  expect(t.rows()).toEqual(row(6));
  expect(t.reads).toHaveLength(before + 1);
});

// VTT-1197
test("a malformed answer draws no derived row and leaves the window painting", async () => {
  const shapes: unknown[] = [
    [null], [{ key: "uniform", total: 4 }], [{ key: "uniform", total: 4, parts: null }], [{ key: "uniform", total: 4, parts: [null] }],
  ];
  const t = await openTable("player");
  let tango = 5;
  for (const [i, shape] of shapes.entries()) {
    await answerNewest(t, 4);
    expect(t.rows()).toEqual(row(4));
    tango -= 1;
    t.event({ case: "resourceChanged", value: { actorId: "a1", resource: "tango", delta: -1, newValue: tango } });
    await flush();
    t.pending()[0]!.raw(shape);
    await flush();
    expect({ i, rows: t.rows() }).toEqual({ i, rows: [] });
    expect(t.held()).toEqual(["Alfa 3", `Tango ${tango}/5`]);

    t.event({ case: "narrationAdded", value: { text: `Rain ${i}.` } });
    await flush();
    expect(t.root.querySelector("section.feed")?.textContent).toContain(`Rain ${i}.`);
    expect(t.heading()).toBe("Lera");
    tango += 1;
    t.event({ case: "resourceChanged", value: { actorId: "a1", resource: "tango", delta: 1, newValue: tango } });
    await flush();
    expect(t.held()).toEqual(["Alfa 3", `Tango ${tango}/5`]);
  }
});

// VTT-1197 VTT-1219
test("a read that outlasts its time limit is a failed read, and the next change of the sheet is read", async () => {
  const limits: Array<{ ms: number; expire: () => void }> = [];
  AbortSignal.timeout = (ms: number) => {
    const c = new AbortController();
    record(limits, { ms, expire: () => c.abort(new DOMException("The operation timed out.", "TimeoutError")) });
    return c.signal;
  };
  const t = await openTable("player");
  expect(t.reads).toHaveLength(1);
  expect(limits.map((l) => l.ms)).toEqual([DERIVED_READ_LIMIT_MS]);
  expect(t.reads[0]!.signal?.aborted).toBe(false);

  await burst(t, 2);
  expect(t.reads).toHaveLength(1);
  limits[0]!.expire();
  await flush();
  expect(t.rows()).toEqual([]);
  expect(t.reads).toHaveLength(2);
  expect(t.held()).toEqual(["Alfa 3", "Tango 3/5"]);

  limits[1]!.expire();
  await flush();
  expect(t.rows()).toEqual([]);
  expect(t.reads).toHaveLength(2);
  await burst(t, 1, 3);
  expect(t.reads).toHaveLength(3);
  t.pending()[0]!.total(6);
  await flush();
  expect(t.rows()).toEqual(row(6));
});

test("a held read whose actor is no longer drawn is dropped, and nothing is read while no actor is drawn", async () => {
  const t = await openTable("player");
  await answerNewest(t, 4);
  await burst(t, 1);
  const held = t.pending();
  expect(held).toHaveLength(1);
  const before = t.reads.length;
  t.event({ case: "actorRemoved", value: { actorId: "a1" } });
  await flush();
  held[0]!.total(9);
  await flush();
  expect(t.rows()).toEqual([]);
  expect(t.reads).toHaveLength(before);
});

test("a spectator's window reads no derived values", async () => {
  const t = await openTable("spectator");
  expect(t.root.querySelector("section.player")).toBeNull();
  t.event({ case: "resourceChanged", value: { actorId: "a1", resource: "tango", delta: -1, newValue: 4 } });
  await flush();
  expect(t.reads).toHaveLength(0);
});

// VTT-1196 VTT-1197
test("a read's answer is kept out of the folded state, the session's store and the browser's", async () => {
  const t = await openTable("player");
  const stores = () => JSON.stringify([Object.entries(localStorage), Object.entries(sessionStorage)]);
  const before = { state: JSON.stringify(session!.state), log: session!.events.length, stores: stores() };
  await answerNewest(t, 41);
  expect(t.rows()).toEqual(row(41));
  expect({ state: JSON.stringify(session!.state), log: session!.events.length, stores: stores() }).toEqual(before);
  expect(before.state).not.toContain("41");
});
