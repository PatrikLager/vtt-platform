import "./support/dom";

import { test, expect, beforeEach, afterEach } from "bun:test";
import { boot } from "../src/app";
// The missing-tile marker's own colours, imported rather than copied: canvas.ts
// exports them "so a test can assert on the exact marker colour rather than
// just 'something non-empty was drawn'", and a copy here would go on agreeing
// with itself after the real one moved.
import { missingTileColors, plainObjectColors } from "../src/view/canvas";
import { boardCamera, CELL } from "../src/view/spectator";
import { forgetTheSay } from "./support/say";
import { NOVEMBER, abilityRefs } from "./support/held";
import { record } from "./support/ceiling";

// happy-dom starts at about:blank and does NOT move location on
// history.replaceState — setURL is its control surface. Discovered the hard
// way: a test that "set" the URL with replaceState was really testing the
// no-token path.
function setURL(url: string) {
  (globalThis as unknown as { happyDOM: { setURL(u: string): void } }).happyDOM.setURL(url);
}

beforeEach(() => {
  localStorage.clear();
  sessionStorage.clear();
  setURL("http://localhost/");
});

function root(): HTMLElement {
  const el = document.createElement("div");
  el.id = "app";
  document.body.replaceChildren(el);
  return el;
}

test("with no token at all the page says what to do instead of failing silently", () => {
  const r = root();
  const session = boot(r);
  expect(session).toBeNull();
  expect(r.textContent).toContain("invite token");
});

test("a token in the URL is stored, and the address bar is rewritten", () => {
  // A bearer credential left in the URL lands in browser history and in the
  // Referer of every outbound link.
  //
  // The STRIP is asserted as "replaceState was called without the token"
  // rather than by reading location afterwards: happy-dom does not move
  // location on replaceState, so reading it would pass whether or not the
  // code stripped anything. The real address bar is checked by the e2e, in a
  // real browser, where it means something.
  setURL("http://localhost/?token=tok-abc");
  const calls: string[] = [];
  const titles: unknown[] = [];
  const original = history.replaceState.bind(history);
  history.replaceState = ((...args: unknown[]) => {
    titles.push(args[1]);
    calls.push(String(args[2]));
    return original(args[0] as never, args[1] as string, args[2] as string);
  }) as typeof history.replaceState;

  const session = boot(root());
  expect(localStorage.getItem("vtt.token")).toBe("tok-abc");
  expect(calls).toHaveLength(1);
  expect(calls[0]).not.toContain("token");
  // AND THE ENTRY IS REPLACED WITHOUT CLAIMING A TITLE. The middle argument is
  // the legacy `title`, which no browser has ever done anything with and
  // happy-dom ignores too (measured: document.title does not move), so the spy
  // is the only place its value is visible at all — and the empty string is
  // the only honest thing to pass a parameter nothing reads. Anything else
  // would be this app announcing a document title it does not set, in a call
  // whose entire purpose is to change the URL and nothing else.
  expect(titles).toEqual([""]);
  session?.close();
  history.replaceState = original;
});

test("a stored token is reused on a later visit, and is the one that dials", () => {
  // Asserting the socket URL, not just that a Session came back: a boot that
  // connected with the wrong token — or an empty one — would still return a
  // non-null Session.
  localStorage.setItem("vtt.token", "tok-stored");
  useFakeSocket();
  const session = boot(root());
  expect(session).not.toBeNull();
  expect(FakeSocket.instances[0]!.url).toContain("token=tok-stored");
  session?.close();
});

test("a freshly pasted invite REPLACES a stored token", () => {
  // Re-invitation has to work. Previously app.ts read
  // `auth.get() ?? <url token>`, so a stored token won outright and the
  // pasted one was discarded — never stored, never dialled — leaving a
  // re-invited player connected as their OLD identity with no way out but
  // clearing site data.
  //
  // The trade Patrik took (2026-07-31): a link now overrides a stored
  // session, so on a SHARED machine whoever pastes a link last is who you
  // are. That is the same authority the link already carries — it is a
  // bearer credential — and it is recoverable, which the previous behaviour
  // was not.
  localStorage.setItem("vtt.token", "tok-old");
  setURL("http://localhost/?token=tok-new");
  useFakeSocket();

  const session = boot(root());
  expect(localStorage.getItem("vtt.token")).toBe("tok-new");
  expect(FakeSocket.instances[0]!.url).toContain("token=tok-new");
  expect(FakeSocket.instances[0]!.url).not.toContain("tok-old");
  session?.close();
});

// ---------------------------------------------------------------------------
// The wired-up shell.
//
// Everything below drives boot() with a fake socket and a fake metadata
// server. The point is the COMPOSITION — which callback reaches which
// renderer — because that is the only thing app.ts owns; the pieces it wires
// are unit-tested in their own files.
//
// Both fakes are installed per-test and torn down in afterEach: bun runs
// every test file in one process, so a leaked global fetch would reach
// metadata.test.ts and wire.test.ts, which drive a REAL server.

type Frame = Record<string, unknown>;

class FakeSocket {
  static readonly OPEN = 1;
  static instances: FakeSocket[] = [];
  readyState = 0;
  readonly sent: string[] = [];
  onopen: (() => void) | null = null;
  onerror: (() => void) | null = null;
  onclose: ((ev: { code: number; reason: string }) => void) | null = null;
  onmessage: ((ev: { data: string }) => void) | null = null;
  constructor(readonly url: string) {
    FakeSocket.instances.push(this);
  }
  open() {
    this.readyState = FakeSocket.OPEN;
    this.onopen?.();
  }
  deliver(frame: Frame) {
    this.onmessage?.({ data: JSON.stringify(frame) });
  }
  send(data: string) {
    this.sent.push(data);
  }
  close() {
    this.readyState = 3;
    this.onclose?.({ code: 1000, reason: "" });
  }
}

const nativeFetch = globalThis.fetch;
const nativeWS = globalThis.WebSocket;

/** Serve the metadata routes from a table; anything unlisted 404s. */
function stubMetadata(routes: Record<string, unknown>) {
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    if (!(path in routes)) return new Response("", { status: 404 });
    return new Response(JSON.stringify(routes[path]), {
      status: 200,
      headers: { "content-type": "application/json" },
    });
  }) as typeof fetch;
}

function useFakeSocket() {
  FakeSocket.instances = [];
  globalThis.WebSocket = FakeSocket as unknown as typeof WebSocket;
}

/** Let queued promise callbacks run. The metadata chain is three .then hops. */
async function settle() {
  for (let i = 0; i < 8; i++) await Promise.resolve();
  await new Promise((r) => setTimeout(r, 0));
}

function envelope(seq: number, payload: Frame): Frame {
  return {
    event: {
      eventId: `e-${seq}`,
      sequence: String(seq),
      sessionId: "sess-1",
      actorRole: "dm",
      participantId: "p-dm",
      ...payload,
    },
  };
}

afterEach(() => {
  globalThis.fetch = nativeFetch;
  globalThis.WebSocket = nativeWS;
});

test("an unfoldable log replaces the board with the reason, not a plausible wrong board", async () => {
  // Holding the last good state and rendering a board anyway would invite a
  // player to act on a position that never existed. session.ts documents
  // that choice; this pins that app.ts actually surfaces it.
  localStorage.setItem("vtt.token", "tok-dm");
  stubMetadata({ "/api/me": { participantId: "p", name: "P", role: "spectator" } });
  useFakeSocket();

  const r = root();
  const session = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  sock.deliver(envelope(1, { tokenMoved: { tokenId: "ghost", sceneId: "s", to: { x: 1, y: 1 } } }));
  await settle();

  expect(r.textContent).toContain("Cannot fold the log");
  expect(r.textContent).toContain("ghost");
  expect(r.querySelector(".fatal")).not.toBeNull();
  session?.close();
});

test("a DM identity gets the console, and its actions reach the socket", async () => {
  localStorage.setItem("vtt.token", "tok-dm");
  stubMetadata({
    "/api/me": { participantId: "p-dm", name: "DM", role: "dm" },
    "/api/ruleset": { id: "r", name: "R", abilities: [], conditions: [], resources: [] },
    "/api/adventures": { adventures: [{ id: "a-1", name: "Cave" }] },
  });
  useFakeSocket();

  const r = root();
  const session = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  sock.deliver(envelope(1, { sessionStarted: { name: "Night One" } }));
  await settle();

  // The console only renders for dm/agent, and "End session" only appears
  // while a session is open — so finding it proves both the role branch and
  // that the folded state reached the renderer.
  const buttons = Array.from(r.querySelectorAll("button"));
  const end = buttons.find((b) => b.textContent === "End session");
  expect(end).toBeDefined();

  end!.click();
  await settle();

  expect(sock.sent).toHaveLength(1);
  const cmd = JSON.parse(sock.sent[0]!);
  expect(cmd).toHaveProperty("endSession");
  expect(cmd.requestId).toBeTruthy();
  session?.close();
});

// VTT-604
test("a refused command is reported verbatim rather than silently doing nothing", async () => {
  localStorage.setItem("vtt.token", "tok-dm");
  stubMetadata({
    "/api/me": { participantId: "p-dm", name: "DM", role: "dm" },
    "/api/ruleset": { id: "r", name: "R", abilities: [], conditions: [], resources: [] },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();

  const r = root();
  const session = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  sock.deliver(envelope(1, { sessionStarted: { name: "Night One" } }));
  await settle();

  Array.from(r.querySelectorAll("button")).find((b) => b.textContent === "End session")!.click();
  await settle();

  const reqID = JSON.parse(sock.sent[0]!).requestId as string;
  sock.deliver({ result: { requestId: reqID, ok: false, error: "not authorized" } });
  await settle();

  expect(r.querySelector(".toast")?.textContent).toBe("not authorized");
  session?.close();
});

test("metadata being unavailable degrades to a spectator page, not a blank one", async () => {
  // /api/me 404s here. The board and story must still render: a blank page
  // is a worse failure than a missing panel.
  localStorage.setItem("vtt.token", "tok-x");
  stubMetadata({});
  useFakeSocket();

  const r = root();
  const session = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  sock.deliver(envelope(1, { sessionStarted: { name: "Night One" } }));
  await settle();

  expect(r.querySelector(".fatal")).toBeNull();
  expect(Array.from(r.querySelectorAll("button")).some((b) => b.textContent === "End session")).toBe(false);
  expect(r.textContent).not.toBe("");
  session?.close();
});

test("connection status is shown as it changes", async () => {
  localStorage.setItem("vtt.token", "tok-x");
  stubMetadata({});
  useFakeSocket();

  const r = root();
  const session = boot(r);
  expect(r.textContent).toContain("connecting");

  const sock = FakeSocket.instances[0]!;
  sock.open();
  await settle();
  expect(r.textContent).toContain("connected");

  sock.close();
  await settle();
  expect(r.textContent).toContain("closed");
  session?.close();
});

// --- the composition root's own decisions -----------------------------------
//
// app.ts wires everything together, and almost none of its wiring was pinned:
// which panels a role gets, which scheme the socket dials, and what the page
// shows before any of the async work lands. Each of those is a decision the
// user sees immediately, and each was invisible to the suite.

test("the socket scheme follows the page's, so an https page never dials ws://", async () => {
  // Mixed content: a wss page dialling ws:// is blocked outright by the
  // browser, which presents as a board that never connects with nothing in
  // the UI to explain it.
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({});
  useFakeSocket();
  setURL("https://table.example/");
  const s = boot(root());
  expect(FakeSocket.instances[0]!.url.startsWith("wss://table.example/ws")).toBe(true);
  s?.close();
});

test("a plain http page dials ws://, not wss://", async () => {
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({});
  useFakeSocket();
  setURL("http://localhost:8080/");
  const s = boot(root());
  expect(FakeSocket.instances[0]!.url.startsWith("ws://localhost:8080/ws")).toBe(true);
  s?.close();
});

test("before anything connects the page says connecting, with no toast", async () => {
  // The very first paint happens before the socket opens and before metadata
  // lands. It has to show a truthful status rather than a blank or a stale
  // one, and it must not invent a notification.
  //
  // What this does NOT do is pin the `status`/`toast` INITIALISERS, despite
  // reading as though it might: the "connecting" observed here is written by
  // Wire.connect() itself (wire.ts:67) AFTER first paint, so a mutated
  // initialiser is repainted over before this assertion runs. Those two are
  // pinned by the between-the-paints test and the empty-toast test further
  // down, which is where to look if a mutant on either survives.
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({});
  useFakeSocket();
  const r = root();
  const s = boot(r);
  expect(r.textContent).toContain("connecting");
  expect(r.querySelector(".toast")).toBeNull();
  s?.close();
});

test("a spectator gets neither the player panel nor the DM console", async () => {
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({
    "/api/me": { participantId: "p", name: "S", role: "spectator" },
    "/api/ruleset": { id: "r", name: "R", abilities: [], conditions: [], resources: [] },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  FakeSocket.instances[0]!.open();
  await settle();
  expect(r.querySelector(".player")).toBeNull();
  expect(r.textContent).not.toContain("DM console");
  s?.close();
});

test("a player gets the panel but not the console", async () => {
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({
    "/api/me": { participantId: "p", name: "Lera", role: "player" },
    "/api/ruleset": { id: "r", name: "R", abilities: [], conditions: [], resources: [] },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  FakeSocket.instances[0]!.open();
  await settle();
  expect(r.querySelector(".player")).not.toBeNull();
  expect(r.textContent).not.toContain("DM console");
  s?.close();
});

test("an agent is treated as a DM: panel AND console", async () => {
  // The agent role is the LLM seat. It acts, so it needs the panel, and it
  // runs the table, so it needs the console — dropping either from the role
  // test would quietly strip the agent of half its interface.
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({
    "/api/me": { participantId: "p", name: "Agent", role: "agent" },
    "/api/ruleset": { id: "r", name: "R", abilities: [], conditions: [], resources: [] },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  FakeSocket.instances[0]!.open();
  await settle();
  expect(r.querySelector(".player")).not.toBeNull();
  expect(r.textContent).toContain("DM console");
  s?.close();
});

test("the adventures list reaches the DM console", async () => {
  // Third hop of the metadata chain, and the only one whose result is not
  // needed to render anything else — so an empty body there is invisible
  // unless the list itself is asserted.
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({
    "/api/me": { participantId: "p-dm", name: "DM", role: "dm" },
    "/api/ruleset": { id: "r", name: "R", abilities: [], conditions: [], resources: [] },
    "/api/adventures": { adventures: [{ id: "keep", name: "The Cold Keep" }] },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  FakeSocket.instances[0]!.open();
  await settle();
  expect(r.textContent).toContain("The Cold Keep");
  s?.close();
});

test("delivered events reach both the feed and the DM console", async () => {
  // The spectator view is handed `[...session.events]` and the console is
  // handed `session.state`; both come off the same Session, and either one
  // arriving empty renders a plausible, silent, wrong page — a board with no
  // story beside it, or a console that thinks the table has not started.
  // (It used to be two `[...session.events]` spreads; the console stopped
  // taking a log when retraction left, so the two halves now differ.)
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({
    "/api/me": { participantId: "p-dm", name: "DM", role: "dm" },
    "/api/ruleset": { id: "r", name: "R", abilities: [], conditions: [], resources: [] },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  await settle();
  sock.deliver(envelope(1, { sessionStarted: { name: "S" } }));
  sock.deliver(envelope(2, { narrationAdded: { text: "A hush falls.", as: "", anchorFromSeq: "0", anchorToSeq: "0" } }));
  await settle();
  // The feed's half: narration text only the spectator view renders.
  expect(r.textContent).toContain("A hush falls.");
  // The console's half, which needs its OWN assertion, because asserting story
  // text alone reached only the feed. The console is handed no log at all now
  // — retraction was the only thing that read one — so what is checked is the
  // state it IS handed: sequence 1 opened a session, and the open-session arm
  // offers "End session" where a console drawing from a stale or empty state
  // would still be offering "Start session".
  expect(byText(r, "End session")).toBeDefined();
  expect(byText(r, "Start session")).toBeUndefined();
  s?.close();
});

test("a DM gets the player panel as well as the console", async () => {
  // A DM never perches, so canAct admits them: a mayPerch that perched a DM
  // would take their panel away while the console still looked fully wired.
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({
    "/api/me": { participantId: "p-dm", name: "DM", role: "dm" },
    "/api/ruleset": { id: "r", name: "R", abilities: [], conditions: [], resources: [] },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  FakeSocket.instances[0]!.open();
  await settle();
  expect(r.querySelector(".player")).not.toBeNull();
  expect(r.textContent).toContain("DM console");
  s?.close();
});

test("a fresh page carries no toast element at all", async () => {
  // toast starts empty and is passed through as `toast || undefined`, so an
  // empty one must not render a container. A stray toast on first paint is a
  // notification the user never triggered.
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({});
  useFakeSocket();
  const r = root();
  const s = boot(r);
  expect(r.querySelector(".toast")).toBeNull();
  s?.close();
});

test("an adventures fetch that never happens leaves the console's list empty", async () => {
  // /api/ruleset is deliberately absent, so the metadata chain rejects at its
  // SECOND hop and the third never runs. That is the only way `adventures`
  // keeps its initial value: fetchAdventures answers [] on a 404 rather than
  // throwing, so a failing adventures route would overwrite the initializer
  // with the same empty list and prove nothing.
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({
    "/api/me": { participantId: "p-dm", name: "DM", role: "dm" },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  FakeSocket.instances[0]!.open();
  await settle();
  expect(r.textContent).toContain("DM console");
  // The SECTION must be absent, not merely free of a sentinel string: a
  // phantom entry renders as "Load undefined", which contains nothing
  // recognisable to grep for but still offers the DM a button for content
  // the server does not have.
  expect(r.textContent).not.toContain("Adventures");
  s?.close();
});

test("a live scene's art is fetched over /api/art with the Bearer token", async () => {
  // THE SEAM THIS PROVES. A scene arrives over the wire carrying ART IDS —
  // TileRef.art is a filename stem in the campaign's flat art/ directory — and
  // nothing else: no container, no manifest, no listing. So the whole client
  // path is "fold the scene, read its ids, ask GET /api/art/{file}", and this
  // is the test that it is wired at all, end to end from a SceneCreated frame
  // to the two requests one piece implies.
  //
  // IT REPLACES "a configured map's pack is fetched and its images requested
  // with the Bearer token", which drove GET /api/maps -> a pack id -> a pack
  // manifest -> its files. That path had been unreachable since Task 5 of
  // 2026-09-02-art-is-a-flat-library dropped the pack reference from /api/maps:
  // the test mocked a response no server could send, and said so in its own
  // header comment. Task 6 replaced the path, and this is the wiring coverage
  // it inherits.
  //
  // THE SIDECAR IS ASKED FOR FIRST, which is not an implementation detail: a
  // door has two pictures and NO <id>.png at all, and their filenames live in
  // <id>.json. Same order artlib.lookupIn resolves in.
  localStorage.setItem("vtt.token", "tok");
  const asked: { path: string; auth: string | null }[] = [];
  const originalCIB = (globalThis as unknown as { createImageBitmap?: unknown }).createImageBitmap;
  (globalThis as unknown as { createImageBitmap: unknown }).createImageBitmap =
    async (_blob: Blob) => ({}) as unknown as ImageBitmap;
  globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    const path = new URL(String(input)).pathname;
    asked.push({ path, auth: (init?.headers as Record<string, string> | undefined)?.["Authorization"] ?? null });
    if (path === "/api/me") {
      return Response.json({ participantId: "p", name: "DM", role: "dm" });
    }
    if (path === "/api/ruleset") {
      return Response.json({ id: "r", name: "R", abilities: [], conditions: [], resources: [] });
    }
    if (path === "/api/adventures") return Response.json({ adventures: [] });
    if (path === "/api/maps") {
      return Response.json({
        cellPx: 64,
        maps: [{ id: "cellar", name: "The Sunken Cellar", gridWidth: 10, gridHeight: 9, cellPx: 64 }],
      });
    }
    if (path === "/api/art/masonry-1.json") {
      return Response.json({ format_version: 1, kind: "wall", material: "stone" });
    }
    if (path === "/api/art/masonry-1.png") return new Response("fake-png-bytes");
    return new Response("", { status: 404 });
  }) as typeof fetch;
  useFakeSocket();

  try {
    const r = root();
    const s = boot(r);
    const sock = FakeSocket.instances[0]!;
    sock.open();
    sock.deliver(envelope(1, { sessionStarted: { name: "Night" } }));
    sock.deliver(
      envelope(2, {
        sceneCreated: {
          sceneId: "s1", name: "Hall", gridWidth: 1, gridHeight: 1,
          tiles: { "0,0": { kind: "wall", material: "stone", art: "masonry-1" } },
        },
      }),
    );
    await settle();

    const paths = asked.map((a) => a.path);
    expect(paths).toContain("/api/art/masonry-1.json");
    expect(paths).toContain("/api/art/masonry-1.png");
    // The token, as a Bearer header on every one of them — never a query
    // parameter (metadata.ts's own header comment: a token in a query string
    // leaks into access logs, Referer headers and browser history).
    //
    // Scoped to /api/ paths: boot() also fires an unconditional, UNauthenticated
    // fetch of the standard baseline pack at "/std-pack/..." (the next test
    // below), which is correct and must not make this assertion flaky.
    for (const a of asked.filter((c) => c.path.startsWith("/api/"))) expect(a.auth).toBe("Bearer tok");
    s?.close();
  } finally {
    (globalThis as unknown as { createImageBitmap: unknown }).createImageBitmap = originalCIB;
  }
});

test("the standard baseline pack is fetched unconditionally, with NO Authorization header", async () => {
  // Review finding C2 (2026-08-16): both shipped adventures carry zero art
  // overrides, so every square needs the std:<kind>/<material> baseline this
  // pack supplies — fetched from the client's own bundle ("/std-pack/...",
  // NOT a pack id's /api/packs/{pack}/... route), unauthenticated by
  // construction (pack-assets.ts's own header comment on
  // loadStandardPackImages). No maps are configured at all here (GET
  // /api/maps answers empty) and no token exists in the request that
  // matters — this must fire regardless, not only when a map's own pack is
  // configured (unlike the "configured map's pack" test above).
  localStorage.setItem("vtt.token", "tok");
  const asked: { path: string; auth: string | null }[] = [];
  const originalCIB = (globalThis as unknown as { createImageBitmap?: unknown }).createImageBitmap;
  (globalThis as unknown as { createImageBitmap: unknown }).createImageBitmap =
    async (_blob: Blob) => ({}) as unknown as ImageBitmap;
  globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    const path = new URL(String(input)).pathname;
    asked.push({ path, auth: (init?.headers as Record<string, string> | undefined)?.["Authorization"] ?? null });
    if (path === "/api/me") {
      return Response.json({ participantId: "p", name: "DM", role: "dm" });
    }
    if (path === "/api/ruleset") {
      return Response.json({ id: "r", name: "R", abilities: [], conditions: [], resources: [] });
    }
    if (path === "/api/adventures") {
      return Response.json({ adventures: [] });
    }
    if (path === "/api/maps") {
      return Response.json({ maps: [] });
    }
    if (path === "/std-pack/pack.json") {
      return Response.json({
        id: "std", name: "Standard Vocabulary", cell_px: 64,
        tiles: [{ name: "earth", kind: "floor", material: "earth", file: "std_earth_floor.png" }],
        objects: [],
      });
    }
    if (path === "/std-pack/std_earth_floor.png") {
      return new Response("fake-png-bytes", { status: 200 });
    }
    return new Response("", { status: 404 });
  }) as typeof fetch;
  useFakeSocket();

  try {
    const r = root();
    const s = boot(r);
    FakeSocket.instances[0]!.open();
    await settle();

    expect(asked.map((a) => a.path)).toContain("/std-pack/pack.json");
    expect(asked.map((a) => a.path)).toContain("/std-pack/std_earth_floor.png");
    const stdCalls = asked.filter((a) => a.path.startsWith("/std-pack/"));
    expect(stdCalls.length).toBeGreaterThan(0);
    for (const a of stdCalls) expect(a.auth).toBeNull();
    s?.close();
  } finally {
    (globalThis as unknown as { createImageBitmap: unknown }).createImageBitmap = originalCIB;
  }
});

/**
 * A 2D context that records what was actually DRAWN: every drawImage by the
 * tag its decoded stand-in carries, and every fill by its colour — which is
 * how a missing-tile marker (canvas.ts's magenta checker, spec §7) tells
 * itself apart from a picture.
 *
 * fillStyle goes through a getter/setter over a separate holder rather than
 * being a plain field the recorder reads off `this`: an object literal whose
 * own method reads the object it is initialising is an implicit-any under
 * this repo's tsconfig, and `bun test` would run it happily while
 * client:typecheck refused it.
 */
function recordingCtx(calls: string[]): CanvasRenderingContext2D {
  const pen = { fillStyle: "" };
  return {
    get fillStyle() {
      return pen.fillStyle;
    },
    set fillStyle(v: string) {
      pen.fillStyle = v;
    },
    strokeStyle: "",
    lineWidth: 0,
    save() {},
    restore() {},
    translate() {},
    rotate() {},
    // The per-frame device-pixel-ratio scale renderGrid applies (2026-09-05).
    // A no-op here on purpose: what THIS file reads back is which pictures
    // reached the board, and spectator-view.test.ts is where the ratio and its
    // position in the call order are asserted exactly.
    scale() {},
    beginPath() {},
    moveTo() {},
    lineTo() {},
    stroke() {},
    drawImage(image: unknown) {
      record(calls, `drawImage:${(image as { tag: string }).tag}`);
    },
    fillRect() {
      record(calls, `fillRect:${pen.fillStyle}`);
    },
    // The plain-object fallback canvas.ts draws for an object whose art did not
    // resolve (art-is-a-flat-library design spec §4). font/textAlign/
    // textBaseline are left off this double on purpose — canvas.test.ts asserts
    // those exactly, against a recorder that traps unknown writes; what THIS
    // file needs from them is only which word reached the board.
    fillText(text: string) {
      record(calls, `fillText:${text}`);
    },
  } as unknown as CanvasRenderingContext2D;
}

test("both sources reach the canvas: an overridden square AND a plain one", async () => {
  // WHAT THE TEST ABOVE DOES NOT PROVE. It asserts that the art files are
  // REQUESTED and stops there. Nothing observed the decoded pictures arriving
  // in the ImageMap app.ts hands to renderSpectator, so throwing either merge
  // away (or replacing it with a fresh, empty object) left it green while every
  // square of both shipped adventures drew the magenta missing-tile marker.
  // That is review finding C2's exact failure mode, which is a bad one to be
  // blind to twice.
  //
  // HOW IT IS OBSERVED. happy-dom's canvas.getContext("2d") always answers
  // null, so renderGrid's `if (ctx)` never opens and paint() is unreachable
  // (canvas.ts's own header comment). spectator.ts carries a getContext
  // override for exactly this, but it is a TEST-ONLY SEAM ON ViewExtras and
  // app.ts deliberately never sets it — so reaching app.ts's own default path
  // means making the real canvas.getContext answer. Patched on
  // HTMLCanvasElement.prototype and restored in a finally: bun runs every test
  // file in one process, so a leaked patch would reach the view tests, which
  // drive the same code through their own seam.
  //
  // BOTH LEVELS OF RESOLUTION IN ONE SCENE, because they arrive from different
  // fetches on different schedules: the overridden square wants the CAMPAIGN's
  // art (Bearer, /api/art/...), the plain one wants the standard vocabulary (no
  // token, /std-pack/...), and either merge losing its half is a board that
  // draws half a room.
  localStorage.setItem("vtt.token", "tok");
  const originalCIB = (globalThis as unknown as { createImageBitmap?: unknown }).createImageBitmap;
  // The decoded stand-in carries the FILE'S OWN BYTES as its tag, so a
  // drawImage can be traced back to the exact file it came from — "something
  // was drawn" would pass with the two pictures swapped.
  (globalThis as unknown as { createImageBitmap: unknown }).createImageBitmap =
    async (blob: Blob) => ({ tag: await blob.text() }) as unknown as ImageBitmap;
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    if (path === "/api/me") return Response.json({ participantId: "p", name: "DM", role: "dm" });
    if (path === "/api/ruleset") {
      return Response.json({ id: "r", name: "R", abilities: [], conditions: [], resources: [] });
    }
    if (path === "/api/adventures") return Response.json({ adventures: [] });
    if (path === "/api/maps") {
      return Response.json({
        cellPx: 64,
        maps: [{ id: "cellar", name: "The Sunken Cellar", gridWidth: 2, gridHeight: 1, cellPx: 64 }],
      });
    }
    if (path === "/api/art/masonry-1.json") {
      return Response.json({ format_version: 1, kind: "floor", material: "stone" });
    }
    if (path === "/api/art/masonry-1.png") return new Response("campaign-art");
    if (path === "/std-pack/pack.json") {
      return Response.json({
        id: "std", name: "Standard Vocabulary", cell_px: 64,
        tiles: [{ name: "earth", kind: "floor", material: "earth", file: "std_earth_floor.png" }],
        objects: [],
      });
    }
    if (path === "/std-pack/std_earth_floor.png") return new Response("std-art");
    return new Response("", { status: 404 });
  }) as typeof fetch;
  useFakeSocket();

  const drawn: string[] = [];
  const canvasProto = HTMLCanvasElement.prototype as unknown as { getContext: unknown };
  const originalGetContext = canvasProto.getContext;
  canvasProto.getContext = () => recordingCtx(drawn);
  try {
    const r = root();
    const s = boot(r);
    const sock = FakeSocket.instances[0]!;
    sock.open();
    sock.deliver(envelope(1, { sessionStarted: { name: "Night" } }));
    sock.deliver(
      envelope(2, {
        sceneCreated: {
          sceneId: "s1", name: "Hall", gridWidth: 2, gridHeight: 1,
          tiles: {
            // Art empty: the standard vocabulary answers, by kind/material.
            "0,0": { kind: "floor", material: "earth", art: "" },
            // Art set: the campaign's own art/ answers, by name (mapdef.Resolve
            // wrote this in at compile time).
            "1,0": { kind: "floor", material: "stone", art: "masonry-1" },
          },
        },
      }),
    );
    await settle();
    await settle();

    // A FRESH PAINT, with the earlier ones discarded. Both loads repaint as
    // they land, so the accumulated record necessarily contains the honest
    // markers drawn before any art existed — and a marker assertion over that
    // could never pass. One more frame, and what this paints is the steady
    // state a table actually looks at.
    drawn.length = 0;
    sock.deliver(envelope(3, { actorAdded: { actor: { actorId: "a1", name: "Lera" } } }));
    await settle();

    expect(drawn).toContain("drawImage:std-art");
    expect(drawn).toContain("drawImage:campaign-art");
    // AND NOTHING WAS MARKED MISSING. Without this, dropping one merge would
    // still leave the other's assertion above passing on its own half.
    expect(drawn.filter((c) => c.startsWith(`fillRect:${missingTileColors[0]}`))).toHaveLength(0);
    s?.close();
  } finally {
    canvasProto.getContext = originalGetContext;
    (globalThis as unknown as { createImageBitmap: unknown }).createImageBitmap = originalCIB;
  }
});

test("an object whose art is not installed is drawn from its kind, not marked broken", async () => {
  // THE WHOLE PATH, from a wire frame to what the board actually paints. Spec
  // §4: "Object art that does not resolve leaves the object in place, with its
  // blocking behaviour intact, drawn from its kind" — and the server's own
  // warning (mapdef.ResolveObjectArt) tells the DM exactly that.
  //
  // The server ships the object with an EMPTY art, which is the state this
  // whole arc made ordinary; until 2026-09-05 the client turned that into the
  // key "tile:", which resolves to nothing, and canvas.ts painted the magenta
  // checkerboard over it. campaigns/example/maps/cellar.json names four object
  // arts, so the day they are installed one corrupt sidecar would have painted
  // checkerboards where the pillars are.
  //
  // ASSERTED THROUGH app.ts's OWN paint rather than at planScene, because the
  // unit halves (scene-plan.test.ts, canvas.test.ts) each prove one side of a
  // seam and neither proves the two are joined.
  localStorage.setItem("vtt.token", "tok");
  const originalCIB = (globalThis as unknown as { createImageBitmap?: unknown }).createImageBitmap;
  (globalThis as unknown as { createImageBitmap: unknown }).createImageBitmap =
    async (blob: Blob) => ({ tag: await blob.text() }) as unknown as ImageBitmap;
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    if (path === "/api/me") return Response.json({ participantId: "p", name: "DM", role: "dm" });
    if (path === "/api/ruleset") {
      return Response.json({ id: "r", name: "R", abilities: [], conditions: [], resources: [] });
    }
    if (path === "/api/adventures") return Response.json({ adventures: [] });
    if (path === "/api/maps") return Response.json({ cellPx: 64, maps: [] });
    return new Response("", { status: 404 });
  }) as typeof fetch;
  useFakeSocket();

  const drawn: string[] = [];
  const canvasProto = HTMLCanvasElement.prototype as unknown as { getContext: unknown };
  const originalGetContext = canvasProto.getContext;
  canvasProto.getContext = () => recordingCtx(drawn);
  try {
    const r = root();
    const s = boot(r);
    const sock = FakeSocket.instances[0]!;
    sock.open();
    sock.deliver(envelope(1, { sessionStarted: { name: "Night" } }));
    sock.deliver(
      envelope(2, {
        sceneCreated: {
          sceneId: "s1", name: "Hall", gridWidth: 1, gridHeight: 1,
          tiles: {},
          objects: [{
            objectId: "pillar-west-1", kind: "pillar", at: { x: 0, y: 0 },
            width: 1, height: 1, rotationDegrees: 0,
            blocksSight: true, blocksMove: true, art: "",
          }],
        },
      }),
    );
    await settle();
    drawn.length = 0;
    sock.deliver(envelope(3, { actorAdded: { actor: { actorId: "a1", name: "Lera" } } }));
    await settle();

    // Drawn from its kind: the word "pillar", on a plain block.
    expect(drawn).toContain("fillText:pillar");
    expect(drawn).toContain(`fillRect:${plainObjectColors[0]}`);
    // And NOT marked broken. This is the assertion the whole fix is about.
    expect(drawn.filter((c) => c === `fillRect:${missingTileColors[0]}`)).toHaveLength(0);
    s?.close();
  } finally {
    canvasProto.getContext = originalGetContext;
    (globalThis as unknown as { createImageBitmap: unknown }).createImageBitmap = originalCIB;
  }
});

test("an art id two scenes share is fetched once, and a scene naming none costs nothing", async () => {
  // THE TWO WAYS THE SCAN CAN GO WRONG, and they are one line apart.
  //
  //   - A piece named by several scenes (or by ninety squares of one) must be
  //     fetched ONCE. A dungeon level is one masonry texture repeated across a
  //     perimeter and the level below it uses the same one; without the
  //     requested-set guard that is dozens of round trips per scene that paint
  //     nothing new. It is the same deduplication mapdef's warnings make, for
  //     the same reason: a name is a property of the piece, not of the square.
  //   - A scene naming no art at all — every square standard, which is what
  //     both shipped adventures are — must ask for nothing. Asking for "" would
  //     be one guaranteed 404 per square.
  //
  // IT REPLACES "a map with no pack is skipped, and a pack two maps share is
  // fetched once", which pinned the same two properties on the loop over
  // /api/maps. The loop is gone with the pack; the properties are not, they
  // just belong to the scene scan now.
  localStorage.setItem("vtt.token", "tok");
  const asked: string[] = [];
  const originalCIB = (globalThis as unknown as { createImageBitmap?: unknown }).createImageBitmap;
  (globalThis as unknown as { createImageBitmap: unknown }).createImageBitmap =
    async (_blob: Blob) => ({}) as unknown as ImageBitmap;
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    asked.push(path);
    if (path === "/api/me") return Response.json({ participantId: "p", name: "DM", role: "dm" });
    if (path === "/api/ruleset") {
      return Response.json({ id: "r", name: "R", abilities: [], conditions: [], resources: [] });
    }
    if (path === "/api/adventures") return Response.json({ adventures: [] });
    if (path === "/api/maps") return Response.json({ cellPx: 64, maps: [] });
    if (path === "/api/art/masonry-1.json") {
      return Response.json({ format_version: 1, kind: "wall", material: "stone" });
    }
    if (path === "/api/art/masonry-1.png") return new Response("fake-png-bytes");
    return new Response("", { status: 404 });
  }) as typeof fetch;
  useFakeSocket();

  try {
    const r = root();
    const s = boot(r);
    const sock = FakeSocket.instances[0]!;
    sock.open();
    sock.deliver(envelope(1, { sessionStarted: { name: "Night" } }));
    // A scene naming NO art, first — the position where a scan that reads an
    // empty name anyway takes down the scenes behind it too.
    sock.deliver(
      envelope(2, {
        sceneCreated: {
          sceneId: "attic", name: "The Attic", gridWidth: 1, gridHeight: 1,
          tiles: { "0,0": { kind: "floor", material: "earth", art: "" } },
        },
      }),
    );
    // Two scenes naming the same piece, across two separate frames — which is
    // what makes this a test of the guard rather than of one call's own
    // deduplication.
    sock.deliver(
      envelope(3, {
        sceneCreated: {
          sceneId: "cellar", name: "The Cellar", gridWidth: 2, gridHeight: 1,
          tiles: {
            "0,0": { kind: "wall", material: "stone", art: "masonry-1" },
            "1,0": { kind: "wall", material: "stone", art: "masonry-1" },
          },
        },
      }),
    );
    await settle();
    sock.deliver(
      envelope(4, {
        sceneCreated: {
          sceneId: "cellar-north", name: "The North Cellar", gridWidth: 1, gridHeight: 1,
          tiles: { "0,0": { kind: "wall", material: "stone", art: "masonry-1" } },
        },
      }),
    );
    await settle();

    expect(asked.filter((p) => p === "/api/art/masonry-1.json")).toHaveLength(1);
    expect(asked.filter((p) => p === "/api/art/masonry-1.png")).toHaveLength(1);
    // Nothing was asked for on behalf of the square that names no art: an empty
    // name would show up as a request for ".json"/".png", which is the shape
    // this failure takes when the guard is present but reversed.
    expect(asked.filter((p) => p === "/api/art/.json" || p === "/api/art/.png")).toHaveLength(0);
    expect(asked.filter((p) => p.startsWith("/api/art/"))).toHaveLength(2);
    s?.close();
  } finally {
    (globalThis as unknown as { createImageBitmap: unknown }).createImageBitmap = originalCIB;
  }
});

test("a scene naming no art repaints once, not twice", async () => {
  // KILLS THE ConditionalExpression MUTANT on loadSceneArt's `if (names.length
  // === 0) continue`, which survived the whole suite on the TS mutation gate,
  // 2026-09-05. Without the guard, every scene with nothing left to fetch still
  // calls loadArtImages with an EMPTY list: no request goes out, so no fetch
  // assertion anywhere can see it — and the promise still resolves, still
  // spreads an empty ImageMap, and still calls paint(). One extra full repaint
  // per scene per event, for both shipped adventures, which carry no art
  // overrides at all.
  //
  // SO THE OBSERVABLE IS THE REPAINT, and it is counted rather than asserted as
  // "a paint happened": the board draws one std:floor/earth picture per frame,
  // so one frame is one drawImage and the doubled path is two.
  localStorage.setItem("vtt.token", "tok");
  const originalCIB = (globalThis as unknown as { createImageBitmap?: unknown }).createImageBitmap;
  (globalThis as unknown as { createImageBitmap: unknown }).createImageBitmap =
    async (blob: Blob) => ({ tag: await blob.text() }) as unknown as ImageBitmap;
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    if (path === "/api/me") return Response.json({ participantId: "p", name: "DM", role: "dm" });
    if (path === "/api/ruleset") {
      return Response.json({ id: "r", name: "R", abilities: [], conditions: [], resources: [] });
    }
    if (path === "/api/adventures") return Response.json({ adventures: [] });
    if (path === "/api/maps") return Response.json({ cellPx: 64, maps: [] });
    if (path === "/std-pack/pack.json") {
      return Response.json({
        id: "std", name: "Standard Vocabulary", cell_px: 64,
        tiles: [{ name: "earth", kind: "floor", material: "earth", file: "std_earth_floor.png" }],
        objects: [],
      });
    }
    if (path === "/std-pack/std_earth_floor.png") return new Response("std-art");
    return new Response("", { status: 404 });
  }) as typeof fetch;
  useFakeSocket();

  const drawn: string[] = [];
  const canvasProto = HTMLCanvasElement.prototype as unknown as { getContext: unknown };
  const originalGetContext = canvasProto.getContext;
  canvasProto.getContext = () => recordingCtx(drawn);
  try {
    const r = root();
    const s = boot(r);
    const sock = FakeSocket.instances[0]!;
    sock.open();
    sock.deliver(envelope(1, { sessionStarted: { name: "Night" } }));
    sock.deliver(
      envelope(2, {
        sceneCreated: {
          sceneId: "s1", name: "Hall", gridWidth: 1, gridHeight: 1,
          // No art anywhere: the standard vocabulary answers this square, and
          // loadSceneArt has nothing to ask for.
          tiles: { "0,0": { kind: "floor", material: "earth", art: "" } },
        },
      }),
    );
    await settle();
    await settle();

    // The steady state, with every load already landed and repainted.
    drawn.length = 0;
    sock.deliver(envelope(3, { actorAdded: { actor: { actorId: "a1", name: "Lera" } } }));
    await settle();

    expect(drawn.filter((c) => c === "drawImage:std-art")).toHaveLength(1);
    s?.close();
  } finally {
    canvasProto.getContext = originalGetContext;
    (globalThis as unknown as { createImageBitmap: unknown }).createImageBitmap = originalCIB;
  }
});

test("the board is repainted when its container resizes, not only when an event arrives", async () => {
  // WITHOUT THIS THE PANE ONLY EVER CATCHES UP BY ACCIDENT. renderSpectator
  // measures the board and draws to that size, but nothing in the wire ever
  // fires on a window resize — so a DM who maximises the window keeps the old
  // board until the next token moves, which at a quiet table is minutes.
  //
  // OBSERVED AS A REPAINT rather than as "an observer was constructed": what
  // matters is that a resize reaches paint(), and a ResizeObserver that was
  // built and never wired would satisfy any assertion about its existence.
  localStorage.setItem("vtt.token", "tok");
  const observed: Element[] = [];
  let fire: (() => void) | null = null;
  const RealRO = globalThis.ResizeObserver;
  class FakeRO {
    constructor(cb: () => void) {
      fire = cb;
    }
    observe(el: Element) {
      observed.push(el);
    }
    disconnect() {}
    unobserve() {}
  }
  (globalThis as unknown as { ResizeObserver: unknown }).ResizeObserver = FakeRO;
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    if (path === "/api/me") return Response.json({ participantId: "p", name: "DM", role: "dm" });
    if (path === "/api/ruleset") {
      return Response.json({ id: "r", name: "R", abilities: [], conditions: [], resources: [] });
    }
    if (path === "/api/adventures") return Response.json({ adventures: [] });
    if (path === "/api/maps") return Response.json({ cellPx: 64, maps: [] });
    if (path === "/std-pack/pack.json") {
      return Response.json({
        id: "std", name: "Standard Vocabulary", cell_px: 64,
        tiles: [{ name: "earth", kind: "floor", material: "earth", file: "std_earth_floor.png" }],
        objects: [],
      });
    }
    if (path === "/std-pack/std_earth_floor.png") return new Response("std-art");
    return new Response("", { status: 404 });
  }) as typeof fetch;
  (globalThis as unknown as { createImageBitmap: unknown }).createImageBitmap =
    async (blob: Blob) => ({ tag: await blob.text() }) as unknown as ImageBitmap;
  useFakeSocket();

  const drawn: string[] = [];
  const canvasProto = HTMLCanvasElement.prototype as unknown as { getContext: unknown };
  const originalGetContext = canvasProto.getContext;
  canvasProto.getContext = () => recordingCtx(drawn);
  try {
    const r = root();
    const s = boot(r);
    const sock = FakeSocket.instances[0]!;
    sock.open();
    sock.deliver(envelope(1, { sessionStarted: { name: "Night" } }));
    sock.deliver(
      envelope(2, {
        sceneCreated: {
          sceneId: "s1", name: "Hall", gridWidth: 1, gridHeight: 1,
          tiles: { "0,0": { kind: "floor", material: "earth", art: "" } },
        },
      }),
    );
    await settle();
    await settle();

    // THE ROOT is what is watched, because it is the one element that survives
    // every repaint — the board itself is rebuilt from scratch on each frame, so
    // an observer on it would be replaced (and leaked) once per event.
    expect(observed).toContain(r);

    drawn.length = 0;
    expect(fire).not.toBeNull();
    fire!();
    await settle();
    // The board was drawn again, with no event and no fetch in between.
    expect(drawn.filter((c) => c === "drawImage:std-art").length).toBeGreaterThan(0);
    s?.close();
  } finally {
    canvasProto.getContext = originalGetContext;
    (globalThis as unknown as { ResizeObserver: unknown }).ResizeObserver = RealRO;
  }
});

test("before /api/maps resolves, the console renders no Maps group at all", async () => {
  // Kills the ArrayDeclaration mutant on app.ts's `let maps: MapMeta[] =
  // [];`: a leaked `["Stryker was here"]` sentinel would render a Maps
  // group with one bogus entry the moment the DM console first paints --
  // well before the fetch that is SUPPOSED to populate it ever resolves.
  //
  // Task 2's own commit message named "zero maps renders nothing at all" as
  // the one behaviour worth testing; the actual test is dm-view.test.ts's
  // "no maps configured means no Maps group at all, not an empty one",
  // which pins that at renderDMConsole's boundary, with `maps: []` handed
  // in directly by the TEST -- it says nothing about what app.ts's own
  // composition starts that parameter as. This is the other half:
  // /api/maps held open so the console paints (me, ruleset and adventures
  // all resolved) while `maps` is still whatever its declaration
  // initialised it to.
  localStorage.setItem("vtt.token", "tok-dm");
  let releaseMaps: ((v: Response) => void) | null = null;
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    if (path === "/api/me") return Response.json({ participantId: "p-dm", name: "DM", role: "dm" });
    if (path === "/api/ruleset") {
      return Response.json({ id: "r", name: "R", abilities: [], conditions: [], resources: [] });
    }
    if (path === "/api/adventures") return Response.json({ adventures: [] });
    if (path === "/api/maps") {
      // Held open deliberately: the console must already be rendering by
      // the time this resolves, so whatever `maps` starts as is what it
      // renders here, not what the fetch would eventually supply.
      return new Promise<Response>((r) => { releaseMaps = r; });
    }
    return new Response("", { status: 404 });
  }) as typeof fetch;
  useFakeSocket();

  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  sock.deliver(envelope(1, { sessionStarted: { name: "Night" } }));
  await settle();

  // The fetch is genuinely still in flight, not merely unawaited -- the
  // guard below would be meaningless if the promise had already settled.
  expect(releaseMaps).not.toBeNull();
  expect(r.querySelector('[data-action="load-map"]')).toBeNull();
  expect(r.textContent).not.toContain("Maps");

  // Let it resolve and close cleanly, rather than leaving a dangling
  // fetch/timer for a later test to trip over.
  releaseMaps!(Response.json({ maps: [] }));
  await settle();
  s?.close();
});

// VTT-834 VTT-835
test.each([["dm", true], ["agent", true], ["player", false], ["spectator", false], ["unread", false]] as const)(
  "a window whose role is read as %s draws a disc's resource chips: %p, and its condition dots always",
  async (role, chips) => {
    localStorage.setItem("vtt.token", "tok");
    stubMetadata({
      ...(role === "unread" ? {} : { "/api/me": { participantId: "p", name: "Lera", role } }),
      "/api/ruleset": { id: "r", name: "R", conditions: [], resources: [], abilities: [], properties: [] },
      "/api/adventures": { adventures: [] },
    });
    useFakeSocket();
    const r = root();
    const s = boot(r);
    const sock = FakeSocket.instances[0]!;
    sock.open();
    if (!chips) opensOn(sock, "a1");
    sock.deliver(envelope(1, { sessionStarted: { name: "Night" } }));
    sock.deliver(envelope(2, { sceneCreated: { sceneId: "s1", name: "Hall", gridWidth: 8, gridHeight: 8 } }));
    sock.deliver(envelope(3, { actorAdded: { actor: { actorId: "a1", name: "Lera", resources: { wits: { current: 1, max: 2 }, vigor: { current: 3, max: 10 } } } } }));
    sock.deliver(envelope(4, { tokenPlaced: { tokenId: "t1", sceneId: "s1", actorId: "a1", position: { x: 1, y: 1 } } }));
    sock.deliver(envelope(5, { conditionApplied: { actorId: "a1", conditionId: "dazed" } }));
    await settle();
    const disc = r.querySelector('[data-token-id="t1"]');
    expect(disc).not.toBeNull();
    expect(Array.from(disc!.querySelectorAll(".chip"), (c) => c.textContent)).toEqual(chips ? ["3/10", "1/2"] : []);
    expect(Array.from(disc!.querySelectorAll(".dot"), (d) => d.getAttribute("title"))).toEqual(["dazed"]);
    s?.close();
  },
);

/** Open a player's or a spectator's connection as the gateway does: the set, then the viewpoint. */
function opensOn(sock: FakeSocket, viewpoint: string, actors: [string, string][] = [["a1", "Lera"]]) {
  sock.deliver({ watchableChanged: { actors: actors.map(([actorId, name]) => ({ actorId, name })) } });
  sock.deliver({ viewpointChanged: viewpoint === "" ? {} : { actorId: viewpoint } });
}

/** A minimal live table: a scene, one actor the caller controls, and its token. */
// TWO EVENTS PER CHARACTER, because the fold refuses an actorAdded that names
// a controller: creation makes a character, a grant hands it over (visibility
// spec §5.1, 2026-08-24). This is also the shape the server's own projection
// now sends a seat — an introduction with the grants behind it.
function seedTable(sock: FakeSocket, actorId = "a1", participantId = "p", holds: string[] = []) {
  sock.deliver(envelope(1, { sessionStarted: { name: "Night" } }));
  sock.deliver(envelope(2, { sceneCreated: { sceneId: "s1", name: "Hall", gridWidth: 8, gridHeight: 8 } }));
  sock.deliver(envelope(3, { actorAdded: { actor: { actorId, name: "Lera", references: abilityRefs(...holds) } } }));
  sock.deliver(
    envelope(4, {
      actorControlGranted: { actorId, participantId, kind: "ACTOR_KIND_PARTY_MEMBER" },
    }),
  );
  sock.deliver(envelope(5, { tokenPlaced: { tokenId: "t1", sceneId: "s1", actorId, position: { x: 1, y: 1 } } }));
}

test("the ruleset's abilities reach the player panel, and nothing else does", async () => {
  // With an actor on the board the panel actually renders its ability list,
  // which is the only place the `abilities` variable is observable. Without a
  // controlled actor the panel short-circuits and the list is never read —
  // which is why an earlier version of this test proved nothing.
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({
    "/api/me": { participantId: "p", name: "Lera", role: "player" },
    "/api/ruleset": {
      id: "r", name: "R", conditions: [], resources: [], places: [NOVEMBER],
      abilities: [{ id: "poke", name: "Poke", range: 1, maxTargets: 1, usage: { kind: "atWill" } }],
    },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  opensOn(sock, "a1");
  seedTable(sock, "a1", "p", ["poke"]);
  await settle();

  const panel = r.querySelector(".player")!;
  expect(panel.textContent).toContain("Abilities");
  expect(Array.from(panel.querySelectorAll("button")).some((b) => b.textContent === "Poke")).toBe(true);
  s?.close();
});

test("a ruleset that never loads leaves the panel with no ability list at all", async () => {
  // The other side of the same variable: the metadata chain's .catch is
  // silent by design, so whatever `abilities` started as is what the panel
  // shows forever. It must start EMPTY.
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({ "/api/me": { participantId: "p", name: "Lera", role: "player" } });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  opensOn(sock, "a1");
  seedTable(sock, "a1", "p", ["poke"]);
  await settle();

  expect(r.querySelector(".player")!.textContent).not.toContain("Abilities");
  s?.close();
});

/** Serve /api/ruleset reads one at a time: each waits until the test answers it. */
function stubRulesetReads(role: string | (() => string)) {
  const reads: ((abilityIds: string[]) => void)[] = [];
  const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { "content-type": "application/json" } });
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    if (path === "/api/me") return json({ participantId: "p", name: "Lera", role: typeof role === "string" ? role : role() });
    if (path === "/api/adventures") return json({ adventures: [] });
    if (path === "/api/ruleset") {
      return new Promise<Response>((answer) => reads.push((ids) => answer(json({
        id: "r", name: "R", conditions: [], resources: [], properties: [], places: [NOVEMBER],
        abilities: ids.map((id) => ({ id, name: id.toUpperCase(), range: 1, maxTargets: 1, usage: { kind: "atWill" } })),
      }))));
    }
    return new Response("", { status: 404 });
  }) as typeof fetch;
  return reads;
}

/** A table with a1 controlled and naming poke and jab, its first read unanswered. */
async function playerAwaitingReads(role = "player") {
  localStorage.setItem("vtt.token", "tok");
  const reads = stubRulesetReads(role);
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  opensOn(sock, "a1");
  seedTable(sock, "a1", "p", ["poke", "jab"]);
  await settle();
  return { r, s, sock, reads };
}

const offeredChips = (r: HTMLElement) =>
  Array.from(r.querySelector(".player")?.querySelectorAll("button") ?? []).map((b) => b.textContent);

// VTT-920
test("a player's window reads the ruleset again when its watchable set changes, and only then", async () => {
  const { r, s, sock, reads } = await playerAwaitingReads();
  expect(reads.length).toBe(1);
  reads[0]!(["poke"]);
  await settle();
  sock.deliver({ watchableChanged: { actors: [{ actorId: "a1", name: "Lera" }] } });
  await settle();
  expect(reads.length).toBe(1);
  sock.deliver({ watchableChanged: { actors: [{ actorId: "a1", name: "Lera" }, { actorId: "a2", name: "Bo" }] } });
  await settle();
  expect(reads.length).toBe(2);
  reads[1]!(["poke", "jab"]);
  await settle();
  expect(offeredChips(r)).toContain("JAB");
  sock.deliver({ watchableChanged: { actors: [{ actorId: "a1", name: "Lera" }], controlsNoPartyMember: true } });
  await settle();
  expect(reads.length).toBe(3);
  s?.close();
});

// Keep a DM's window on its one read: it reads every ability.
test("a DM's window reads the ruleset once", async () => {
  const { s, sock, reads } = await playerAwaitingReads("dm");
  reads[0]!(["poke", "jab"]);
  await settle();
  sock.deliver({ watchableChanged: { actors: [{ actorId: "a2", name: "Bo" }] } });
  await settle();
  expect(reads.length).toBe(1);
  s?.close();
});

// VTT-712
test("a spectator who already controls the only party member and is made a player is offered its abilities", async () => {
  let role = "spectator";
  localStorage.setItem("vtt.token", "tok");
  const reads = stubRulesetReads(() => role);
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  opensOn(sock, "a1");
  seedTable(sock, "a1", "p", ["poke"]);
  await settle();
  reads[0]!([]);
  await settle();
  role = "player";
  sock.deliver({ presenceChanged: { participantId: "p", displayName: "Lera", state: "PRESENCE_STATE_CONNECTED" } });
  await settle();
  expect(reads.length).toBe(2);
  reads[1]!(["poke"]);
  await settle();
  expect(offeredChips(r)).toContain("POKE");
  s?.close();
});

// VTT-712
test("a player made a spectator reads the ruleset again", async () => {
  let role = "player";
  localStorage.setItem("vtt.token", "tok");
  const reads = stubRulesetReads(() => role);
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  opensOn(sock, "a1");
  seedTable(sock, "a1", "p", ["poke"]);
  await settle();
  reads[0]!(["poke"]);
  await settle();
  role = "spectator";
  sock.deliver({ presenceChanged: { participantId: "p", displayName: "Lera", state: "PRESENCE_STATE_CONNECTED" } });
  await settle();
  expect(reads.length).toBe(2);
  s?.close();
});

// VTT-753
test("an older ruleset read answering after a newer one is not drawn", async () => {
  const { r, s, sock, reads } = await playerAwaitingReads();
  reads[0]!([]);
  await settle();
  sock.deliver({ watchableChanged: { actors: [{ actorId: "a1", name: "Lera" }, { actorId: "a2", name: "Bo" }] } });
  await settle();
  sock.deliver({ watchableChanged: { actors: [{ actorId: "a1", name: "Lera" }, { actorId: "a3", name: "Cy" }] } });
  await settle();
  expect(reads.length).toBe(3);
  reads[2]!(["jab"]);
  await settle();
  reads[1]!(["poke"]);
  await settle();
  expect(offeredChips(r)).toContain("JAB");
  expect(offeredChips(r)).not.toContain("POKE");
  s?.close();
});

// VTT-845
test("an older ruleset read answering after a newer one sets neither the sheet's pages nor its condition names", async () => {
  localStorage.setItem("vtt.token", "tok");
  const reads: ((body: object) => void)[] = [];
  const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { "content-type": "application/json" } });
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    if (path === "/api/me") return json({ participantId: "p", name: "Lera", role: "player" });
    if (path === "/api/adventures") return json({ adventures: [] });
    if (path === "/api/ruleset") return new Promise<Response>((answer) => reads.push((body) => answer(json(body))));
    return new Response("", { status: 404 });
  }) as typeof fetch;
  const answer = (page: string, condition: string) => ({
    id: "r", name: "R", resources: [], properties: [],
    abilities: [{ id: "jab", name: "Jab", range: 1, maxTargets: 1, usage: { kind: "atWill" } }],
    conditions: [{ id: "dazed", name: condition, description: "" }],
    sheet: [
      { name: page, sections: [{ name: `${page} marks`, kind: "conditions" }] },
      { name: "Spare", sections: [{ name: "Moves", kind: "abilities", abilities: [{ kind: "atWill" }] }] },
    ],
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  opensOn(sock, "a1");
  seedTable(sock, "a1", "p", ["jab"]);
  sock.deliver(envelope(6, { conditionApplied: { actorId: "a1", conditionId: "dazed" } }));
  await settle();
  reads[0]!(answer("First", "First Dazed"));
  await settle();
  sock.deliver({ watchableChanged: { actors: [{ actorId: "a1", name: "Lera" }, { actorId: "a2", name: "Bo" }] } });
  await settle();
  sock.deliver({ watchableChanged: { actors: [{ actorId: "a1", name: "Lera" }, { actorId: "a3", name: "Cy" }] } });
  await settle();
  expect(reads.length).toBe(3);
  reads[2]!(answer("New", "New Dazed"));
  await settle();
  reads[1]!(answer("Old", "Old Dazed"));
  await settle();
  expect(Array.from(r.querySelectorAll(".player .tab"), (b) => b.textContent)).toEqual(["New", "Spare"]);
  expect(Array.from(r.querySelectorAll(".player .condition"), (c) => c.textContent)).toEqual(["New Dazed"]);
  s?.close();
});

// VTT-1515 VTT-1516
test("a player's ability button is titled by the description and the free-usage name of the newest ruleset answer", async () => {
  localStorage.setItem("vtt.token", "tok");
  const reads: ((body: object) => void)[] = [];
  const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { "content-type": "application/json" } });
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    if (path === "/api/me") return json({ participantId: "p", name: "Lera", role: "player" });
    if (path === "/api/adventures") return json({ adventures: [] });
    if (path === "/api/ruleset") return new Promise<Response>((answer) => reads.push((body) => answer(json(body))));
    return new Response("", { status: 404 });
  }) as typeof fetch;
  const answer = (freeUsageName?: string) => ({
    id: "r", name: "R", resources: [], properties: [], conditions: [], ...(freeUsageName === undefined ? {} : { freeUsageName }),
    places: [NOVEMBER],
    abilities: [{ id: "jab", name: "Jab", description: "Pokes.", range: 1, maxTargets: 1, usage: { kind: "atWill" } }],
    sheet: [{ name: "Front", sections: [{ name: "Moves", kind: "abilities", abilities: [{ kind: "atWill" }] }] }],
  });
  const title = () => Array.from(r.querySelectorAll<HTMLButtonElement>(".player button")).find((b) => b.textContent === "Jab")?.title;
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  opensOn(sock, "a1");
  seedTable(sock, "a1", "p", ["jab"]);
  await settle();
  reads[0]!(answer("First"));
  await settle();
  expect(title()).toBe("Pokes.\nFirst");
  sock.deliver({ watchableChanged: { actors: [{ actorId: "a1", name: "Lera" }, { actorId: "a2", name: "Bo" }] } });
  await settle();
  sock.deliver({ watchableChanged: { actors: [{ actorId: "a1", name: "Lera" }, { actorId: "a3", name: "Cy" }] } });
  await settle();
  expect(reads.length).toBe(3);
  reads[2]!(answer("Newest"));
  await settle();
  reads[1]!(answer("Oldest"));
  await settle();
  expect(title()).toBe("Pokes.\nNewest");
  sock.deliver({ watchableChanged: { actors: [{ actorId: "a1", name: "Lera" }, { actorId: "a4", name: "Di" }] } });
  await settle();
  expect(reads.length).toBe(4);
  reads[3]!(answer());
  await settle();
  expect(title()).toBe("Pokes.");
  s?.close();
});

// VTT-865 VTT-862 VTT-863
test("a player's window names a condition on its dot and in its Story by its newest ruleset answer", async () => {
  localStorage.setItem("vtt.token", "tok");
  const reads: ((body: object) => void)[] = [];
  const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { "content-type": "application/json" } });
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    if (path === "/api/me") return json({ participantId: "p", name: "Lera", role: "player" });
    if (path === "/api/adventures") return json({ adventures: [] });
    if (path === "/api/ruleset") return new Promise<Response>((answer) => reads.push((body) => answer(json(body))));
    return new Response("", { status: 404 });
  }) as typeof fetch;
  const answer = (name: string) => ({
    id: "r", name: "R", resources: [], properties: [], abilities: [], sheet: [],
    conditions: [{ id: "dazed", name, description: `${name} slows you.` }],
  });
  const dot = () => r.querySelector('[data-token-id="t1"] .dot')?.getAttribute("title");
  const story = () => r.querySelector(".feed")?.textContent ?? "";
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  opensOn(sock, "a1");
  seedTable(sock, "a1", "p");
  sock.deliver(envelope(6, { conditionApplied: { actorId: "a1", conditionId: "dazed" } }));
  await settle();
  reads[0]!(answer("First"));
  await settle();
  expect(dot()).toBe("First\nFirst slows you.");
  expect(story()).toContain("Lera gained First");
  sock.deliver({ watchableChanged: { actors: [{ actorId: "a1", name: "Lera" }, { actorId: "a2", name: "Bo" }] } });
  await settle();
  sock.deliver({ watchableChanged: { actors: [{ actorId: "a1", name: "Lera" }, { actorId: "a3", name: "Cy" }] } });
  await settle();
  expect(reads.length).toBe(3);
  reads[2]!(answer("Newest"));
  await settle();
  reads[1]!(answer("Oldest"));
  await settle();
  expect(dot()).toBe("Newest\nNewest slows you.");
  expect(story()).toContain("Lera gained Newest");
  expect(story()).not.toContain("Oldest");
  s?.close();
});

// VTT-865 VTT-862 VTT-863 VTT-864
test("a DM's window names a condition on its dot, its Story, its Events panel and its removal button by its answer", async () => {
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({
    "/api/me": { participantId: "p", name: "Dee", role: "dm" },
    "/api/ruleset": {
      id: "r", name: "R", resources: [], abilities: [], properties: [], sheet: [],
      conditions: [{ id: "marked", name: "Marked", description: "" }, { id: "dazed", name: "Dazed", description: "Slow to act." }],
    },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  sock.deliver(envelope(1, { sessionStarted: { name: "Night" } }));
  sock.deliver(envelope(2, { sceneCreated: { sceneId: "s1", name: "Hall", gridWidth: 8, gridHeight: 8 } }));
  sock.deliver(envelope(3, { actorAdded: { actor: { actorId: "a1", name: "Lera" } } }));
  sock.deliver(envelope(4, { tokenPlaced: { tokenId: "t1", sceneId: "s1", actorId: "a1", position: { x: 1, y: 1 } } }));
  sock.deliver(envelope(5, { conditionApplied: { actorId: "a1", conditionId: "dazed" } }));
  await settle();
  expect(r.querySelector('[data-token-id="t1"] .dot')?.getAttribute("title")).toBe("Dazed\nSlow to act.");
  expect(r.querySelector(".feed")?.textContent ?? "").toContain("Lera gained Dazed");
  expect(Array.from(r.querySelectorAll(".ticker .tick"), (n) => n.textContent)).toContain("Lera gained Dazed");
  expect(Array.from(r.querySelectorAll('[data-action="remove-condition"]'), (b) => b.textContent)).toEqual(["Lera: Dazed ✕"]);
  s?.close();
});

// VTT-838
test("a player's switch of viewpoint keeps the sheet's page shown", async () => {
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({
    "/api/me": { participantId: "p", name: "Lera", role: "player" },
    "/api/ruleset": {
      id: "r", name: "R", resources: [], properties: [], conditions: [], abilities: [],
      sheet: [
        { name: "Front", sections: [{ name: "Marks", kind: "conditions" }] },
        { name: "Back", sections: [{ name: "Marks again", kind: "conditions" }] },
      ],
    },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  opensOn(sock, "a1", [["a1", "Lera"], ["a2", "Bram"]]);
  seedTable(sock);
  await settle();
  const tab = (name: string) => Array.from(r.querySelectorAll(".player .tab")).find((b) => b.textContent === name) as HTMLElement;
  tab("Back").click();
  await settle();
  expect(r.querySelector(".player .tab.sel")?.textContent).toBe("Back");
  sock.deliver({ viewpointChanged: { actorId: "a2" } });
  sock.deliver(envelope(1, { sessionStarted: { name: "Night" } }));
  sock.deliver(envelope(2, { sceneCreated: { sceneId: "s1", name: "Hall", gridWidth: 8, gridHeight: 8 } }));
  sock.deliver(envelope(3, { actorAdded: { actor: { actorId: "a2", name: "Bram" } } }));
  sock.deliver(envelope(4, { actorControlGranted: { actorId: "a2", participantId: "p", kind: "ACTOR_KIND_PARTY_MEMBER" } }));
  await settle();
  expect(r.querySelector(".player h2")?.textContent).toBe("Bram");
  expect(r.querySelector(".player .tab.sel")?.textContent).toBe("Back");
  sock.deliver({ watchableChanged: { actors: [{ actorId: "a1", name: "Lera" }, { actorId: "a2", name: "Bram" }, { actorId: "a3", name: "Cy" }] } });
  await settle();
  expect(r.querySelector(".player .tab.sel")?.textContent).toBe("Back");
  s?.close();
});

test("clicking the board moves the player's token", async () => {
  // onCell is wired only for roles that may act, and it turns a pixel click
  // into a MoveToken. Nothing was driving it, so both the handler body and
  // its `if (cmd)` guard were free to disappear.
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({
    "/api/me": { participantId: "p", name: "Lera", role: "player" },
    "/api/ruleset": { id: "r", name: "R", abilities: [], conditions: [], resources: [] },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  opensOn(sock, "a1");
  seedTable(sock);
  await settle();

  const board = r.querySelector(".grid") as HTMLElement;
  expect(board).not.toBeNull();
  clickBoard(r, ...squareAt(3, 2));
  await settle();

  expect(sock.sent.length).toBeGreaterThan(0);
  expect(JSON.parse(sock.sent[0]!).moveToken).toMatchObject({ tokenId: "t1", to: { x: 3, y: 2 } });
  s?.close();
});

test("a spectator's clicks on the board send nothing", async () => {
  // The same wiring, absent. onCell is undefined for a spectator, so the
  // board must not even offer the affordance.
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({
    "/api/me": { participantId: "p", name: "Watcher", role: "spectator" },
    "/api/ruleset": { id: "r", name: "R", abilities: [], conditions: [], resources: [] },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  opensOn(sock, "a1");
  seedTable(sock);
  await settle();

  const board = r.querySelector(".grid") as HTMLElement;
  board?.dispatchEvent(new MouseEvent("click", { clientX: 5, clientY: 5, bubbles: true }));
  await settle();
  expect(sock.sent).toHaveLength(0);
  s?.close();
});

// --- doors on the board ---------------------------------------------------
//
// A live table with a 4x4 scene (fitCamera(4,4,44,640,480) -> scale
// 2.727273, offsetX 80, offsetY 0 -- boardCamera's own arithmetic, not
// hand-picked) carrying a door tile at (0,0) and the player's own token at
// (1,1): Chebyshev distance 1, adjacent, so the panel offers its door
// button. Pixel (90,10) resolves to world ((90-80)/2.727,
// 10/2.727) = (3.67, 3.67) -> cell (0,0), the door. Pixel (210,10) resolves
// to world ((210-80)/2.727, 3.67) = (47.67, 3.67) -> cell (1,0), a plain
// square with no Tiles entry at all.
async function playerTableWithDoor() {
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({
    "/api/me": { participantId: "p", name: "Lera", role: "player" },
    "/api/ruleset": { id: "r", name: "R", abilities: [], conditions: [], resources: [] },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  opensOn(sock, "a1");
  sock.deliver(envelope(1, { sessionStarted: { name: "Night" } }));
  sock.deliver(
    envelope(2, {
      sceneCreated: {
        sceneId: "s1", name: "Hall", gridWidth: 4, gridHeight: 4,
        tiles: { "0,0": { kind: "door", material: "wood", art: "" } },
      },
    }),
  );
  sock.deliver(envelope(3, { actorAdded: { actor: { actorId: "a1", name: "Lera" } } }));
  sock.deliver(
    envelope(4, {
      actorControlGranted: { actorId: "a1", participantId: "p", kind: "ACTOR_KIND_PARTY_MEMBER" },
    }),
  );
  sock.deliver(envelope(5, { tokenPlaced: { tokenId: "t1", sceneId: "s1", actorId: "a1", position: { x: 1, y: 1 } } }));
  await settle();
  return { r, s, sock };
}

const arm = (r: HTMLElement) => r.querySelector<HTMLButtonElement>('.dm [data-action="arm-doors"]')!.click();
const clickBoard = (r: HTMLElement, clientX: number, clientY: number) =>
  (r.querySelector(".grid") as HTMLElement).dispatchEvent(
    new MouseEvent("click", { clientX, clientY, bubbles: true }),
  );

/** The centre of square (cx, cy) of a w-by-h scene, through the board's own camera. */
function squareAt(cx: number, cy: number, w = 8, h = 8): [number, number] {
  const cam = boardCamera(w, h);
  return [cam.offsetX + (cx + 0.5) * CELL * cam.scale, cam.offsetY + (cy + 0.5) * CELL * cam.scale];
}

/** A point just past each edge of a w-by-h scene's grid, beside a corner square. */
function besideTheGrid(w: number, h: number): [number, number][] {
  const cam = boardCamera(w, h);
  const half = (CELL * cam.scale) / 2;
  const [right, bottom] = [cam.offsetX + w * CELL * cam.scale, cam.offsetY + h * CELL * cam.scale];
  return [
    [cam.offsetX - 1, cam.offsetY + half], [cam.offsetX + half, cam.offsetY - 1],
    [right + 1, bottom - half], [right - half, bottom + 1],
  ];
}

const sentKinds = (sock: FakeSocket) =>
  sock.sent.map((f) => Object.keys(JSON.parse(f)).filter((k) => k !== "requestId"));

/** A DM at a table with a door at (0,0), their actor Grukk's token at (1,1) and Grukk's chip selected. */
async function dmTableWithDoor() {
  const { r, s, sock } = await dmTable({});
  sock.deliver(envelope(2, { sceneCreated: {
    sceneId: "s1", name: "Hall", gridWidth: 4, gridHeight: 4, tiles: { "0,0": { kind: "door", material: "wood", art: "" } },
  } }));
  sock.deliver(envelope(3, { actorAdded: { actor: { actorId: "g1", name: "Grukk" } } }));
  sock.deliver(envelope(4, { actorControlGranted: { actorId: "g1", participantId: "p-dm", kind: "ACTOR_KIND_NON_PARTY" } }));
  sock.deliver(envelope(5, { tokenPlaced: { tokenId: "tg", sceneId: "s1", actorId: "g1", position: { x: 1, y: 1 } } }));
  await settle();
  byText(r, "Grukk")!.click();
  await settle();
  return { r, s, sock };
}

// VTT-888
test("with doors armed, a DM's click on a door square opens it and sends no move", async () => {
  const { r, s, sock } = await dmTableWithDoor();
  arm(r);
  await settle();
  clickBoard(r, 90, 10); // cell (0,0), the door
  await settle();
  expect(sock.sent.map((f) => Object.keys(JSON.parse(f)).filter((k) => k !== "requestId"))).toEqual([["openDoor"]]);
  s?.close();
});

// VTT-1162
test("a DM's board click with an ability armed sends nothing, and moves once it is disarmed", async () => {
  const { r, s, sock } = await dmTable({
    "/api/ruleset": {
      id: "r", name: "R", conditions: [], resources: [], places: [NOVEMBER],
      abilities: [{ id: "poke", name: "Poke", range: 1, maxTargets: 1, usage: { kind: "atWill" } }],
    },
  });
  sock.deliver(envelope(2, { sceneCreated: { sceneId: "s1", name: "Hall", gridWidth: 4, gridHeight: 4 } }));
  sock.deliver(envelope(3, { actorAdded: { actor: { actorId: "g1", name: "Grukk", references: abilityRefs("poke") } } }));
  sock.deliver(envelope(4, { actorControlGranted: { actorId: "g1", participantId: "p-dm", kind: "ACTOR_KIND_NON_PARTY" } }));
  sock.deliver(envelope(5, { tokenPlaced: { tokenId: "tg", sceneId: "s1", actorId: "g1", position: { x: 1, y: 1 } } }));
  await settle();
  byText(r, "Grukk")!.click();
  await settle();
  const press = () => Array.from(r.querySelectorAll<HTMLButtonElement>(".player button")).find((b) => b.textContent === "Poke")!
    .click();
  press();
  await settle();
  clickBoard(r, ...squareAt(3, 3, 4, 4));
  await settle();
  expect(sock.sent).toEqual([]);
  press();
  await settle();
  clickBoard(r, ...squareAt(3, 3, 4, 4));
  await settle();
  expect(sentKinds(sock)).toEqual([["moveToken"]]);
  s?.close();
});

// VTT-934
test("a player's click beside the grid sends nothing, on each of its four sides", async () => {
  const { r, s, sock } = await tableAs("player");
  for (const [x, y] of besideTheGrid(8, 8)) clickBoard(r, x, y);
  await settle();
  expect(sock.sent).toHaveLength(0);
  clickBoard(r, ...squareAt(7, 7));
  await settle();
  expect(sentKinds(sock)).toEqual([["moveToken"]]);
  s?.close();
});

/** A DM's clicks beside the door table's grid, then on its door square. */
async function dmClicksBesideTheGrid(armed: boolean) {
  const { r, s, sock } = await dmTableWithDoor();
  if (armed) arm(r);
  await settle();
  for (const [x, y] of besideTheGrid(4, 4)) clickBoard(r, x, y);
  await settle();
  expect(sock.sent).toHaveLength(0);
  clickBoard(r, ...squareAt(0, 0, 4, 4));
  await settle();
  expect(sentKinds(sock)).toEqual([[armed ? "openDoor" : "moveToken"]]);
  s?.close();
}

// VTT-934
test("a DM's click beside the grid sends nothing, doors unarmed", () => dmClicksBesideTheGrid(false));

// VTT-934
test("a DM's click beside the grid sends nothing, doors armed", () => dmClicksBesideTheGrid(true));

async function playerWithTwoAtADoor(bramAt = { x: 3, y: 3 }) {
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({
    "/api/me": { participantId: "p", name: "Ola", role: "player" },
    "/api/ruleset": { id: "r", name: "R", abilities: [], conditions: [], resources: [] },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  const table = () => {
    sock.deliver(envelope(1, { sessionStarted: { name: "Night" } }));
    sock.deliver(envelope(2, { sceneCreated: {
      sceneId: "s1", name: "Hall", gridWidth: 4, gridHeight: 4, tiles: { "0,0": { kind: "door", material: "wood", art: "" } },
    } }));
    for (const [seq, actorId, name] of [[3, "a1", "Lera"], [5, "a2", "Bram"]] as const) {
      sock.deliver(envelope(seq, { actorAdded: { actor: { actorId, name } } }));
      sock.deliver(envelope(seq + 1, { actorControlGranted: { actorId, participantId: "p", kind: "ACTOR_KIND_PARTY_MEMBER" } }));
    }
    sock.deliver(envelope(7, { tokenPlaced: { tokenId: "t1", sceneId: "s1", actorId: "a1", position: { x: 1, y: 1 } } }));
    sock.deliver(envelope(8, { tokenPlaced: { tokenId: "t2", sceneId: "s1", actorId: "a2", position: bramAt } }));
  };
  opensOn(sock, "a1", [["a1", "Lera"], ["a2", "Bram"]]);
  table();
  await settle();
  const switchTo = async (actorId: string) => {
    sock.deliver({ viewpointChanged: { actorId } });
    table();
    await settle();
  };
  return { r, s, sock, switchTo };
}

// VTT-881 VTT-882 VTT-883
test("a player's door button names the character they watch, and a switch shows the new one's buttons", async () => {
  const { r, s, sock, switchTo } = await playerWithTwoAtADoor({ x: 1, y: 0 });
  const labels = () => Array.from(r.querySelectorAll('[data-action="work-door"]')).map((b) => b.textContent);
  expect(labels()).toEqual(["Open door (north-west)"]);
  r.querySelector<HTMLButtonElement>('[data-action="work-door"]')!.click();
  await settle();
  expect(sock.sent.map((f) => JSON.parse(f).openDoor)).toEqual([{ sceneId: "s1", at: {}, actorId: "a1" }]);
  await switchTo("a2");
  expect(labels()).toEqual(["Open door (west)"]);
  s?.close();
});

// VTT-881
test("a player's switch to a character beside no door leaves no door button", async () => {
  const { r, s, switchTo } = await playerWithTwoAtADoor();
  expect(r.querySelectorAll('[data-action="work-door"]')).toHaveLength(1);
  await switchTo("a2");
  expect(r.querySelector('[data-action="work-door"]')).toBeNull();
  s?.close();
});

// VTT-876
test("the DM's armed door click names no actor, though a chip selects an actor of theirs", async () => {
  const { r, s, sock } = await dmTable({});
  sock.deliver(envelope(2, { sceneCreated: {
    sceneId: "s1", name: "Hall", gridWidth: 4, gridHeight: 4, tiles: { "0,0": { kind: "door", material: "wood", art: "" } },
  } }));
  sock.deliver(envelope(3, { actorAdded: { actor: { actorId: "g1", name: "Grukk" } } }));
  sock.deliver(envelope(4, { actorControlGranted: { actorId: "g1", participantId: "p-dm", kind: "ACTOR_KIND_NON_PARTY" } }));
  sock.deliver(envelope(5, { tokenPlaced: { tokenId: "tg", sceneId: "s1", actorId: "g1", position: { x: 1, y: 1 } } }));
  await settle();
  byText(r, "Grukk")!.click();
  await settle();
  r.querySelector<HTMLButtonElement>('.dm [data-action="arm-doors"]')!.click();
  await settle();
  clickBoard(r, 90, 10);
  await settle();
  expect(sock.sent.map((f) => JSON.parse(f).openDoor).filter(Boolean)).toEqual([{ sceneId: "s1", at: {} }]);
  s?.close();
});

/** The door table as a player's window holds it: the door and the token's own square seen now. */
async function playerSeesTheDoor() {
  const t = await playerTableWithDoor();
  t.sock.deliver(envelope(6, { sceneSeen: { sceneId: "s1", visible: ["0,0", "1,0", "0,1", "1,1"],
    tiles: { "0,0": { kind: "door", material: "wood", art: "" } } } }));
  await settle();
  return t;
}

// VTT-885 VTT-936 VTT-938
test("a player beside a seen closed door is offered no arm-doors control, and a click on the door square sends nothing", async () => {
  const { r, s, sock } = await playerSeesTheDoor();
  expect(r.querySelector('[data-action="work-door"]')).not.toBeNull();
  expect(r.querySelector('[data-action="arm-doors"]')).toBeNull();
  clickBoard(r, ...squareAt(0, 0, 4, 4)); // the door
  await settle();
  expect(sock.sent).toHaveLength(0);
  expect(r.querySelector(".toast")).toBeNull();
  s?.close();
});

// VTT-938 VTT-939
test("once the seen door is open, the same click moves the watched character's token and works no door", async () => {
  const { r, s, sock } = await playerSeesTheDoor();
  sock.deliver(envelope(7, { doorOpened: { sceneId: "s1", at: {} } }));
  await settle();
  clickBoard(r, ...squareAt(0, 0, 4, 4)); // the door
  await settle();
  expect(sentKinds(sock)).toEqual([["moveToken"]]);
  const move = JSON.parse(sock.sent[0]!).moveToken;
  expect(move.tokenId).toBe("t1");
  expect(move.to).toEqual({}); // square (0,0): protojson writes no zero field
  s?.close();
});

// VTT-888
test("with doors armed, a DM's click on a plain square sends nothing at all, though unarmed it moves", async () => {
  // Armed, a non-door click must not fall through to a move.
  const { r, s, sock } = await dmTableWithDoor();
  arm(r);
  await settle();
  clickBoard(r, 210, 10); // cell (1,0): no Tiles entry at all, so not a door
  await settle();
  expect(sock.sent).toHaveLength(0);
  arm(r);
  await settle();
  clickBoard(r, 210, 10);
  await settle();
  expect(sock.sent.map((f) => Object.keys(JSON.parse(f)).filter((k) => k !== "requestId"))).toEqual([["moveToken"]]);
  s?.close();
});

/** A DM at a live table, with the metadata routes served from `routes`. */
async function dmTable(routes: Record<string, unknown>) {
  localStorage.setItem("vtt.token", "tok-dm");
  stubMetadata({
    "/api/me": { participantId: "p-dm", name: "DM", role: "dm" },
    "/api/ruleset": { id: "r", name: "R", abilities: [], conditions: [], resources: [] },
    "/api/adventures": { adventures: [] },
    ...routes,
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  sock.deliver(envelope(1, { sessionStarted: { name: "Night" } }));
  await settle();
  return { r, s, sock };
}

const byText = (r: HTMLElement, text: string) =>
  Array.from(r.querySelectorAll("button")).find((b) => b.textContent === text);

test("an adventure's guide is fetched and shown to the DM", async () => {
  // guideFor and notify are two separate closures app.ts hands the console,
  // and nothing was calling either. The guide button is the only path that
  // exercises both: fetch by id, then surface the result.
  const { r, s } = await dmTable({
    "/api/adventures": { adventures: [{ id: "keep", name: "The Cold Keep" }] },
    "/api/adventures/keep/guide": { guide: "The keep is cold and full of teeth." },
  });
  byText(r, "guide")!.click();
  await settle();
  expect(r.textContent).toContain("The keep is cold and full of teeth.");
  s?.close();
});

test("an adventure with no guide says so rather than showing nothing", async () => {
  // The `?? "no guide for that adventure"` arm. A silent button is
  // indistinguishable from a broken one.
  const { r, s } = await dmTable({
    "/api/adventures": { adventures: [{ id: "bare", name: "Bare" }] },
  });
  byText(r, "guide")!.click();
  await settle();
  expect(r.textContent).toContain("no guide for that adventure");
  s?.close();
});

test("with no adventures loaded the console shows no Adventures section", async () => {
  // adventures starts empty and stays empty when the server HAS none —
  // dmTable({}) answers 200 with an empty list, it does not fail. A phantom
  // entry would offer the DM a Load button for content the server does not
  // have.
  const { r, s } = await dmTable({});
  expect(r.textContent).not.toContain("Adventures");
  s?.close();
});

test("the DM's own console toggle arms doors, board-wide", async () => {
  // Exercises app.ts's real toggleDoors closure end to end, not the isolated
  // one dm-view.test.ts's harness tracks: a click on the CONSOLE's own
  // control goes through DMDeps.toggleDoors, which is this function.
  const { r, s, sock } = await dmTable({});
  // A scene, so there is a `.grid` at all to carry the class -- dmTable's
  // own default log has none (renderGrid's early "No scene yet." return
  // otherwise leaves nothing for the assertions below to find).
  sock.deliver(envelope(2, { sceneCreated: { sceneId: "s1", name: "Hall", gridWidth: 4, gridHeight: 4 } }));
  await settle();
  // Re-queried after every click, deliberately: paint() rebuilds the whole
  // tree (renderSpectator's own root.replaceChildren), so a node reference
  // taken before a click is a DETACHED copy of the old DOM afterwards --
  // re-reading its textContent would silently pass on stale content.
  r.querySelector<HTMLButtonElement>('.dm [data-action="arm-doors"]')!.click();
  await settle();

  // The console's own label updates...
  expect(r.querySelector('.dm [data-action="arm-doors"]')!.textContent).toContain("armed");
  // ...and so does the board, which is the point of Task 4's board-visible
  // indication: a DM who arms doors and looks only at the board must still
  // be able to tell.
  expect(r.querySelector(".grid")!.classList.contains("armed")).toBe(true);
  expect(r.querySelector(".armed-label")).not.toBeNull();

  // Click again: it backs off, rather than being a one-way door.
  r.querySelector<HTMLButtonElement>('.dm [data-action="arm-doors"]')!.click();
  await settle();
  expect(r.querySelector(".grid")!.classList.contains("armed")).toBe(false);
  s?.close();
});

test("rotating the join link asks for confirmation, and sends when granted", async () => {
  // window.confirm is deliberate for a destructive action, and app.ts's
  // `confirm: (m) => window.confirm(m)` is the wiring under test. Both halves
  // are pinned: the dialog is consulted, and a granted one actually sends.
  //
  // This pair used to be pinned on Undo, the console's other confirming
  // control. Retraction left the platform, so rotation is now the ONLY
  // confirming control — the old secret is gone the moment it lands, and
  // nothing else in this suite would notice if the console stopped asking.
  const realConfirm = window.confirm;
  try {
    let asked = "";
    window.confirm = ((m: string) => { asked = m; return true; }) as typeof window.confirm;
    const { r, s, sock } = await dmTable({ "/api/join-link": { open: false, secret: "s3cret" } });
    byText(r, "New link")!.click();
    await settle();
    expect(asked).toContain("Replace the link?");
    expect(sock.sent.length).toBe(1);
    expect(JSON.parse(sock.sent[0]!)).toHaveProperty("rotateJoinLink");
    s?.close();
  } finally {
    window.confirm = realConfirm;
  }
});

test("a declined confirmation sends nothing at all", async () => {
  const realConfirm = window.confirm;
  try {
    window.confirm = (() => false) as typeof window.confirm;
    const { r, s, sock } = await dmTable({ "/api/join-link": { open: false, secret: "s3cret" } });
    byText(r, "New link")!.click();
    await settle();
    expect(sock.sent).toHaveLength(0);
    s?.close();
  } finally {
    window.confirm = realConfirm;
  }
});

test("a command that succeeds clears the toast rather than leaving one up", async () => {
  // A stale refusal left over from an earlier failure would misreport the
  // command that just worked.
  const realConfirm = window.confirm;
  try {
    window.confirm = (() => true) as typeof window.confirm;
    const { r, s, sock } = await dmTable({});
    byText(r, "End session")!.click();
    await settle();
    const refused = JSON.parse(sock.sent[0]!).requestId as string;
    sock.deliver({ result: { requestId: refused, ok: false, error: "not authorized" } });
    await settle();
    expect(r.querySelector(".toast")?.textContent).toBe("not authorized");

    byText(r, "End session")!.click();
    await settle();
    const reqID = JSON.parse(sock.sent[1]!).requestId as string;
    sock.deliver({ result: { requestId: reqID, ok: true } });
    await settle();
    expect(r.querySelector(".toast")).toBeNull();
    s?.close();
  } finally {
    window.confirm = realConfirm;
  }
});

test("a warning on an ok=true result reaches the DM's toast", async () => {
  const { r, s, sock } = await dmTable({
    "/api/maps": { cellPx: 64, maps: [{ id: "shrine", name: "Shrine", gridWidth: 1, gridHeight: 1, cellPx: 64 }] },
  });
  byText(r, "Load Shrine")!.click();
  await settle();
  const reqID = JSON.parse(sock.sent[0]!).requestId as string;
  sock.deliver({
    result: {
      requestId: reqID, ok: true, sequence: "2",
      warnings: [
        `square 0,0 names art "absent-art", which is not installed`,
        `square 1,0 names art "also-absent", which is not installed`,
      ],
    },
  });
  await settle();

  // Assert the toast EXISTS before asserting its text. Without this, reverting
  // act's toast line makes querySelector return null, `?.textContent` undefined,
  // and the assertion dies with "Received value must be an array type" -- which
  // says nothing about what broke, in a repo whose failure messages are essays.
  const toast = r.querySelector(".toast");
  expect(toast).not.toBeNull();
  // The WHOLE rendered string, not a substring of it. `toContain("absent-art")`
  // cannot see the separator, so join("; ") -> join("") or join(",") would live
  // -- and with more than one warning that is the difference between a readable
  // line and a run-on. Two warnings, so the separator is actually exercised.
  expect(toast!.textContent).toBe(
    `square 0,0 names art "absent-art", which is not installed; ` +
      `square 1,0 names art "also-absent", which is not installed`,
  );
  s?.close();
});

// REMOVED 2026-08-03: "a player with no token on the board clicks the board
// harmlessly". It claimed the socket staying silent pinned the `if (cmd)`
// guard at app.ts:104. It did not — wire.send dereferences cmd.requestId on
// the null and throws first, so the socket is silent with OR without the
// guard, and happy-dom swallows the listener exception. Proven by replacing
// the guard with act(cmd!): that test stayed green and only the one below
// went red. The test below is its correct replacement and was added in the
// same change; this one had been left BESIDE it rather than instead of it.

test("a null move command is never handed to send, even before the socket opens", async () => {
  // `if (cmd)` guards act() against moveCommandFor's null. Dropping the guard
  // is invisible on a live socket — send() throws on the null deep inside the
  // wire and the exception dies unnoticed in a DOM event handler. Before the
  // socket opens it is very visible instead: wire.send answers "not
  // connected" without ever touching the command, and that refusal is shown
  // as a toast. So a page that has not connected yet is where the missing
  // guard announces itself.
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({
    "/api/me": { participantId: "p", name: "Lera", role: "player" },
    "/api/ruleset": { id: "r", name: "R", abilities: [], conditions: [], resources: [] },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  // Deliberately NOT opened. Frames still arrive; the socket is not writable.
  sock.deliver(envelope(1, { sessionStarted: { name: "Night" } }));
  sock.deliver(envelope(2, { sceneCreated: { sceneId: "s1", name: "Hall", gridWidth: 8, gridHeight: 8 } }));
  sock.deliver(envelope(3, { actorAdded: { actor: { actorId: "a1", name: "Lera" } } }));
  sock.deliver(
    envelope(4, {
      actorControlGranted: { actorId: "a1", participantId: "p", kind: "ACTOR_KIND_PARTY_MEMBER" },
    }),
  );
  await settle();

  clickBoard(r, ...squareAt(3, 3));
  await settle();

  expect(sock.sent).toHaveLength(0);
  expect(r.textContent).not.toContain("not connected");
  s?.close();
});

test("the board is painted with a status before any metadata request goes out", async () => {
  // boot() paints once and only THEN issues fetchMe, both synchronously. That
  // ordering is what puts something on screen before the network is touched,
  // and the fetch stub is the seam that can see it: whatever the DOM holds
  // when the first request is made is what a user with a slow connection
  // stares at.
  //
  // This kills the `status = "connecting"` initializer, which was wrongly
  // adjudicated equivalent on the reasoning that both paints happen in one
  // task so nothing can observe the first. Something can: anything boot()
  // calls between them.
  localStorage.setItem("vtt.token", "tok");
  useFakeSocket();
  const r = root();
  let domAtFirstFetch = "";
  const realFetch = globalThis.fetch;
  try {
    // Parameter declared, though unused: a zero-arg stub is not comparable to
    // `typeof fetch` (which carries `preconnect`), and TS2352 fails the
    // typecheck gate even though bun test is perfectly happy. Same shape as
    // stubMetadata above. bun test does not catch this; client:typecheck does.
    globalThis.fetch = (async (_input: RequestInfo | URL) => {
      if (domAtFirstFetch === "") domAtFirstFetch = r.textContent ?? "";
      return new Response("", { status: 404 });
    }) as typeof fetch;
    const s = boot(r);
    await settle();
    expect(domAtFirstFetch).toContain("connecting");
    s?.close();
  } finally {
    globalThis.fetch = realFetch;
  }
});

test("clicking Reconnect redials from the last folded sequence", () => {
  // Status "closed" surfaces the control, and the click redials after the last
  // sequence folded (VTT-398). Without this the app.ts handler body could be
  // emptied and every other test still passed — the button did nothing.
  localStorage.setItem("vtt.token", "tok-1");
  useFakeSocket();
  const r = root();
  const session = boot(r);

  const first = FakeSocket.instances[0]!;
  first.open();
  first.deliver(envelope(7, { sessionStarted: { name: "S" } }));
  first.close(); // the network drops; status becomes "closed"

  const btn = r.querySelector(".reconnect") as HTMLButtonElement | null;
  expect(btn).not.toBeNull();
  btn!.click();

  expect(FakeSocket.instances).toHaveLength(2);
  expect(FakeSocket.instances[1]!.url).toContain("after=7");
  session?.close();
});

test("presence reaches the DM console's grant dropdown", async () => {
  // The SEAM. Everything either side of it is tested — Session keeps the
  // participant list, the console renders whatever it is handed — but the one
  // line joining them was covered by nothing. Replacing it with `[]` left all
  // 438 tests green while making the panel decorative: every controller shows
  // as a raw uuid and the DM can never grant to anybody.
  //
  // That is this branch's own recurring shape: complete everywhere except the
  // seam. The gateway's ToEvent arm was the same bug one layer down.
  localStorage.setItem("vtt.token", "tok-dm");
  stubMetadata({
    "/api/me": { participantId: "p-dm", name: "DM", role: "dm" },
    "/api/ruleset": { id: "r", name: "R", abilities: [], conditions: [], resources: [] },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();

  const r = root();
  const session = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  sock.deliver(envelope(1, { sessionStarted: { name: "Night One" } }));
  sock.deliver(envelope(2, { actorAdded: { actor: { actorId: "act-warden", name: "Warden" } } }));
  sock.deliver({
    presenceSnapshot: {
      present: [{ participantId: "p-lera", displayName: "Lera", state: "PRESENCE_STATE_CONNECTED" }],
    },
  });
  await settle();

  const target = r.querySelector(".grant-target") as HTMLSelectElement | null;
  expect(target).not.toBeNull();
  expect(Array.from(target!.querySelectorAll("option")).map((o) => o.textContent))
    .toEqual(["choose a participant", "Lera"]);

  // The OTHER participants seam, one line over in app.ts: the status header's
  // presence list. It shipped with T5 uncovered by the same omission, and
  // emptying it left every test green — the table would simply look deserted.
  expect(Array.from(r.querySelectorAll(".participant")).map((n) => n.textContent))
    .toEqual(["Lera"]);
  session?.close();
});

// --- the shared join link (plan J5) --------------------------------------

/** Answer /join with one canned response; everything else 404s. */
function stubJoinRoute(status: number, body: string): { bodies: string[] } {
  const bodies: string[] = [];
  globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    const path = new URL(String(input)).pathname;
    if (path !== "/join") return new Response("", { status: 404 });
    bodies.push(String(init?.body ?? ""));
    return new Response(body, { status });
  }) as typeof fetch;
  return { bodies };
}

test("a shared join link with no credential yet asks who you are", async () => {
  // The whole point of the feature: somebody with no invite, no token and no
  // account opens ONE link and is asked a single question.
  setURL("http://localhost/?join=s3cret");
  const r = root();

  const session = boot(r);

  expect(session).toBeNull();
  expect(r.querySelector('[data-field="join-name"]')).not.toBeNull();
  // And emphatically NOT the dead end that used to be the only other branch.
  expect(r.textContent).not.toContain("invite token");
  // The form starts EMPTY and unalarmed. Both halves matter: a prefilled name
  // is somebody else's, and an error box before anything has been tried reads
  // as "this is already broken" to a person who has not typed a character.
  expect(r.querySelector<HTMLInputElement>('[data-field="join-name"]')!.value).toBe("");
  expect(r.querySelector(".error")).toBeNull();
});

test("a stored token wins over the join link, so reopening it does not mint a second you", async () => {
  // THE OPPOSITE PRECEDENCE FROM ?token=, and deliberately so. A ?token= link
  // is an act of re-invitation aimed at one person, so it overrides. A ?join=
  // link is a durable URL that everybody at the table keeps and reopens — if
  // it won, every visit would mint a NEW participant, and the returning player
  // would arrive as a stranger with none of their characters, while the DM
  // watched the roster fill with duplicates nobody can tell apart.
  localStorage.setItem("vtt.token", "tok-mine");
  setURL("http://localhost/?join=s3cret");
  useFakeSocket();
  stubMetadata({});

  const session = boot(root());
  await settle();

  expect(FakeSocket.instances).toHaveLength(1);
  expect(FakeSocket.instances[0]!.url).toContain("token=tok-mine");
  expect(document.querySelector('[data-field="join-name"]')).toBeNull();
  session?.close();
});

test("joining stores the credential, strips the secret from the address bar, and dials", async () => {
  // All three, because each has failed on its own elsewhere in this client:
  // a token that is fetched but not stored means the next reload asks again;
  // a secret left in the URL is a shareable credential in browser history;
  // and a join that never dials leaves a form that looks like it worked.
  setURL("http://localhost/?join=s3cret");
  useFakeSocket();
  const calls: string[] = [];
  const titles: unknown[] = [];
  const original = history.replaceState.bind(history);
  history.replaceState = ((...args: unknown[]) => {
    titles.push(args[1]);
    calls.push(String(args[2]));
    return original(args[0] as never, args[1] as string, args[2] as string);
  }) as typeof history.replaceState;
  const seen = stubJoinRoute(200, JSON.stringify({ token: "tok-joined" }));

  const r = root();
  boot(r);
  r.querySelector<HTMLInputElement>('[data-field="join-name"]')!.value = "Kim";
  r.querySelector<HTMLInputElement>('[data-field="join-name"]')!.dispatchEvent(new Event("input"));
  r.querySelector<HTMLButtonElement>('[data-action="join"]')!.click();
  await settle();

  expect(seen.bodies).toHaveLength(1);
  expect(JSON.parse(seen.bodies[0]!)).toEqual({ secret: "s3cret", displayName: "Kim" });
  expect(localStorage.getItem("vtt.token")).toBe("tok-joined");
  // toHaveLength FIRST. `calls.some(...)` on an empty array is false, so the
  // old form was satisfied by replaceState never being called at all —
  // deleting the strip left all 486 tests passing. The join secret is the more
  // dangerous of the two credentials this client handles: it admits ANYONE, so
  // leaving it in history and in every outbound Referer is worse than leaking
  // one person's token.
  expect(calls).toHaveLength(1);
  expect(calls[0]).not.toContain("join");
  // The same "no title claimed" assertion as the ?token= strip above carries,
  // and for the same reason: two call sites strip two different credentials,
  // and each is the only place its own arguments can be seen.
  expect(titles).toEqual([""]);
  expect(FakeSocket.instances).toHaveLength(1);
  expect(FakeSocket.instances[0]!.url).toContain("token=tok-joined");

  history.replaceState = original;
  FakeSocket.instances[0]!.close();
});

test("a refused join leaves the form up, says why, and stores nothing", async () => {
  // The failure that must not silently half-succeed: storing a credential the
  // server refused would make every later reload dial with a dead token and
  // report a connection problem instead of a closed door.
  setURL("http://localhost/?join=s3cret");
  useFakeSocket();
  stubJoinRoute(403, "gateway: this link is not accepting anyone\n");

  const r = root();
  boot(r);
  r.querySelector<HTMLButtonElement>('[data-action="join"]')!.click();
  await settle();

  expect(r.querySelector('[data-field="join-name"]')).not.toBeNull();
  expect(r.querySelector(".error")!.textContent).toContain("DM");
  expect(localStorage.getItem("vtt.token")).toBeNull();
  expect(FakeSocket.instances).toHaveLength(0);
  // AND THEY CAN TRY AGAIN. The in-flight flag has to be cleared on the way
  // out of a refusal, or the button stays disabled for good and the only
  // recovery from a closed door is reloading the page — which somebody who
  // has just been told "ask your DM" has no reason to think of.
  expect(r.querySelector<HTMLButtonElement>('[data-action="join"]')!.disabled).toBe(false);
});

test("a join refused for a taken name says so, and keeps the name in the box", async () => {
  // VTT-556 VTT-548
  setURL("http://localhost/?join=s3cret");
  useFakeSocket();
  stubJoinRoute(400, "gateway: that name is already taken at this table; choose another\n");

  const r = root();
  boot(r);
  const name = r.querySelector<HTMLInputElement>('[data-field="join-name"]')!;
  name.value = "Kim";
  name.dispatchEvent(new Event("input"));
  r.querySelector<HTMLButtonElement>('[data-action="join"]')!.click();
  await settle();

  const error = r.querySelector(".error")!.textContent;
  expect(error).toBe("that name is already taken at this table; choose another");
  expect(r.querySelector<HTMLInputElement>('[data-field="join-name"]')!.value).toBe("Kim");
  expect(localStorage.getItem("vtt.token")).toBeNull();
  expect(FakeSocket.instances).toHaveLength(0);
  expect(r.querySelector<HTMLButtonElement>('[data-action="join"]')!.disabled).toBe(false);
});

test("Enter while a join is in flight does not mint a second you", async () => {
  // Found reviewing my own wiring rather than by a test, which is why it is
  // here: the double-press guard is the DISABLED BUTTON, and Enter never
  // touches the button. Every post mints a participant, so a second one puts
  // the same person at the table twice holding two credentials — and nothing
  // will ever revoke the spare, because nobody knows it exists.
  setURL("http://localhost/?join=s3cret");
  useFakeSocket();
  const posts: string[] = [];
  let release: (r: Response) => void = () => {};
  globalThis.fetch = (async (_input: RequestInfo | URL, init?: RequestInit) => {
    posts.push(String(init?.body ?? ""));
    // Never settles until this test says so, so the second press lands while
    // the first is genuinely still in flight rather than after it.
    return new Promise<Response>((r) => {
      release = r;
    });
  }) as unknown as typeof fetch;

  const r = root();
  boot(r);
  const typeInto = () => {
    const i = r.querySelector<HTMLInputElement>('[data-field="join-name"]')!;
    i.value = "Kim";
    i.dispatchEvent(new Event("input"));
    return i;
  };
  typeInto();
  r.querySelector<HTMLButtonElement>('[data-action="join"]')!.click();
  await settle();

  // The repaint rebuilt the input, so this is deliberately re-queried: asking
  // the stale element would dispatch at a node no longer in the document and
  // pass whether or not the guard exists.
  // Nothing is reported as wrong while the answer is still outstanding: the
  // submit clears any previous error before it starts, so a retry after a
  // closed door does not sit under the old message while it runs.
  expect(r.querySelector(".error")).toBeNull();

  r.querySelector<HTMLInputElement>('[data-field="join-name"]')!.dispatchEvent(
    new KeyboardEvent("keydown", { key: "Enter" }),
  );
  await settle();

  expect(posts).toHaveLength(1);

  release(new Response(JSON.stringify({ token: "tok-joined" }), { status: 200 }));
  await settle();
  FakeSocket.instances[0]?.close();
});

test("a DM's roster learns about somebody who joins after the console loaded", async () => {
  // The gap the e2e found, and the only test that could: every layer worked —
  // /join minted the spectator, presence announced them, the console rendered
  // a roster — and the roster was read ONCE at boot, so the one person who
  // needed a row of their own was the one person who never had one.
  setURL("http://localhost/?token=tok-dm");
  useFakeSocket();
  let rosterCalls = 0;
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    if (path === "/api/me") {
      return Response.json({ participantId: "p-dm", name: "Ari", role: "dm" });
    }
    if (path === "/api/join-link") return Response.json({ open: true, secret: "s3cret" });
    if (path === "/api/participants") {
      rosterCalls++;
      // FIRST read predates the joiner, exactly as at a real table.
      return Response.json(
        rosterCalls === 1
          ? [{ participantId: "p-dm", name: "Ari", role: "dm" }]
          : [
              { participantId: "p-dm", name: "Ari", role: "dm" },
              { participantId: "p-new", name: "Robin", role: "spectator" },
            ],
      );
    }
    return new Response("", { status: 404 });
  }) as typeof fetch;

  const r = root();
  const session = boot(r);
  await settle();
  const sock = FakeSocket.instances[0]!;
  sock.open();
  await settle();
  expect(rosterCalls).toBe(1);

  // Somebody arrives. Presence is the ONLY signal — no event is appended,
  // because joining is not campaign history.
  sock.deliver({
    presenceChanged: { participantId: "p-new", displayName: "Robin", state: "PRESENCE_STATE_CONNECTED" },
  });
  await settle();

  expect(rosterCalls).toBe(2);
  expect(r.querySelector('[data-action="boot-p-new"]')).not.toBeNull();

  // And it does NOT re-read on every subsequent frame: a console that fetched
  // per event would put a request behind every token move at the table.
  const after = rosterCalls;
  sock.deliver(envelope(9, { sceneCreated: { sceneId: "s9", name: "Vault", gridWidth: 4, gridHeight: 4 } }));
  await settle();
  expect(rosterCalls).toBe(after);

  session?.close();
});

test("a granted spectator's own screen catches up without reconnecting", async () => {
  // The half of promotion that live re-resolution does NOT reach. The server
  // starts accepting this person's commands the moment the DM promotes them —
  // and their browser read its role once, at connect. Without this they can
  // act and their own client offers them nothing to act with: the server says
  // yes to a screen with no controls on it.
  //
  // The server re-announces whom a control change names for this reason, so
  // a presence frame naming ME means "read your role again". Watching the
  // participant LIST cannot serve: they were already present, so it does not
  // change.
  setURL("http://localhost/?token=tok-watcher");
  useFakeSocket();
  let role = "spectator";
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    if (path === "/api/me") {
      return Response.json({ participantId: "p-me", name: "Robin", role });
    }
    return new Response("", { status: 404 });
  }) as typeof fetch;

  const r = root();
  const session = boot(r);
  await settle();
  const sock = FakeSocket.instances[0]!;
  sock.open();
  sock.deliver(envelope(1, { actorAdded: { actor: { actorId: "a1", name: "Ash" } } }));
  sock.deliver(
    envelope(2, {
      actorControlGranted: { actorId: "a1", participantId: "p-me", kind: "ACTOR_KIND_PARTY_MEMBER" },
    }),
  );
  await settle();
  expect(r.querySelector(".player")).toBeNull(); // a spectator watches

  // The DM promotes them elsewhere; the server nudges this connection.
  role = "player";
  sock.deliver({
    presenceChanged: { participantId: "p-me", displayName: "Robin", state: "PRESENCE_STATE_CONNECTED" },
  });
  await settle();

  expect(r.querySelector(".player")).not.toBeNull();

  session?.close();
});

test("only a DM or agent reads the join link, and a refusal does not become an unhandled rejection", async () => {
  // Two properties, both about the routes that are role-gated server-side.
  //
  // A player must not ASK: the request would 403, and getJSON turns a 403 into
  // a thrown error rather than an absence — so asking would cost an unhandled
  // rejection for a panel the player was never going to see.
  setURL("http://localhost/?token=tok-player");
  useFakeSocket();
  const asked: string[] = [];
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    asked.push(path);
    if (path === "/api/me") {
      return Response.json({ participantId: "p-1", name: "Lera", role: "player" });
    }
    if (path === "/api/join-link" || path === "/api/participants") {
      return new Response("gateway: not authorized", { status: 403 });
    }
    return new Response("", { status: 404 });
  }) as typeof fetch;

  const session = boot(root());
  await settle();
  // And still not when presence churns — including a frame naming the player
  // THEMSELVES, which is what a promotion sends. Re-reading your own role is
  // right; asking for a link you may not have is not.
  const sock = FakeSocket.instances[0]!;
  sock.open();
  sock.deliver({
    presenceChanged: { participantId: "p-1", displayName: "Lera", state: "PRESENCE_STATE_CONNECTED" },
  });
  sock.deliver({
    presenceChanged: { participantId: "p-2", displayName: "Ari", state: "PRESENCE_STATE_CONNECTED" },
  });
  await settle();

  expect(asked).toContain("/api/me");
  expect(asked).not.toContain("/api/join-link");
  expect(asked).not.toContain("/api/participants");
  session?.close();
});

test("a DM whose credential is pulled mid-session loses the panels, not the page", async () => {
  // The refusal path that IS reachable: a DM asks legitimately, and by the
  // time the request lands they have been revoked. getJSON throws; without a
  // catch that is an unhandled rejection, and the console keeps rendering a
  // link nobody can use.
  setURL("http://localhost/?token=tok-dm");
  useFakeSocket();
  let allowed = true;
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    if (path === "/api/me") {
      return Response.json({ participantId: "p-dm", name: "Ari", role: "dm" });
    }
    if (path === "/api/join-link") {
      return allowed
        ? Response.json({ open: true, secret: "s3cret" })
        : new Response("gateway: not authorized", { status: 403 });
    }
    if (path === "/api/participants") {
      return allowed
        ? Response.json([{ participantId: "p-dm", name: "Ari", role: "dm" }])
        : new Response("gateway: not authorized", { status: 403 });
    }
    return new Response("", { status: 404 });
  }) as typeof fetch;

  const r = root();
  const session = boot(r);
  await settle();
  expect(r.querySelector('[data-field="join-link"]')).not.toBeNull();

  allowed = false;
  const sock = FakeSocket.instances[0]!;
  sock.open();
  // Names the DM THEMSELVES, so the self-role re-read runs too and its own
  // follow-up refresh is exercised rather than skipped.
  sock.deliver({
    presenceChanged: { participantId: "p-dm", displayName: "Ari", state: "PRESENCE_STATE_CONNECTED" },
  });
  await settle();

  // The panel is gone and the page is still a page.
  expect(r.querySelector('[data-field="join-link"]')).toBeNull();
  expect(r.querySelector(".conn")).not.toBeNull();
  session?.close();
});

test("an AGENT gets the sharing panel too, and a presence frame keeps the roster fresh", async () => {
  // Agents are dm-equivalent for the door and the roster (spec §5), and the
  // role check is written once — so this is the case that proves "once" means
  // both, rather than "dm" with an unreached second clause.
  setURL("http://localhost/?token=tok-agent");
  useFakeSocket();
  let rosterCalls = 0;
  let meCalls = 0;
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    if (path === "/api/me") {
      meCalls++;
      return Response.json({ participantId: "p-a", name: "Aide", role: "agent" });
    }
    if (path === "/api/join-link") return Response.json({ open: false, secret: "s3cret" });
    if (path === "/api/participants") {
      rosterCalls++;
      return Response.json([{ participantId: "p-a", name: "Aide", role: "agent" }]);
    }
    return new Response("", { status: 404 });
  }) as typeof fetch;

  const r = root();
  const session = boot(r);
  await settle();
  expect(r.querySelector('[data-field="join-link"]')).not.toBeNull();
  expect(rosterCalls).toBe(1);

  const sock = FakeSocket.instances[0]!;
  sock.open();
  // A batch naming SOMEBODY ELSE. The roster still has to be re-read — that is
  // the whole newcomer case — even though nothing about this agent changed.
  sock.deliver({
    presenceChanged: { participantId: "p-new", displayName: "Robin", state: "PRESENCE_STATE_CONNECTED" },
  });
  await settle();
  expect(rosterCalls).toBe(2);
  // But NOT a re-read of this agent's own role: the frame names somebody else,
  // and my role cannot have changed because theirs did. A client that re-read
  // /api/me on every presence frame would put a request behind every arrival
  // and departure at the table, for an answer it already has.
  expect(meCalls).toBe(1);

  // And an ordinary EVENT does not: onChange fires per frame, and a roster
  // read behind every token move at the table is not a feature.
  const before = rosterCalls;
  sock.deliver(envelope(4, { sceneCreated: { sceneId: "s4", name: "Attic", gridWidth: 3, gridHeight: 3 } }));
  await settle();
  expect(rosterCalls).toBe(before);

  session?.close();
});

test("a batch naming me AND somebody else still re-reads my own role", async () => {
  // The snapshot every connection gets names everyone, and a promotion's
  // re-announcement can arrive batched with an arrival. A check that only
  // acted when the batch named ME ALONE would skip exactly those.
  setURL("http://localhost/?token=tok-watcher");
  useFakeSocket();
  let meCalls = 0;
  let role = "spectator";
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    if (path === "/api/me") {
      meCalls++;
      return Response.json({ participantId: "p-me", name: "Robin", role });
    }
    return new Response("", { status: 404 });
  }) as typeof fetch;

  const r = root();
  const session = boot(r);
  await settle();
  const sock = FakeSocket.instances[0]!;
  sock.open();
  sock.deliver(envelope(1, { actorAdded: { actor: { actorId: "a1", name: "Ash" } } }));
  sock.deliver(
    envelope(2, {
      actorControlGranted: { actorId: "a1", participantId: "p-me", kind: "ACTOR_KIND_PARTY_MEMBER" },
    }),
  );
  await settle();
  const before = meCalls;

  role = "player";
  sock.deliver({
    presenceSnapshot: {
      present: [
        { participantId: "p-other", displayName: "Ari", state: "PRESENCE_STATE_CONNECTED" },
        { participantId: "p-me", displayName: "Robin", state: "PRESENCE_STATE_CONNECTED" },
      ],
    },
  });
  await settle();

  expect(meCalls).toBe(before + 1);
  expect(r.querySelector(".player")).not.toBeNull();
  // Made a PLAYER, not a dm — so the re-read must not go on to ask for
  // the sharing panel. A role change is a reason to re-check what you may do,
  // not a reason to assume it grew.
  expect(r.querySelector('[data-field="join-link"]')).toBeNull();
  session?.close();
});

test("a network blip keeps the DM's panels; only a refusal takes them away", async () => {
  // Two different failures that getJSON reports the same way (both throw), and
  // they deserve opposite answers. A 403 means "you may not read this" — a
  // revocation mid-session — and dropping the panel is right. A network fault
  // means "this read failed", and dropping the panel for that takes the door
  // and the roster away from a DM who still has every right to them, silently.
  setURL("http://localhost/?token=tok-dm");
  useFakeSocket();
  let mode: "ok" | "blip" | "refused" = "ok";
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    if (path === "/api/me") {
      return Response.json({ participantId: "p-dm", name: "Ari", role: "dm" });
    }
    if (path === "/api/join-link" || path === "/api/participants") {
      if (mode === "blip") throw new TypeError("Failed to fetch");
      if (mode === "refused") return new Response("gateway: not authorized", { status: 403 });
      return path === "/api/join-link"
        ? Response.json({ open: true, secret: "s3cret" })
        : Response.json([{ participantId: "p-dm", name: "Ari", role: "dm" }]);
    }
    return new Response("", { status: 404 });
  }) as typeof fetch;

  const r = root();
  const session = boot(r);
  await settle();
  expect(r.querySelector('[data-field="join-link"]')).not.toBeNull();

  const sock = FakeSocket.instances[0]!;
  sock.open();
  const nudge = (id: string) =>
    sock.deliver({
      presenceChanged: { participantId: id, displayName: "X", state: "PRESENCE_STATE_CONNECTED" },
    });

  // A blip: the panel STAYS. There is nothing new to show, and nothing was
  // withdrawn.
  mode = "blip";
  nudge("p-a");
  await settle();
  expect(r.querySelector('[data-field="join-link"]')).not.toBeNull();

  // A refusal: the panel goes.
  mode = "refused";
  nudge("p-b");
  await settle();
  expect(r.querySelector('[data-field="join-link"]')).toBeNull();

  session?.close();
});

test("a slow roster answer cannot overwrite a fresher one", async () => {
  // Two refreshes can be in flight at once — a grant and an arrival a
  // moment apart — and both assignments are last-writer-wins on COMPLETION,
  // not on issue order. The first read describes the table BEFORE the
  // promotion; if it lands second it repaints a promoted player as the
  // spectator they were, and nothing corrects it until the next presence
  // frame.
  setURL("http://localhost/?token=tok-dm");
  useFakeSocket();
  const gate: ((v: Response) => void)[] = [];
  let rosterCall = 0;
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    if (path === "/api/me") {
      return Response.json({ participantId: "p-dm", name: "Ari", role: "dm" });
    }
    if (path === "/api/join-link") return Response.json({ open: true, secret: "s" });
    if (path === "/api/participants") {
      rosterCall++;
      const body =
        rosterCall === 1
          ? [{ participantId: "p-k", name: "Kim", role: "spectator" }] // the OLD truth
          : [{ participantId: "p-k", name: "Kim", role: "player" }]; // after the promotion
      // Held open so the test decides the ORDER they resolve in.
      return new Promise<Response>((r) => gate.push(() => r(Response.json(body))));
    }
    return new Response("", { status: 404 });
  }) as unknown as typeof fetch;

  const r = root();
  const session = boot(r);
  await settle();
  expect(gate).toHaveLength(1); // the boot read, in flight

  // A presence frame issues a SECOND refresh while the first is outstanding.
  const sock = FakeSocket.instances[0]!;
  sock.open();
  sock.deliver({
    presenceChanged: { participantId: "p-k", displayName: "Kim", state: "PRESENCE_STATE_CONNECTED" },
  });
  await settle();
  expect(gate).toHaveLength(2);

  // The FRESH one lands first, then the stale one. Out of order on purpose:
  // that is the whole scenario, and it is the order a slow first request
  // produces.
  gate[1]!(undefined as never);
  await settle();
  expect(r.querySelector(".roster-row .role")!.textContent).toBe("player");

  gate[0]!(undefined as never);
  await settle();
  expect(r.querySelector(".roster-row .role")!.textContent).toBe("player");

  session?.close();
});

test("a stale refusal cannot clear a panel that has been refreshed since", async () => {
  // The catch path needs the same ticket the success path has. A 403 answering
  // a request issued BEFORE a revocation was undone — or simply before a newer
  // read succeeded — would otherwise pull the door and the roster off a
  // console that had just been told it may have them.
  setURL("http://localhost/?token=tok-dm");
  useFakeSocket();
  const gate: (() => void)[] = [];
  let call = 0;
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    if (path === "/api/me") {
      return Response.json({ participantId: "p-dm", name: "Ari", role: "dm" });
    }
    if (path === "/api/participants") {
      return Response.json([{ participantId: "p-dm", name: "Ari", role: "dm" }]);
    }
    if (path === "/api/join-link") {
      call++;
      const n = call;
      return new Promise<Response>((resolve, reject) => {
        gate.push(() => {
          // The FIRST read is refused; the second succeeds.
          if (n === 1) reject(new Error("metadata: forbidden — this role may not read that"));
          else resolve(Response.json({ open: true, secret: "s3cret" }));
        });
      });
    }
    return new Response("", { status: 404 });
  }) as unknown as typeof fetch;

  const r = root();
  const session = boot(r);
  await settle();

  const sock = FakeSocket.instances[0]!;
  sock.open();
  sock.deliver({
    presenceChanged: { participantId: "p-x", displayName: "X", state: "PRESENCE_STATE_CONNECTED" },
  });
  await settle();
  expect(gate).toHaveLength(2);

  // The fresh read succeeds, THEN the stale refusal arrives.
  gate[1]!();
  await settle();
  expect(r.querySelector('[data-field="join-link"]')).not.toBeNull();

  gate[0]!();
  await settle();
  expect(r.querySelector('[data-field="join-link"]')).not.toBeNull();

  session?.close();
});

test("a stale join-link answer cannot overwrite a fresher one", async () => {
  // The success path's twin of the roster test above. A door read issued
  // before the DM closed the door, landing after the read that saw it shut,
  // repaints the console as OPEN — and the DM believes the link is live.
  setURL("http://localhost/?token=tok-dm");
  useFakeSocket();
  const gate: (() => void)[] = [];
  let call = 0;
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    if (path === "/api/me") {
      return Response.json({ participantId: "p-dm", name: "Ari", role: "dm" });
    }
    if (path === "/api/participants") {
      return Response.json([{ participantId: "p-dm", name: "Ari", role: "dm" }]);
    }
    if (path === "/api/join-link") {
      call++;
      const open = call === 1; // the first read saw it open; it has since shut
      return new Promise<Response>((resolve) => {
        gate.push(() => resolve(Response.json({ open, secret: "s3cret" })));
      });
    }
    return new Response("", { status: 404 });
  }) as unknown as typeof fetch;

  const r = root();
  const session = boot(r);
  await settle();
  const sock = FakeSocket.instances[0]!;
  sock.open();
  sock.deliver({
    presenceChanged: { participantId: "p-x", displayName: "X", state: "PRESENCE_STATE_CONNECTED" },
  });
  await settle();
  expect(gate).toHaveLength(2);

  gate[1]!(); // the fresh answer: the door is SHUT
  await settle();
  expect(r.querySelector(".door-state")!.textContent).toBe("door: closed");

  gate[0]!(); // the stale answer: it was open when this was asked
  await settle();
  expect(r.querySelector(".door-state")!.textContent).toBe("door: closed");

  session?.close();
});

test("a refusal DOES clear the roster, and a stale one does not", async () => {
  // Both directions of the roster's catch. Without the first, a revoked DM
  // keeps promote buttons that no longer work; without the second, a refusal
  // answering an old request pulls the panel off a console that has since been
  // told it may have it.
  setURL("http://localhost/?token=tok-dm");
  useFakeSocket();
  const gate: (() => void)[] = [];
  let call = 0;
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    if (path === "/api/me") {
      return Response.json({ participantId: "p-dm", name: "Ari", role: "dm" });
    }
    if (path === "/api/join-link") return Response.json({ open: true, secret: "s" });
    if (path === "/api/participants") {
      call++;
      const n = call;
      return new Promise<Response>((resolve, reject) => {
        gate.push(() => {
          // Reads 2 AND 3 are refused. Read 3 is the one that lands stale,
          // behind read 4's success — a refusal arriving late is the case the
          // ticket exists for, and an earlier version of this test made the
          // stale one a SUCCESS, so the clause was never exercised.
          if (n === 2 || n === 3) {
            reject(new Error("metadata: forbidden — this role may not read that"));
          } else {
            resolve(Response.json([{ participantId: "p-dm", name: "Ari", role: "dm" }]));
          }
        });
      });
    }
    return new Response("", { status: 404 });
  }) as unknown as typeof fetch;

  const r = root();
  const session = boot(r);
  await settle();
  gate[0]!();
  await settle();
  expect(r.querySelector(".roster-row")).not.toBeNull();

  // A LIVE refusal clears it.
  const sock = FakeSocket.instances[0]!;
  sock.open();
  sock.deliver({
    presenceChanged: { participantId: "p-x", displayName: "X", state: "PRESENCE_STATE_CONNECTED" },
  });
  await settle();
  gate[1]!();
  await settle();
  expect(r.querySelector(".roster-row")).toBeNull();

  // Now a fresh success, then a STALE refusal behind it: the panel stays.
  sock.deliver({
    presenceChanged: { participantId: "p-y", displayName: "Y", state: "PRESENCE_STATE_CONNECTED" },
  });
  await settle();
  sock.deliver({
    presenceChanged: { participantId: "p-z", displayName: "Z", state: "PRESENCE_STATE_CONNECTED" },
  });
  await settle();
  expect(gate).toHaveLength(4);
  gate[3]!(); // read 4: fresh success, the panel comes back
  await settle();
  expect(r.querySelector(".roster-row")).not.toBeNull();
  gate[2]!(); // read 3: a REFUSAL, now stale — it must not pull the panel again
  await settle();
  expect(r.querySelector(".roster-row")).not.toBeNull();

  session?.close();
});

// --- the spectator's perch (visibility spec §3.1.1) -------------------------

/** Boot at a seeded table under one role, and return the root plus the socket. */
async function tableAs(role: string) {
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({
    "/api/me": { participantId: "p", name: "Watcher", role },
    "/api/ruleset": { id: "r", name: "R", abilities: [], conditions: [], resources: [] },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  // A spectator opens on nobody and is sent no entry (VTT-369, VTT-341).
  if (role === "spectator") opensOn(sock, "");
  else {
    if (role === "player") opensOn(sock, "a1");
    seedTable(sock);
  }
  await settle();
  return { r, s, sock };
}

test("a player who controls a party member, the DM and the agent are offered no shoulder", async () => {
  // A window chooses a shoulder by this control as a spectator (SPEC-022): the
  // DM and the agent are sent the world, and a player switches by chip or by
  // token.
  //
  // All four roles in one test on purpose: the positive and the negative
  // differ by one branch, and a test that only asserted the spectator's
  // control would pass an app.ts that rendered it for everybody.
  const watcher = await tableAs("spectator");
  expect(watcher.r.querySelector(".perch")).not.toBeNull();
  watcher.s?.close();

  for (const role of ["player", "dm", "agent"]) {
    const other = await tableAs(role);
    expect(other.r.querySelector(".perch")).toBeNull();
    expect(other.r.textContent).not.toContain("Perched on");
    other.s?.close();
  }

  // The gateway sends the DM and the agent no set (VTT-401); this pins the client.
  for (const role of ["dm", "agent"]) {
    const other = await tableAs(role);
    other.sock.deliver(watchableNone([["a1", "Lera"]]));
    await settle();
    expect(other.r.querySelectorAll(".dm").length).toBe(1);
    expect(other.r.querySelectorAll(".perch").length).toBe(0);
    other.s?.close();
  }
});

// VTT-405
test("choosing a shoulder sends set_viewpoint over the wire", async () => {
  // THE SEAM. Everything either side of it is tested — the builder makes the
  // command, the control offers the party — and the one line joining them was
  // covered by nothing, which is this branch's recurring shape.
  const { r, s, sock } = await tableAs("spectator");
  const asme = Array.from(r.querySelectorAll(".perch .shoulder"))
    .find((b) => b.textContent === "Lera") as HTMLButtonElement;
  expect(asme).toBeDefined();
  asme.click();
  await settle();

  expect(sock.sent).toHaveLength(1);
  const cmd = JSON.parse(sock.sent[0]!);
  expect(cmd).toHaveProperty("setViewpoint");
  expect(cmd.setViewpoint).toMatchObject({ actorId: "a1" });
  s?.close();
});

// VTT-604
test("the indicator follows the SERVER's answer, never the click", async () => {
  // The indicator names what the last ViewpointChanged named; a refused perch
  // brings none, so it still says nobody, and the refusal is shown (VTT-407).
  const { r, s, sock } = await tableAs("spectator");
  const asme = Array.from(r.querySelectorAll(".perch .shoulder"))
    .find((b) => b.textContent === "Lera") as HTMLButtonElement;
  asme.click();
  await settle();
  const reqID = JSON.parse(sock.sent[0]!).requestId as string;
  sock.deliver({ result: { requestId: reqID, ok: false, error: "not a party member" } });
  await settle();

  expect(r.querySelector(".perch .perched-on")?.textContent).toBe("Perched on: nobody");
  expect(r.querySelector(".toast")?.textContent).toBe("not a party member");
  s?.close();
});

// VTT-407
test("a ViewpointChanged moves the indicator", async () => {
  const { r, s, sock } = await tableAs("spectator");
  const asme = Array.from(r.querySelectorAll(".perch .shoulder"))
    .find((b) => b.textContent === "Lera") as HTMLButtonElement;
  asme.click();
  await settle();
  const reqID = JSON.parse(sock.sent[0]!).requestId as string;
  sock.deliver({ result: { requestId: reqID, ok: true } });
  sock.deliver({ viewpointChanged: { actorId: "a1" } });
  seedTable(sock);
  await settle();

  expect(r.querySelector(".perch .perched-on")?.textContent).toBe("Perched on: Lera");
  s?.close();
});

test("an accepted perch CLEARS the refusal the last one left up", async () => {
  // The success arm of switchTo's toast, which the refusal tests above cannot
  // see: they only ever assert that a refusal APPEARS, and a success that
  // wrote some other string — or left the old refusal standing — would satisfy
  // every one of them. A watcher who is told "not a party member"
  // while sitting on the shoulder the server just granted them has been handed
  // the same contradiction the indicator exists to prevent, and would have no
  // reason to trust either line again.
  //
  // The refusal FIRST, deliberately: asserting only that an accepted perch
  // shows no toast would also pass on a page that never had one, so the
  // clearing is what is actually pinned.
  const { r, s, sock } = await tableAs("spectator");
  const shoulder = () =>
    Array.from(r.querySelectorAll(".perch .shoulder"))
      .find((b) => b.textContent === "Lera") as HTMLButtonElement;
  shoulder().click();
  await settle();
  sock.deliver({
    result: { requestId: JSON.parse(sock.sent[0]!).requestId as string, ok: false, error: "not a party member" },
  });
  await settle();
  expect(r.querySelector(".toast")?.textContent).toBe("not a party member");

  shoulder().click();
  await settle();
  sock.deliver({ result: { requestId: JSON.parse(sock.sent[1]!).requestId as string, ok: true } });
  await settle();

  expect(r.querySelector(".toast")).toBeNull();
  s?.close();
});

// VTT-397, VTT-398
test("a spectator's reconnect names the log it watches and re-sends nothing", async () => {
  const { r, s, sock } = await tableAs("spectator");
  sock.deliver({ viewpointChanged: { actorId: "a1" } });
  seedTable(sock);
  await settle();

  sock.close();
  await settle();
  (r.querySelector(".reconnect") as HTMLButtonElement).click();
  await settle();

  const redial = FakeSocket.instances[1]!;
  expect(new URL(redial.url).searchParams.get("log")).toBe("a1");
  expect(new URL(redial.url).searchParams.get("after")).toBe("5");
  redial.open();
  await settle();
  expect(redial.sent).toHaveLength(0);
  expect(s!.events).toHaveLength(5);
  s?.close();
});

// VTT-405
test("'no shoulder' reaches the wire, and is not quietly skipped", async () => {
  // THE THIRD BEHAVIOUR, and the plan calls it the one most likely to be got
  // wrong. Everything either side of this seam is pinned — the builder makes a
  // real command for "" (commands.test.ts), the control calls back with ""
  // (spectator-view.test.ts) — and the app is where an `if (id === "") return`
  // would hide, leaving a watcher with no way to stop seeing and every test
  // still green.
  const { r, s, sock } = await tableAs("spectator");
  (r.querySelector(".perch .unperch") as HTMLButtonElement).click();
  await settle();

  expect(sock.sent).toHaveLength(1);
  const cmd = JSON.parse(sock.sent[0]!);
  expect(cmd).toHaveProperty("setViewpoint");
  // protojson omits the empty scalar, so the ARM is what carries the meaning.
  expect(cmd.setViewpoint).not.toHaveProperty("actorId");
  s?.close();
});

// --- one log at a time -------------------------------------------------------

/** Boot under one role and open the socket, sending nothing. */
async function dialAs(role: string) {
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({
    "/api/me": { participantId: "p", name: "Watcher", role },
    "/api/ruleset": { id: "r", name: "R", abilities: [], conditions: [], resources: [] },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  await settle();
  return { r, s, sock };
}

/** A second party member's log, which opens a session and scene s1 again. */
function seedBram(sock: FakeSocket) {
  sock.deliver(envelope(1, { sessionStarted: { name: "Night" } }));
  sock.deliver(envelope(2, { sceneCreated: { sceneId: "s1", name: "Crypt", gridWidth: 8, gridHeight: 8 } }));
  sock.deliver(envelope(3, { actorAdded: { actor: { actorId: "a2", name: "Bram" } } }));
  sock.deliver(envelope(4, { actorControlGranted: { actorId: "a2", participantId: "p", kind: "ACTOR_KIND_PARTY_MEMBER" } }));
  sock.deliver(envelope(5, { tokenPlaced: { tokenId: "t2", sceneId: "s1", actorId: "a2", position: { x: 2, y: 2 } } }));
}

const viewpointFrame = (actorId: string): Frame => ({ viewpointChanged: actorId === "" ? {} : { actorId } });

// VTT-394
test("a switch to a log that opens a session and a scene the first held shows the second log's board", async () => {
  for (const role of ["player", "spectator"]) {
    const { r, s, sock } = await dialAs(role);
    sock.deliver(viewpointFrame("a1"));
    seedTable(sock);
    sock.deliver(viewpointFrame("a2"));
    seedBram(sock);
    await settle();

    expect(r.textContent).not.toContain("Cannot fold the log");
    expect(s!.state.Scenes["s1"]?.Name).toBe("Crypt");
    expect(s!.state.Tokens["t2"]).toBeDefined();
    expect(s!.state.Tokens["t1"]).toBeUndefined();
    expect(r.querySelector(".grid")).not.toBeNull();
    s?.close();
  }
});

test("a first dial that fails leaves the page offering Reconnect", async () => {
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({ "/api/me": { participantId: "p", name: "Watcher", role: "spectator" } });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.onerror?.();
  sock.close();
  await settle();
  expect(r.querySelector(".reconnect")).not.toBeNull();
  s?.close();
});

test("a fold failure is drawn as soon as it happens, not at the next paint", async () => {
  const { r, s, sock } = await dialAs("spectator");
  sock.deliver(envelope(1, { tokenMoved: { tokenId: "ghost", sceneId: "s", to: { x: 1, y: 1 } } }));
  expect(r.querySelector(".fatal")?.textContent).toContain("ghost");
  s?.close();
});

// VTT-394
test("a spectator who switches to nobody is shown no board", async () => {
  const { r, s, sock } = await dialAs("spectator");
  sock.deliver(viewpointFrame("a1"));
  seedTable(sock);
  await settle();
  expect(r.querySelector(".grid")).not.toBeNull();

  sock.deliver(viewpointFrame(""));
  await settle();
  expect(s!.events).toHaveLength(0);
  expect(r.querySelector(".grid")).toBeNull();
  expect(r.textContent).toContain("No scene yet.");
  s?.close();
});

// VTT-394, VTT-395
test("a redial the gateway opens on another log, or on the held log from its first entry, shows that log folded from its first entry", async () => {
  const redialed = async (opensOn: string) => {
    const { r, s, sock } = await dialAs("player");
    sock.deliver(viewpointFrame("a1"));
    seedTable(sock);
    await settle();
    sock.close();
    await settle();
    (r.querySelector(".reconnect") as HTMLButtonElement).click();
    const redial = FakeSocket.instances[1]!;
    redial.open();
    redial.deliver(viewpointFrame(opensOn));
    if (opensOn === "a2") seedBram(redial);
    else seedTable(redial);
    await settle();
    expect(r.textContent).not.toContain("Cannot fold the log");
    expect(s!.events).toHaveLength(5);
    return { s, r };
  };

  const other = await redialed("a2");
  expect(other.s!.state.Tokens["t2"]).toBeDefined();
  expect(other.s!.state.Tokens["t1"]).toBeUndefined();
  other.s?.close();

  const same = await redialed("a1");
  expect(same.s!.state.Tokens["t1"]).toMatchObject({ X: 1, Y: 1 });
  same.s?.close();
});

// VTT-396
test("a redial the gateway opens on the held log after its cursor keeps what was folded", async () => {
  const { r, s, sock } = await dialAs("player");
  sock.deliver(viewpointFrame("a1"));
  seedTable(sock);
  await settle();
  sock.close();
  await settle();
  (r.querySelector(".reconnect") as HTMLButtonElement).click();
  const redial = FakeSocket.instances[1]!;
  redial.open();
  redial.deliver(viewpointFrame("a1"));
  redial.deliver(envelope(6, { tokenMoved: { tokenId: "t1", sceneId: "s1", to: { x: 3, y: 3 } } }));
  await settle();

  expect(r.textContent).not.toContain("Cannot fold the log");
  expect(s!.events).toHaveLength(6);
  expect(s!.state.Scenes["s1"]?.Name).toBe("Hall");
  expect(s!.state.Tokens["t1"]).toMatchObject({ X: 3, Y: 3 });
  expect(r.querySelector(".grid")).not.toBeNull();
  s?.close();
});

// VTT-407
test("the window follows the ViewpointChanged, not the command's result", async () => {
  const { r, s, sock } = await tableAs("spectator");
  const lera = () => Array.from(r.querySelectorAll(".perch .shoulder"))
    .find((b) => b.textContent === "Lera") as HTMLButtonElement;
  lera().click();
  await settle();
  sock.deliver({ result: { requestId: JSON.parse(sock.sent[0]!).requestId as string, ok: true } });
  await settle();
  expect(r.querySelector(".perch .perched-on")?.textContent).toBe("Perched on: nobody");

  sock.deliver(viewpointFrame("a1"));
  seedTable(sock);
  await settle();
  expect(r.querySelector(".perch .perched-on")?.textContent).toBe("Perched on: Lera");
  expect(sock.sent).toHaveLength(1);
  s?.close();
});

// --- a player switches between the party members they may watch -----------

/**
 * A player at playerTableWithDoor's 4x4 scale (120 px per cell from x=80),
 * holding Lera (a1) at (1,1) and Bram (a2) at (1,0), opened on `viewpoint`.
 */
async function twoMemberTable(viewpoint: string, set: [string, string][], abilities: { id: string }[] = []) {
  const references = abilityRefs(...abilities.map((a) => a.id));
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({
    "/api/me": { participantId: "p", name: "Mira", role: "player" },
    "/api/ruleset": { id: "r", name: "R", abilities, conditions: [], resources: [], places: [NOVEMBER] },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  opensOn(sock, viewpoint, set);
  sock.deliver(envelope(1, { sessionStarted: { name: "Night" } }));
  sock.deliver(envelope(2, { sceneCreated: { sceneId: "s1", name: "Hall", gridWidth: 4, gridHeight: 4 } }));
  sock.deliver(envelope(3, { actorAdded: { actor: { actorId: "a1", name: "Lera", teamId: "crew", references } } }));
  sock.deliver(envelope(4, { actorControlGranted: { actorId: "a1", participantId: "p", kind: "ACTOR_KIND_PARTY_MEMBER" } }));
  sock.deliver(envelope(5, { actorAdded: { actor: { actorId: "a2", name: "Bram", teamId: "crew", references } } }));
  sock.deliver(envelope(6, { actorControlGranted: { actorId: "a2", participantId: "p", kind: "ACTOR_KIND_PARTY_MEMBER" } }));
  sock.deliver(envelope(7, { tokenPlaced: { tokenId: "t1", sceneId: "s1", actorId: "a1", position: { x: 1, y: 1 } } }));
  sock.deliver(envelope(8, { tokenPlaced: { tokenId: "t2", sceneId: "s1", actorId: "a2", position: { x: 1, y: 0 } } }));
  await settle();
  return { r, s, sock };
}

const chips = (r: HTMLElement) =>
  Array.from(r.querySelector(".player .row")?.querySelectorAll("button") ?? []);

// VTT-918, VTT-404
test("a player is offered exactly the party members the set names", async () => {
  // The fold shows Bram under this player's control, and the set names a Quill
  // the fold has never introduced: the chips are the set's.
  const { r, s } = await twoMemberTable("a1", [["a1", "Lera"], ["a3", "Quill"]]);
  expect(chips(r).map((b) => b.textContent)).toEqual(["Lera", "Quill"]);
  expect(chips(r).map((b) => b.className)).toEqual(["chip sel", "chip"]);
  s?.close();
});

// VTT-918 VTT-606
test("sets that drop a party member before /api/me answers leave the window offering the last one, and no toast", async () => {
  localStorage.setItem("vtt.token", "tok");
  let answerMe: (r: Response) => void = () => {};
  const routes: Record<string, unknown> = {
    "/api/ruleset": { id: "r", name: "R", abilities: [], conditions: [], resources: [] },
    "/api/adventures": { adventures: [] },
  };
  globalThis.fetch = (async (input: RequestInfo | URL) => {
    const path = new URL(String(input)).pathname;
    if (path === "/api/me") return new Promise<Response>((r) => (answerMe = r));
    return path in routes ? Response.json(routes[path]) : new Response("", { status: 404 });
  }) as typeof fetch;
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  opensOn(sock, "a1", [["a1", "Lera"], ["a2", "Bram"]]);
  sock.deliver({ watchableChanged: { actors: [{ actorId: "a1", name: "Lera" }] } });
  seedTable(sock);
  answerMe(Response.json({ participantId: "p", name: "Mira", role: "player" }));
  await settle();
  expect(chips(r).map((b) => b.textContent)).toEqual(["Lera"]);
  expect(r.querySelector(".toast")).toBeNull();
  s?.close();
});

// VTT-405, VTT-1472
test("a player switches by a button and by a click on the token", async () => {
  const { r, s, sock } = await twoMemberTable("a1", [["a1", "Lera"], ["a2", "Bram"]]);
  chips(r).find((b) => b.textContent === "Bram")!.click();
  await settle();
  clickBoard(r, 210, 10);
  await settle();

  const sent = sock.sent.map((raw) => JSON.parse(raw));
  expect(sent).toHaveLength(2);
  for (const cmd of sent) expect(cmd.setViewpoint).toMatchObject({ actorId: "a2" });
  s?.close();
});

test("a DM's chips pick from the fold and send nothing, and the board moves the pick", async () => {
  // Only a player switches by a chip; a DM acts as any actor and watches the world.
  const { r, s, sock } = await tableAs("dm");
  chips(r).find((b) => b.textContent === "Lera")!.click();
  await settle();
  expect(sock.sent).toHaveLength(0);
  expect(chips(r).find((b) => b.textContent === "Lera")!.className).toBe("chip sel");
  clickBoard(r, ...squareAt(3, 3));
  await settle();
  expect(JSON.parse(sock.sent[0]!).moveToken).toMatchObject({ tokenId: "t1", to: { x: 3, y: 3 } });
  s?.close();
});

test("a DM's board click before any chip moves the actor granted to them", async () => {
  const { r, s, sock } = await tableAs("dm");
  clickBoard(r, ...squareAt(3, 3));
  await settle();
  expect(sock.sent).toHaveLength(1);
  expect(JSON.parse(sock.sent[0]!).moveToken).toMatchObject({ tokenId: "t1", to: { x: 3, y: 3 } });
  s?.close();
});

test("a player's armed ability stays armed, and a switch disarms it", async () => {
  const poke = { id: "poke", name: "Poke", range: 1, maxTargets: 1, usage: { kind: "atWill" } };
  const { r, s, sock } = await twoMemberTable("a1", [["a1", "Lera"], ["a2", "Bram"]], [poke]);
  Array.from(r.querySelectorAll(".player button")).find((b) => b.textContent === "Poke")!.dispatchEvent(
    new MouseEvent("click", { bubbles: true }),
  );
  await settle();
  expect(r.querySelector(".player")!.textContent).toContain("Targets (range 1)");

  sock.deliver({ viewpointChanged: { actorId: "a2" } });
  sock.deliver(envelope(1, { sessionStarted: { name: "Night" } }));
  sock.deliver(envelope(2, { sceneCreated: { sceneId: "s1", name: "Hall", gridWidth: 4, gridHeight: 4 } }));
  sock.deliver(envelope(3, { actorAdded: { actor: { actorId: "a2", name: "Bram", references: abilityRefs("poke") } } }));
  sock.deliver(envelope(4, { actorControlGranted: { actorId: "a2", participantId: "p", kind: "ACTOR_KIND_PARTY_MEMBER" } }));
  sock.deliver(envelope(5, { tokenPlaced: { tokenId: "t2", sceneId: "s1", actorId: "a2", position: { x: 1, y: 0 } } }));
  await settle();
  expect(r.querySelector(".player")!.textContent).toContain("Poke");
  expect(r.querySelector(".player")!.textContent).not.toContain("Targets");
  s?.close();
});

// VTT-1162
test("a player's board click with an ability armed sends nothing, and moves once it is disarmed", async () => {
  const poke = { id: "poke", name: "Poke", range: 1, maxTargets: 1, usage: { kind: "atWill" } };
  const { r, s, sock } = await twoMemberTable("a1", [["a1", "Lera"], ["a2", "Bram"]], [poke]);
  const press = () => Array.from(r.querySelectorAll(".player button")).find((b) => b.textContent === "Poke")!
    .dispatchEvent(new MouseEvent("click", { bubbles: true }));
  press();
  await settle();
  clickBoard(r, 330, 250);
  await settle();
  expect(sock.sent).toEqual([]);
  press();
  await settle();
  clickBoard(r, 330, 250);
  await settle();
  expect(sock.sent.map((raw) => JSON.parse(raw).moveToken?.to)).toEqual([{ x: 2, y: 2 }]);
  s?.close();
});

/** answering runs body with window.confirm answering `answer`, and hands it the questions asked. */
async function answering(answer: boolean, body: (asked: string[]) => Promise<void>) {
  const realConfirm = window.confirm;
  const asked: string[] = [];
  window.confirm = ((m: string) => { record(asked, m); return answer; }) as typeof window.confirm;
  try {
    await body(asked);
  } finally {
    window.confirm = realConfirm;
  }
}

const POKE = {
  id: "poke", name: "Poke", range: 1, maxTargets: 1, usage: { kind: "atWill" },
  aimAt: ["own_team", "allied", "neutral", "enemy"],
};
const pressPoke = (r: HTMLElement) => Array.from(r.querySelectorAll(".player .sheet button"))
  .find((b) => b.textContent === "Poke")!.dispatchEvent(new MouseEvent("click", { bubbles: true }));
const targetButton = (r: HTMLElement, name: string) =>
  Array.from(r.querySelectorAll<HTMLButtonElement>('.player [data-action="use-ability"]')).find((b) => b.textContent === name)!;
const sentCommands = (sock: FakeSocket) =>
  sock.sent.map((raw) => { const { requestId: _, ...rest } = JSON.parse(raw); return rest; });

// VTT-1221 VTT-1310 VTT-1312
test("a player's armed click on a party member's token, and a press of their button, ask, then send the use and disarm", async () => {
  const { r, s, sock } = await twoMemberTable("a1", [["a1", "Lera"], ["a2", "Bram"]], [POKE]);
  const use = { useAbility: { actorId: "a1", abilityId: "poke", targetIds: ["a2"] } };
  await answering(true, async (asked) => {
    pressPoke(r);
    await settle();
    clickBoard(r, 210, 10);
    await settle();
    expect(asked).toEqual(["Use Poke on Bram?"]);
    expect(sentCommands(sock)).toEqual([use]);
    expect(r.querySelector(".player")!.textContent).not.toContain("Targets");

    pressPoke(r);
    await settle();
    targetButton(r, "Bram").click();
    await settle();
    expect(asked).toEqual(["Use Poke on Bram?", "Use Poke on Bram?"]);
    expect(sentCommands(sock)).toEqual([use, use]);
    expect(r.querySelector(".player")!.textContent).not.toContain("Targets");
  });
  s?.close();
});

// VTT-1310
test("answered no, a player's armed click on a party member's token and a press of their button send nothing and stay armed", async () => {
  const { r, s, sock } = await twoMemberTable("a1", [["a1", "Lera"], ["a2", "Bram"]], [POKE]);
  await answering(false, async (asked) => {
    pressPoke(r);
    await settle();
    clickBoard(r, 210, 10);
    await settle();
    targetButton(r, "Bram").click();
    await settle();
    expect(asked).toEqual(["Use Poke on Bram?", "Use Poke on Bram?"]);
    expect(sock.sent).toEqual([]);
    expect(r.querySelector(".player")!.textContent).toContain("Targets (range 1)");
  });
  s?.close();
});

// VTT-1221 VTT-1311
test("a player's armed click on the watched character's own token aims at them, with no question", async () => {
  const { r, s, sock } = await twoMemberTable("a1", [["a1", "Lera"], ["a2", "Bram"]], [POKE]);
  await answering(false, async (asked) => {
    pressPoke(r);
    await settle();
    clickBoard(r, 210, 130);
    await settle();
    expect(asked).toEqual([]);
    expect(sentCommands(sock)).toEqual([{ useAbility: { actorId: "a1", abilityId: "poke", targetIds: ["a1"] } }]);
    expect(r.querySelector(".player")!.textContent).not.toContain("Targets");
  });
  s?.close();
});

// VTT-1222
test("a player's armed click on a party member's token out of reach sends nothing, and switches once disarmed", async () => {
  const { r, s, sock } = await twoMemberTable("a1", [["a1", "Lera"], ["a2", "Bram"]], [POKE]);
  sock.deliver(envelope(9, { tokenMoved: { tokenId: "t2", sceneId: "s1", to: { x: 3, y: 3 } } }));
  await settle();
  await answering(true, async (asked) => {
    pressPoke(r);
    await settle();
    clickBoard(r, ...squareAt(3, 3, 4, 4));
    await settle();
    expect(asked).toEqual([]);
    expect(sock.sent).toEqual([]);
    expect(r.querySelector(".player")!.textContent).toContain("Targets (range 1)");
    pressPoke(r);
    await settle();
    clickBoard(r, ...squareAt(3, 3, 4, 4));
    await settle();
    expect(sentCommands(sock)).toEqual([{ setViewpoint: { actorId: "a2" } }]);
  });
  s?.close();
});

// VTT-1221 VTT-1311 VTT-888
test("a DM's armed click on a party member's token sends the use with no question, and nothing with doors armed", async () => {
  const { r, s, sock } = await dmTable({
    "/api/ruleset": { id: "r", name: "R", conditions: [], resources: [], places: [NOVEMBER], abilities: [POKE] },
  });
  sock.deliver(envelope(2, { sceneCreated: { sceneId: "s1", name: "Hall", gridWidth: 4, gridHeight: 4 } }));
  sock.deliver(envelope(3, { actorAdded: { actor: { actorId: "g1", name: "Grukk", references: abilityRefs("poke") } } }));
  sock.deliver(envelope(4, { actorControlGranted: { actorId: "g1", participantId: "p-dm", kind: "ACTOR_KIND_NON_PARTY" } }));
  sock.deliver(envelope(5, { tokenPlaced: { tokenId: "tg", sceneId: "s1", actorId: "g1", position: { x: 1, y: 1 } } }));
  sock.deliver(envelope(6, { actorAdded: { actor: { actorId: "a1", name: "Lera", kind: "ACTOR_KIND_PARTY_MEMBER" } } }));
  sock.deliver(envelope(7, { tokenPlaced: { tokenId: "t1", sceneId: "s1", actorId: "a1", position: { x: 2, y: 1 } } }));
  await settle();
  byText(r, "Grukk")!.click();
  await settle();
  await answering(false, async (asked) => {
    pressPoke(r);
    await settle();
    arm(r);
    await settle();
    clickBoard(r, ...squareAt(2, 1, 4, 4));
    await settle();
    expect(sock.sent).toEqual([]);
    expect(r.querySelector(".player")!.textContent).toContain("Targets (range 1)");
    arm(r);
    await settle();
    clickBoard(r, ...squareAt(2, 1, 4, 4));
    await settle();
    expect(asked).toEqual([]);
    expect(sentCommands(sock)).toEqual([{ useAbility: { actorId: "g1", abilityId: "poke", targetIds: ["a1"] } }]);
    expect(r.querySelector(".player")!.textContent).not.toContain("Targets");
  });
  s?.close();
});

// VTT-408
test("a player's move moves the character they watch", async () => {
  const { r, s, sock } = await twoMemberTable("a2", [["a1", "Lera"], ["a2", "Bram"]]);
  clickBoard(r, 330, 250);
  await settle();

  const sent = sock.sent.map((raw) => JSON.parse(raw));
  expect(sent).toHaveLength(1);
  expect(sent[0].moveToken).toMatchObject({ tokenId: "t2", to: { x: 2, y: 2 } });
  s?.close();
});

// VTT-393 VTT-445 VTT-446 VTT-1458
test("no role's window shows a log sequence number", async () => {
  const seqs = [7001, 7002, 7003, 7004, 7005, 7006];
  const shows = (t: string, n: number) =>
    new RegExp(`(?<!\\d)${String(n).replace(/(\d)(?=(\d{3})+$)/g, "$1[,.'\\u0020\\u00a0\\u202f]?")}(?!\\d)`).test(t);
  const panel: Record<string, string> = { spectator: ".perch", player: ".player", dm: ".dm", agent: ".dm" };
  for (const role of ["spectator", "player", "dm", "agent"]) {
    localStorage.setItem("vtt.token", "tok");
    stubMetadata({
      "/api/me": { participantId: "p", name: "Watcher", role },
      "/api/ruleset": { id: "r", name: "R", abilities: [], conditions: [], resources: [] },
      "/api/adventures": { adventures: [] },
    });
    useFakeSocket();
    const r = root();
    const s = boot(r);
    const sock = FakeSocket.instances[0]!;
    sock.open();
    sock.deliver(envelope(7001, { sessionStarted: { name: "Night" } }));
    sock.deliver(envelope(7002, { sceneCreated: { sceneId: "s1", name: "Hall", gridWidth: 8, gridHeight: 8 } }));
    sock.deliver(envelope(7003, { actorAdded: { actor: { actorId: "a1", name: "Lera", kind: "ACTOR_KIND_PARTY_MEMBER" } } }));
    sock.deliver(envelope(7004, { actorControlGranted: { actorId: "a1", participantId: "p", kind: "ACTOR_KIND_PARTY_MEMBER" } }));
    sock.deliver(envelope(7005, { noteUpserted: { key: "n1", title: "Rumour", text: "The well is dry.", visibility: "NOTE_VISIBILITY_PUBLIC" } }));
    sock.deliver(envelope(7006, { narrationAdded: { text: "The lamps gutter.", as: "", anchorFromSeq: "0", anchorToSeq: "0" } }));
    await settle();

    expect(r.querySelector(panel[role]!)).not.toBeNull();
    expect(r.textContent).toContain("The lamps gutter.");
    expect(Array.from(r.querySelectorAll(".feed .mechanical"), (n) => n.textContent))
      .toEqual(["session started — Night", "Lera is in the party"]);
    if (role === "dm" || role === "agent") expect(r.querySelectorAll(".ticker .tick").length).toBe(6);
    else expect(r.querySelectorAll("section.ticker").length).toBe(0);
    const shown = [
      r.textContent ?? "",
      ...Array.from(r.querySelectorAll("[title], [aria-label]")).flatMap((n) => [
        n.getAttribute("title") ?? "",
        n.getAttribute("aria-label") ?? "",
      ]),
    ];
    const leaks = seqs.filter((n) => shown.some((t) => shows(t, n))).map((n) => `${role} shows ${n}`);
    expect(leaks).toEqual([]);
    s?.close();
  }
});

// --- a window perches by its role, whatever its set says ---------------------

/** Boot a player whose sets are delivered by the caller, and return the socket. */
async function playerWithSets() {
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({
    "/api/me": { participantId: "p", name: "Mira", role: "player" },
    "/api/ruleset": { id: "r", name: "R", abilities: [], conditions: [], resources: [] },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  return { r, s, sock };
}

const watchableNone = (actors: [string, string][]) =>
  ({ watchableChanged: { actors: actors.map(([actorId, name]) => ({ actorId, name })), controlsNoPartyMember: true } });

// VTT-917
test("a player's window sent a set saying it controls no party member draws the player panel and no perch", async () => {
  const { r, s, sock } = await playerWithSets();
  sock.deliver(watchableNone([["a1", "Lera"], ["a2", "Bram"]]));
  sock.deliver({ viewpointChanged: {} });
  await settle();

  expect(r.querySelectorAll(".player").length).toBe(1);
  expect(r.querySelectorAll(".perch").length).toBe(0);
  expect(r.querySelectorAll(".shoulder, .unperch").length).toBe(0);
  expect(r.textContent).not.toContain("Whose eyes");
  s?.close();
});

// VTT-917
test("the set's flag leaves a player's window on the player panel", async () => {
  const { r, s, sock } = await playerWithSets();
  opensOn(sock, "a1");
  seedTable(sock);
  await settle();
  expect(r.querySelectorAll(".player").length).toBe(1);
  expect(r.querySelectorAll(".perch").length).toBe(0);

  sock.deliver(watchableNone([["a1", "Lera"]]));
  await settle();
  expect(r.querySelectorAll(".player").length).toBe(1);
  expect(r.querySelectorAll(".perch").length).toBe(0);

  sock.deliver({ watchableChanged: { actors: [{ actorId: "a1", name: "Lera" }] } });
  await settle();
  expect(r.querySelectorAll(".player").length).toBe(1);
  expect(r.querySelectorAll(".perch").length).toBe(0);
  s?.close();
});

// VTT-917
test("a spectator's window perches whatever its set says, and not while it shows why its log cannot fold", async () => {
  const { r, s, sock } = await tableAs("spectator");
  expect(r.querySelectorAll(".perch").length).toBe(1);

  sock.deliver(watchableNone([["a1", "Lera"]]));
  await settle();
  expect(r.querySelectorAll(".perch").length).toBe(1);
  expect(r.querySelectorAll(".player").length).toBe(0);

  sock.deliver({ watchableChanged: { actors: [{ actorId: "a1", name: "Lera" }], controlsNoPartyMember: false } });
  await settle();
  expect(r.querySelectorAll(".perch").length).toBe(1);
  expect(r.querySelectorAll(".player").length).toBe(0);

  sock.deliver(envelope(1, { tokenMoved: { tokenId: "ghost", sceneId: "s", to: { x: 1, y: 1 } } }));
  await settle();
  expect(r.querySelector(".fatal")).not.toBeNull();
  expect(r.querySelectorAll(".perch").length).toBe(0);
  s?.close();
});

// VTT-605
test("a player is told You no longer play and the names of the party members that left, and an unnamed one as an unnamed character", async () => {
  const { r, s, sock } = await playerWithSets();
  await settle();
  opensOn(sock, "a1", [["a1", "Ama"], ["a2", "Bo"]]);
  await settle();
  expect(r.querySelector(".toast")).toBeNull();

  sock.deliver({ watchableChanged: { actors: [{ actorId: "a2", name: "Bo" }] } });
  await settle();
  expect(r.querySelector(".toast")?.textContent).toBe("You no longer play Ama.");

  sock.deliver(watchableNone([["a1", "Ama"], ["a2", "Bo"]]));
  await settle();
  expect(r.querySelector(".toast")?.textContent).toBe("You no longer play Bo.");

  sock.deliver({ watchableChanged: { actors: [
    { actorId: "a3", name: "Cy" }, { actorId: "a4", name: "" }, { actorId: "a5", name: "Di" },
  ] } });
  sock.deliver({ watchableChanged: { actors: [{ actorId: "a5", name: "Di" }] } });
  await settle();
  expect(r.querySelector(".toast")?.textContent).toBe("You no longer play Cy and an unnamed character.");
  s?.close();
});

// VTT-606
test("a spectator's window is told nothing when a party member leaves the set", async () => {
  const watcher = await tableAs("spectator");
  watcher.sock.deliver({ watchableChanged: { actors: [] } });
  await settle();
  expect(watcher.r.querySelector(".perch")).not.toBeNull();
  expect(watcher.r.querySelector(".toast")).toBeNull();
  watcher.s?.close();

  const player = await playerWithSets();
  await settle();
  opensOn(player.sock, "a1");
  player.sock.deliver({ watchableChanged: { actors: [] } });
  await settle();
  expect(player.r.querySelector(".toast")?.textContent).toBe("You no longer play Lera.");
  player.s?.close();
});

// VTT-606
test("a fresh page and a redial sent the same set show no toast", async () => {
  const { r, s, sock } = await playerWithSets();
  await settle();
  opensOn(sock, "a1", [["a1", "Ama"], ["a2", "Bo"]]);
  seedTable(sock);
  await settle();
  expect(r.querySelector(".toast")).toBeNull();

  sock.close();
  await settle();
  (r.querySelector(".reconnect") as HTMLButtonElement).click();
  await settle();
  const redial = FakeSocket.instances[1]!;
  redial.open();
  opensOn(redial, "a1", [["a1", "Ama"], ["a2", "Bo"]]);
  await settle();
  expect(r.querySelector(".toast")).toBeNull();

  redial.deliver({ watchableChanged: { actors: [{ actorId: "a1", name: "Ama" }] } });
  await settle();
  expect(r.querySelector(".toast")?.textContent).toBe("You no longer play Bo.");
  s?.close();
});

// --- a reload keeps the viewpoint, per tab -----------------------------------

const PAIR: [string, string][] = [["a1", "Lera"], ["a2", "Bram"]];
const dialed = (sock: FakeSocket) => new URL(sock.url).searchParams;

// VTT-579
test("a page loaded afresh in the tab dials naming the party member its last page watched, from after 0", async () => {
  const first = await dialAs("player");
  opensOn(first.sock, "a2", PAIR);
  seedBram(first.sock);
  await settle();
  first.s?.close();

  const again = await dialAs("player");
  expect(dialed(again.sock).get("log")).toBe("a2");
  expect(dialed(again.sock).get("after")).toBe("0");
  again.s?.close();
});

// VTT-579, VTT-397, VTT-407
test("a remembered party member the gateway refuses gives way to the one it names, and the next dial names that one", async () => {
  sessionStorage.setItem("vtt.viewpoint.tok", "a2");
  const { r, s, sock } = await dialAs("player");
  expect(dialed(sock).get("log")).toBe("a2");
  opensOn(sock, "a1");
  seedTable(sock);
  await settle();
  expect(chips(r).map((b) => [b.textContent, b.className])).toEqual([["Lera", "chip sel"]]);

  sock.close();
  await settle();
  (r.querySelector(".reconnect") as HTMLButtonElement).click();
  expect(dialed(FakeSocket.instances[1]!).get("log")).toBe("a1");
  s?.close();
});

// VTT-443
test("a page under another token in the tab names no log the earlier token's page was told", async () => {
  const first = await dialAs("player");
  opensOn(first.sock, "a2", PAIR);
  await settle();
  first.s?.close();

  setURL("http://localhost/?token=tok-dm");
  stubMetadata({ "/api/me": { participantId: "p-dm", name: "DM", role: "dm" } });
  useFakeSocket();
  const dm = boot(root());
  expect(dialed(FakeSocket.instances[0]!).has("log")).toBe(false);
  dm?.close();

  setURL("http://localhost/");
  localStorage.setItem("vtt.token", "tok-s");
  stubMetadata({ "/api/me": { participantId: "p-s", name: "Watcher", role: "spectator" } });
  useFakeSocket();
  const spectator = boot(root());
  expect(dialed(FakeSocket.instances[0]!).has("log")).toBe(false);
  spectator?.close();
});

// VTT-444
test("a page in another tab names no log the first tab's page was told", async () => {
  const first = await dialAs("spectator");
  opensOn(first.sock, "a2", PAIR);
  await settle();
  first.s?.close();

  sessionStorage.clear();
  const other = await dialAs("spectator");
  expect(dialed(other.sock).has("log")).toBe(false);
  other.s?.close();
});

// VTT-579, VTT-407
test("until the gateway names a viewpoint the window shows nobody as watched, a failed dial included, and Reconnect still names the remembered log", async () => {
  sessionStorage.setItem("vtt.viewpoint.tok", "a2");
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({ "/api/me": { participantId: "p", name: "Watcher", role: "spectator" } });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.onerror?.();
  sock.close();
  await settle();
  expect(r.querySelector(".perch .perched-on")?.textContent).toBe("Perched on: nobody");

  (r.querySelector(".reconnect") as HTMLButtonElement).click();
  const redial = FakeSocket.instances[1]!;
  expect(dialed(redial).get("log")).toBe("a2");
  redial.open();
  redial.deliver({ watchableChanged: { actors: PAIR.map(([actorId, name]) => ({ actorId, name })) } });
  await settle();
  expect(r.querySelector(".perch .perched-on")?.textContent).toBe("Perched on: nobody");
  s?.close();
});

// VTT-579
test("a spectator who left the shoulder reloads on nobody", async () => {
  const first = await dialAs("spectator");
  opensOn(first.sock, "a2", PAIR);
  first.sock.deliver(viewpointFrame(""));
  await settle();
  first.s?.close();

  const again = await dialAs("spectator");
  expect(dialed(again.sock).has("log")).toBe(false);
  again.s?.close();
});

// VTT-579
test("a page sent the set but no viewpoint leaves the next page the party member the page before it watched", async () => {
  const first = await dialAs("player");
  opensOn(first.sock, "a2", PAIR);
  await settle();
  first.s?.close();

  const between = await dialAs("player");
  between.sock.deliver({ presenceSnapshot: { present: [] } });
  between.sock.deliver({ watchableChanged: { actors: PAIR.map(([actorId, name]) => ({ actorId, name })) } });
  await settle();
  between.s?.close();

  const again = await dialAs("player");
  expect(dialed(again.sock).get("log")).toBe("a2");
  again.s?.close();
});

// --- the Events panel is the DM's -------------------------------------------

const storyRows = (r: HTMLElement) => Array.from(r.querySelectorAll(".feed .mechanical"), (n) => n.textContent);

/** What the Story draws of seedTable's log: its scene, grant and token's placing are not drawn. */
const SEEDED_STORY = ["session started — Night", "Lera comes into sight"];

// VTT-445 VTT-1458
test("a player's and a spectator's window draws no Events panel, and its Story draws the game's lines it was sent", async () => {
  const own: Record<string, string> = { player: ".player", spectator: ".perch" };
  for (const role of ["player", "spectator"]) {
    const { r, s, sock } = await dialAs(role);
    opensOn(sock, "a1");
    seedTable(sock);
    await settle();
    expect(r.querySelectorAll(own[role]!).length).toBe(1);
    expect(storyRows(r)).toEqual(SEEDED_STORY);
    expect(r.querySelectorAll("section.ticker").length).toBe(0);
    expect(Array.from(r.querySelectorAll("h2"), (h) => h.textContent)).not.toContain("Events");
    s?.close();
  }
});

// VTT-445 VTT-1458
test("a page whose /api/me answers no role draws no Events panel, and its Story draws the game's lines it was sent", async () => {
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({});
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  seedTable(sock);
  await settle();
  expect(storyRows(r)).toEqual(SEEDED_STORY);
  expect(r.querySelectorAll("section.ticker").length).toBe(0);
  s?.close();
});

// VTT-446 VTT-447
test("a DM's and an agent's window draws a row in the Events panel for each entry it was sent, newest first", async () => {
  for (const role of ["dm", "agent"]) {
    const { r, s } = await tableAs(role);
    expect(r.querySelectorAll(".dm").length).toBe(1);
    const ticks = Array.from(r.querySelectorAll(".ticker .tick"), (n) => n.textContent);
    expect(ticks).toEqual(["Lera is at 1,1", "control of Lera given", "Lera comes into sight", 'scene "Hall"', "session started — Night"]);
    expect(storyRows(r)).toEqual(SEEDED_STORY);
    s?.close();
  }
});

/** Each entry the Story draws or leaves out, with its Events panel row, a story line or null. */
const EVERY_KIND: [Frame, string, string | null][] = [
  [{ sessionStarted: { name: "Night" } }, "session started — Night", "session started — Night"],
  [{ rulesetNamed: { rulesetId: "qa-rules", version: "1", name: "Plain Rules" } }, "rules: Plain Rules, version 1",
    "rules: Plain Rules, version 1"],
  [{ sceneCreated: { sceneId: "s1", name: "Hall", gridWidth: 8, gridHeight: 8 } }, 'scene "Hall"', null],
  [{ actorAdded: { actor: { actorId: "a1", name: "Lera", kind: "ACTOR_KIND_PARTY_MEMBER", resources: { hp: { current: 5, max: 5 } } } } },
    "Lera is in the party", "Lera is in the party"],
  [{ actorControlGranted: { actorId: "a1", participantId: "p", kind: "ACTOR_KIND_PARTY_MEMBER" } }, "control of Lera given", null],
  [{ tokenPlaced: { tokenId: "t1", sceneId: "s1", actorId: "a1", position: { x: 1, y: 1 }, name: "Lera", gmName: "Lera" } },
    "Lera is at 1,1", null],
  [{ tokenMoved: { tokenId: "t1", sceneId: "s1", to: { x: 2, y: 1 }, reason: "r" } }, "Lera moved to 2,1 — r", null],
  [{ tokenDescribed: { tokenId: "t1", name: "Lera", gmName: "Lera" } }, "Lera described", null],
  [{ sceneSeen: { sceneId: "s1" } }, "the view changed", null],
  [{ noteUpserted: { key: "k", title: "T", text: "x", visibility: "NOTE_VISIBILITY_PUBLIC" } }, 'note "k" updated', null],
  [{ noteDeleted: { key: "k" } }, 'note "k" withdrawn', null],
  [{ adventureLoaded: { adventureId: "adv" } }, "adventure adv loaded", null],
  [{ teamAdded: { teamId: "band", name: "The Band" } }, "team The Band added", null],
  [{ teamAdded: { teamId: "pack", name: "The Pack", stances: [{ teamId: "band", stance: "STANCE_ENEMY" }] } },
    "team The Pack added", null],
  [{ stanceChanged: { teamA: "pack", teamB: "band", stance: "STANCE_NEUTRAL" } }, "The Pack and The Band are now neutral", null],
  [{ resourceChanged: { actorId: "a1", resource: "hp", delta: -1, newValue: 4 } }, "Lera hp → 4", null],
  [{ resourceAdded: { actorId: "a1", resource: "vigor", value: { current: 1, max: 2 } } }, "Lera now has vigor at 1", null],
  [{ resourceRemoved: { actorId: "a1", resource: "vigor" } }, "Lera no longer has vigor", null],
  [{ referenceAdded: { actorId: "a1", referenceId: "r1", reference: { entryId: "echo", place: "mike", state: "lima" } } },
    "Lera now holds echo in mike (lima)", null],
  [{ referenceChanged: { actorId: "a1", referenceId: "r1", place: "kilo" } }, "Lera's echo is now in kilo", null],
  [{ referenceRemoved: { actorId: "a1", referenceId: "r1" } }, "Lera no longer holds echo in kilo", null],
  [{ actorAdded: { actor: { actorId: "a2", name: "Bram", kind: "ACTOR_KIND_PARTY_MEMBER" } } }, "Bram is in the party", "Bram is in the party"],
  [{ actorControlGranted: { actorId: "a2", participantId: "q", kind: "ACTOR_KIND_PARTY_MEMBER" } }, "control of Bram given", null],
  [{ tokenPlaced: { tokenId: "t2", sceneId: "s1", actorId: "a2", position: { x: 4, y: 4 }, name: "Bram", gmName: "Bram" } },
    "Bram is at 4,4", null],
  [{ actorControlRevoked: { actorId: "a2", participantId: "q" } }, "control of Bram taken back", null],
  [{ conditionApplied: { actorId: "a1", conditionId: "prone", source: "dm" } }, "Lera gained prone", "Lera gained prone"],
  [{ conditionRemoved: { actorId: "a1", conditionId: "prone" } }, "Lera lost prone", "Lera lost prone"],
  [{ abilityUsed: { actorId: "a1", abilityId: "poke", targetIds: ["a2"] } }, "Lera used an ability on Bram", "Lera used an ability on Bram"],
  [{ attackRolled: { total: 12 } }, "roll 12", "roll 12"],
  [{ doorOpened: { sceneId: "s1", at: { x: 3, y: 1 } } }, "a door opened at 3,1", "a door opened"],
  [{ doorClosed: { sceneId: "s1", at: { x: 3, y: 1 } } }, "a door closed at 3,1", "a door closed"],
  [{ whisperAdded: { text: "psst", toActorIds: ["a1"] } }, "The DM whispers to Lera: psst", "The DM whispers to Lera: psst"],
  [{ useAsked: { useId: "u1", soFar: { actorId: "a1", abilityId: "poke", targetIds: ["a2"] }, question: { ordinal: 1, wording: "What follows?", askedActorId: "a1" } } },
    "Lera used an ability on Bram — Lera is asked: What follows?", "Lera used an ability on Bram — Lera is asked: What follows?"],
  [{ useReplied: { useId: "u1", given: { ordinal: 1, chosenNames: ["A shove"] } } }, "the reply: A shove", "the reply: A shove"],
  [{ useAsked: { useId: "u2", soFar: { actorId: "a1", abilityId: "poke", targetIds: ["a2"] }, question: { ordinal: 1, wording: "What follows?" } } },
    "Lera used an ability on Bram — the DM is asked: What follows?", "Lera used an ability on Bram — the DM is asked: What follows?"],
  [{ useBrokenOff: { useId: "u2" } }, "the ability was broken off", "the ability was broken off"],
  [{ sessionEnded: {} }, "session ended", "session ended"],
];

/** The same kinds with no event id, as a character log's projection writes its own entries. */
const EVERY_KIND_BARE: [Frame, string][] = [
  [{ resourceChanged: { actorId: "a1", resource: "hp", delta: -1, newValue: 3 } }, "Lera hp → 3"],
  [{ resourceAdded: { actorId: "a1", resource: "vigor", value: { current: 2, max: 2 } } }, "Lera now has vigor at 2"],
  [{ resourceRemoved: { actorId: "a1", resource: "vigor" } }, "Lera no longer has vigor"],
  [{ referenceAdded: { actorId: "a1", referenceId: "r2", reference: { entryId: "delta", place: "kilo" } } },
    "Lera now holds delta in kilo"],
  [{ referenceChanged: { actorId: "a1", referenceId: "r2", place: "mike", state: "oscar" } }, "Lera's delta is now in mike (oscar)"],
  [{ referenceRemoved: { actorId: "a1", referenceId: "r2" } }, "Lera no longer holds delta in mike"],
  [{ actorControlGranted: { actorId: "a2", participantId: "q", kind: "ACTOR_KIND_PARTY_MEMBER" } }, "control of Bram given"],
  [{ actorControlRevoked: { actorId: "a2", participantId: "q" } }, "control of Bram taken back"],
  [{ sceneCreated: { sceneId: "s2", name: "Crypt", gridWidth: 8, gridHeight: 8 } }, 'scene "Crypt"'],
  [{ tokenPlaced: { tokenId: "t3", sceneId: "s2", actorId: "a2", position: { x: 2, y: 2 }, name: "Bram", gmName: "Bram" } },
    "Bram is at 2,2"],
  [{ tokenMoved: { tokenId: "t3", sceneId: "s2", to: { x: 3, y: 2 } } }, "Bram moved to 3,2"],
  [{ tokenDescribed: { tokenId: "t3", name: "Bram", gmName: "Bram" } }, "Bram described"],
  [{ tokenRemoved: { tokenId: "t3" } }, "Bram taken off the board"],
  [{ sceneSeen: { sceneId: "s2" } }, "the view changed"],
  [{ noteUpserted: { key: "k2", title: "T", text: "x", visibility: "NOTE_VISIBILITY_PUBLIC" } }, 'note "k2" updated'],
  [{ noteDeleted: { key: "k2" } }, 'note "k2" withdrawn'],
  [{ adventureLoaded: { adventureId: "adv2" } }, "adventure adv2 loaded"],
  [{ doorOpened: { sceneId: "s1", at: { x: 3, y: 1 } } }, "a door opened at 3,1"],
  [{ doorClosed: { sceneId: "s1", at: { x: 3, y: 1 } } }, "a door closed at 3,1"],
  [{ tokenHidden: { tokenId: "t2" } }, "Bram went out of sight"],
];

const storyLines = (r: HTMLElement) => Array.from(r.querySelectorAll(".feed .beat p"), (n) => n.textContent);

// VTT-1154 VTT-810 VTT-818 VTT-871 VTT-820 VTT-1458 VTT-823 VTT-446 VTT-447 VTT-985
// VTT-1030 VTT-1230
test("every role's Story draws what happens in the game and no mechanical entry, and the DM's and the agent's Events panel draws each", async () => {
  for (const role of ["dm", "agent", "player", "spectator"]) {
    const { r, s, sock } = await dialAs(role);
    if (role === "player" || role === "spectator") opensOn(sock, "a1");
    EVERY_KIND.forEach(([payload], i) => sock.deliver(envelope(i + 1, payload)));
    await settle();
    const told = EVERY_KIND.flatMap(([, , story]) => (story === null ? [] : [story]));
    expect([role, storyLines(r)]).toEqual([role, told]);
    const panel = role === "dm" || role === "agent";
    const ticks = () => Array.from(r.querySelectorAll(".ticker .tick"), (n) => n.textContent);
    expect([role, ticks()]).toEqual([role, panel ? EVERY_KIND.map(([, row]) => row).reverse() : []]);

    const next = EVERY_KIND.length + 1;
    EVERY_KIND_BARE.forEach(([payload], i) => sock.deliver({ event: { sequence: String(next + i), ...payload } }));
    await settle();
    expect([role, storyLines(r)]).toEqual([role, told]);
    if (panel) {
      expect(ticks().slice(0, EVERY_KIND_BARE.length)).toEqual(EVERY_KIND_BARE.map(([, row]) => row).reverse());
    }
    s?.close();
  }
});

// VTT-1030
test("the DM's and the agent's Events panel names a reference's entry and place as the ruleset's answer names them", async () => {
  for (const role of ["dm", "agent"]) {
    localStorage.setItem("vtt.token", "tok");
    stubMetadata({
      "/api/me": { participantId: "p", name: "Watcher", role },
      "/api/ruleset": {
        id: "r", name: "R", abilities: [], conditions: [], resources: [],
        catalogue: [{ id: "echo", name: "Echo Blade", description: "", form: "zulu", values: {} }],
        places: [{ key: "mike", name: "Mike Rack", description: "", forms: ["zulu"], copies: true, states: ["lima"] }],
      },
      "/api/adventures": { adventures: [] },
    });
    useFakeSocket();
    const r = root();
    const s = boot(r);
    const sock = FakeSocket.instances[0]!;
    sock.open();
    await settle();
    sock.deliver(envelope(1, { actorAdded: { actor: { actorId: "a1", name: "Lera", kind: "ACTOR_KIND_PARTY_MEMBER",
      references: { "r-echo": { entryId: "echo", place: "mike", state: "lima" } } } } }));
    sock.deliver(envelope(2, { referenceAdded: { actorId: "a1", referenceId: "r-2", reference: { entryId: "delta", place: "mike" } } }));
    sock.deliver(envelope(3, { referenceChanged: { actorId: "a1", referenceId: "r-echo", place: "kilo" } }));
    sock.deliver(envelope(4, { referenceRemoved: { actorId: "a1", referenceId: "r-echo" } }));
    await settle();
    expect([role, Array.from(r.querySelectorAll(".ticker .tick"), (n) => n.textContent).slice(0, 3)]).toEqual([role, [
      "Lera no longer holds Echo Blade in kilo",
      "Lera's Echo Blade is now in kilo",
      "Lera now holds delta in Mike Rack",
    ]]);
    s?.close();
  }
});

// VTT-1427
test("the DM's and the agent's Events panel names a lookup's chart as the ruleset's answer names it", async () => {
  for (const role of ["dm", "agent"]) {
    localStorage.setItem("vtt.token", "tok");
    stubMetadata({
      "/api/me": { participantId: "p", name: "Watcher", role },
      "/api/ruleset": {
        id: "r", name: "R", abilities: [{ id: "volley", name: "Volley", range: 3, maxTargets: 1, usage: { kind: "atWill" } }],
        conditions: [], resources: [],
        charts: [{ id: "tiering", name: "Tiering", description: "" }],
      },
      "/api/adventures": { adventures: [] },
    });
    useFakeSocket();
    const r = root();
    const s = boot(r);
    const sock = FakeSocket.instances[0]!;
    sock.open();
    await settle();
    sock.deliver(envelope(1, { actorAdded: { actor: { actorId: "a1", name: "Lera", kind: "ACTOR_KIND_PARTY_MEMBER" } } }));
    sock.deliver(envelope(2, { abilityUsed: {
      actorId: "a1", abilityId: "volley", targetIds: ["a1"],
      lookups: [{ chart: "tiering", keys: [{ name: "mark", number: 12 }], word: "high" }],
    } }));
    await settle();
    expect([role, r.querySelector(".ticker .tick")?.textContent]).toEqual([role,
      "Lera used Volley on Lera | Tiering: mark 12 = high"]);
    s?.close();
  }
});

// VTT-474
test("a right-click pins a disc's card across an event's repaint, and a second right-click unpins it", async () => {
  const { r, s, sock } = await tableAs("player");
  const disc = () => r.querySelector('.token[data-token-id="t1"]') as HTMLElement;
  const rightClick = () => disc().dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true }));
  expect(disc().classList.contains("pinned")).toBe(false);
  rightClick();
  expect(disc().classList.contains("pinned")).toBe(true);
  sock.deliver(envelope(6, { narrationAdded: { text: "The torch gutters." } }));
  await settle();
  expect(r.querySelector(".feed")?.textContent).toContain("The torch gutters.");
  expect(disc().classList.contains("pinned")).toBe(true);
  rightClick();
  expect(disc().classList.contains("pinned")).toBe(false);
  s?.close();
});

// VTT-484 VTT-475
test("the DM's and the agent's windows name a token by its GM name, and a player's by its name", async () => {
  for (const [role, want] of [["dm", "Lera the Bold"], ["agent", "Lera the Bold"], ["player", "a cloaked figure"]]) {
    const { r, s, sock } = await tableAs(role!);
    sock.deliver(envelope(6, { tokenDescribed: { tokenId: "t1", name: "a cloaked figure", gmName: "Lera the Bold" } }));
    await settle();
    expect((r.querySelector('.token[data-token-id="t1"]') as HTMLElement).title).toBe(want!);
    s?.close();
  }
});

// --- a repaint keeps the box being typed in -------------------------------

/** A DM's page with no session open, its metadata answered. */
async function dmPage() {
  localStorage.setItem("vtt.token", "tok-dm");
  stubMetadata({
    "/api/me": { participantId: "p-dm", name: "DM", role: "dm" },
    "/api/ruleset": { id: "r", name: "R", abilities: [], conditions: [], resources: [] },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  await settle();
  return { r, s, sock };
}

// VTT-491
test("an event's repaint leaves the DM typing in the same box, caret and all", async () => {
  const { r, s, sock } = await dmPage();
  const name = r.querySelector<HTMLInputElement>('[data-field="session-name"]')!;
  name.focus();
  name.value = "Open";
  name.dispatchEvent(new Event("input"));
  // Inside the text: a box whose value is set puts its caret at the end, so
  // a caret at the end would not tell a restored one from none.
  name.setSelectionRange(2, 2);

  sock.deliver(envelope(1, { narrationAdded: { text: "A hush falls.", as: "", anchorFromSeq: "0", anchorToSeq: "0" } }));
  await settle();

  try {
    const next = r.querySelector<HTMLInputElement>('[data-field="session-name"]')!;
    expect(next === name).toBe(false);
    expect(document.activeElement === next).toBe(true);
    expect(next.value).toBe("Open");
    expect([next.selectionStart, next.selectionEnd]).toEqual([2, 2]);
    byText(r, "Start session")!.click();
    expect(JSON.parse(sock.sent.at(-1)!).startSession.name).toBe("Open");
  } finally {
    // The console's draft outlives this test; leave it empty for later files.
    const box = r.querySelector<HTMLInputElement>('[data-field="session-name"]')!;
    box.value = "";
    box.dispatchEvent(new Event("input"));
    s?.close();
  }
});

// VTT-492
test("a repaint that takes the focused box away focuses nothing in its place", async () => {
  const { r, s, sock } = await dmPage();
  r.querySelector<HTMLInputElement>('[data-field="session-name"]')!.focus();

  sock.deliver(envelope(1, { sessionStarted: { name: "Night" } }));
  await settle();

  expect(r.querySelector('[data-field="session-name"]') === null).toBe(true);
  expect(byText(r, "End session")).toBeDefined();
  expect(document.activeElement === document.body).toBe(true);
  s?.close();
});

// VTT-491
test("a refused join leaves the joiner typing in the name box", async () => {
  setURL("http://localhost/?join=s3cret");
  useFakeSocket();
  stubJoinRoute(403, "gateway: this link is not accepting anyone\n");
  const r = root();
  boot(r);
  const name = r.querySelector<HTMLInputElement>('[data-field="join-name"]')!;
  name.focus();
  name.value = "Kim";
  name.dispatchEvent(new Event("input"));

  name.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter" }));
  await settle();

  expect(r.querySelector(".error")).not.toBeNull();
  const next = r.querySelector<HTMLInputElement>('[data-field="join-name"]')!;
  expect(next === name).toBe(false);
  expect(document.activeElement === next).toBe(true);
  expect(next.value).toBe("Kim");
});

// --- what the server's answer does to the console's typed text -------------

/** Type a session name on a DM's page, press Start, and answer it. */
async function startSessionAnswered(result: Frame) {
  const { r, s, sock } = await dmPage();
  const name = r.querySelector<HTMLInputElement>('[data-field="session-name"]')!;
  name.value = "Night One";
  name.dispatchEvent(new Event("input"));
  byText(r, "Start session")!.click();
  await settle();
  const requestId = JSON.parse(sock.sent.at(-1)!).requestId as string;
  sock.deliver({ result: { requestId, ...result } });
  await settle();
  return { r, s };
}

/** Leave the console's draft empty for later files, and close the page. */
function forgetTheName(r: HTMLElement, s: ReturnType<typeof boot>) {
  const box = r.querySelector<HTMLInputElement>('[data-field="session-name"]');
  if (box !== null) {
    box.value = "";
    box.dispatchEvent(new Event("input"));
  }
  s?.close();
}

// VTT-517
test("a refused Start session leaves the name typed beside the refusal", async () => {
  const { r, s } = await startSessionAnswered({ ok: false, error: "a session is already open" });
  try {
    expect(r.querySelector<HTMLInputElement>('[data-field="session-name"]')!.value).toBe("Night One");
    expect(r.querySelector(".toast")!.textContent).toBe("a session is already open");
  } finally {
    forgetTheName(r, s);
  }
});

// VTT-533
test("an accepted Start session that brings no event empties the name", async () => {
  const { r, s } = await startSessionAnswered({ ok: true });
  try {
    expect(r.querySelector<HTMLInputElement>('[data-field="session-name"]')!.value).toBe("");
    expect(r.querySelector(".toast")).toBeNull();
  } finally {
    forgetTheName(r, s);
  }
});

// --- what the server's answer does to the Say boxes ------------------------

// VTT-533 VTT-521
test("a DM's accepted line keeps the speaker's name in say-as and empties say-text", async () => {
  const { r, s, sock } = await tableAs("dm");
  const box = (field: string) => r.querySelector<HTMLInputElement>(`.dm [data-field="${field}"]`)!;
  try {
    for (const [field, typed] of [["say-as", "Grimble"], ["say-text", "Hello"]] as const) {
      box(field).value = typed;
      box(field).dispatchEvent(new Event("input"));
    }
    box("say-text").dispatchEvent(new KeyboardEvent("keydown", { key: "Enter" }));
    await settle();
    const line = JSON.parse(sock.sent.at(-1)!);
    expect(line.addNarration).toMatchObject({ text: "Hello", as: "Grimble" });
    sock.deliver({ result: { requestId: line.requestId, ok: true } });
    await settle();

    expect([box("say-as").value, box("say-text").value]).toEqual(["Grimble", ""]);
  } finally {
    forgetTheSay();
    s?.close();
  }
});

// VTT-527 VTT-600 VTT-533
test("a DM who controls no actor speaks from the console, and an accepted line empties its box", async () => {
  const { r, s, sock } = await dmPage();
  const boxes = () => Array.from(r.querySelectorAll<HTMLInputElement>('[data-field="say-text"]'));
  try {
    expect(r.querySelector(".player .empty")?.textContent).toBe("You do not control an actor yet.");
    expect(boxes().map((b) => b.closest(".dm") !== null)).toEqual([true]);
    boxes()[0]!.value = "Hello";
    boxes()[0]!.dispatchEvent(new Event("input"));
    boxes()[0]!.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter" }));
    await settle();
    const sent = sock.sent.map((f) => JSON.parse(f));
    expect(sent.map((c) => c.addNarration)).toEqual([{ text: "Hello" }]);
    sock.deliver({ result: { requestId: sent[0].requestId, ok: true } });
    await settle();

    expect(boxes().map((b) => [b.closest(".dm") !== null, b.value])).toEqual([[true, ""]]);
  } finally {
    forgetTheSay();
    s?.close();
  }
});

// VTT-596
test("a player's /w line is told in the toast", async () => {
  const { r, s, sock } = await tableAs("player");
  try {
    const box = r.querySelector<HTMLInputElement>('.player [data-field="say-text"]')!;
    box.value = "/w Lera psst";
    box.dispatchEvent(new Event("input"));
    box.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter" }));
    await settle();
    expect(sock.sent.map((f) => JSON.parse(f)).filter((c) => c.addWhisper || c.addNarration)).toEqual([]);
    expect(r.querySelector(".toast")?.textContent).toContain("/dm");
    expect(r.querySelector<HTMLInputElement>('.player [data-field="say-text"]')!.value).toBe("/w Lera psst");
  } finally {
    s?.close();
  }
});

// VTT-532
test("a DM's and an agent's page holds one line box, the console's, and a player's the panel's", async () => {
  for (const role of ["dm", "agent", "player"]) {
    const { r, s } = await tableAs(role);
    try {
      const where = Array.from(r.querySelectorAll('[data-field="say-text"]'))
        .map((b) => (b.closest(".dm") !== null ? "dm" : b.closest(".player") !== null ? "player" : "?"));
      expect([
        role,
        r.querySelector(".player .chip")?.textContent,
        where,
        r.querySelector('.player [data-action="add-narration"]') !== null,
      ]).toEqual([role, "Lera", [role === "player" ? "player" : "dm"], role === "player"]);
    } finally {
      s?.close();
    }
  }
});

const GONE = { code: 1008, reason: "gateway: credential no longer valid" };

function closeWith(sock: FakeSocket, ev: { code: number; reason: string }) {
  sock.readyState = 3;
  sock.onclose?.(ev);
}

test("a window closed for a dead credential says it was removed in place of Reconnect, and forgets its credential and its tab's viewpoint", async () => {
  // VTT-572 VTT-574 VTT-575
  const { r, s, sock } = await dialAs("player");
  opensOn(sock, "a1");
  seedTable(sock);
  sock.deliver(envelope(6, { narrationAdded: { text: "The torch gutters." } }));
  await settle();
  expect(sessionStorage.getItem("vtt.viewpoint.tok")).toBe("a1");
  closeWith(sock, GONE);
  await settle();
  expect(r.querySelector(".removed")?.textContent).toContain("removed");
  expect(r.querySelector(".reconnect")).toBeNull();
  expect(localStorage.getItem("vtt.token")).toBeNull();
  expect(sessionStorage.getItem("vtt.viewpoint.tok")).toBeNull();
  expect(r.querySelector(".feed")?.textContent).toContain("The torch gutters.");
  s?.close();
});

test("a dead credential's window keeps another window's stored credential", async () => {
  // VTT-574
  const { r, s, sock } = await dialAs("player");
  localStorage.setItem("vtt.token", "tok-other");
  closeWith(sock, GONE);
  await settle();
  expect(r.querySelector(".removed")).not.toBeNull();
  expect(localStorage.getItem("vtt.token")).toBe("tok-other");
  s?.close();
});

test("a window closed any other way forgets nothing and offers Reconnect", async () => {
  // VTT-576
  for (const ev of [
    { code: 1008, reason: "gateway: malformed frame" },
    { code: 1006, reason: "" },
    { code: 1000, reason: GONE.reason },
  ]) {
    sessionStorage.clear();
    const { r, s, sock } = await dialAs("player");
    opensOn(sock, "a1");
    await settle();
    closeWith(sock, ev);
    await settle();
    expect(r.querySelector(".removed")).toBeNull();
    expect(r.querySelector(".reconnect")).not.toBeNull();
    expect(localStorage.getItem("vtt.token")).toBe("tok");
    expect(sessionStorage.getItem("vtt.viewpoint.tok")).toBe("a1");
    s?.close();
  }
});

test("a page whose /api/me answers 401 says it was removed and forgets its credential, and one answered 503 does neither", async () => {
  // VTT-573 VTT-574 VTT-580
  for (const [status, removed] of [[401, true], [503, false]] as const) {
    localStorage.setItem("vtt.token", "tok");
    globalThis.fetch = (async () => new Response("gateway: no", { status })) as unknown as typeof fetch;
    useFakeSocket();
    const r = root();
    const s = boot(r);
    await settle();
    const sock = FakeSocket.instances[0]!;
    sock.onerror?.();
    closeWith(sock, { code: 1006, reason: "" });
    await settle();
    expect(r.querySelector(".removed") !== null).toBe(removed);
    expect(r.querySelector(".reconnect") === null).toBe(removed);
    expect(localStorage.getItem("vtt.token")).toBe(removed ? null : "tok");
    s?.close();
  }
});

test("after a removal the share link opens the join form, and a page under the dead token names no log", async () => {
  // VTT-577 VTT-579
  const { s, sock } = await dialAs("player");
  opensOn(sock, "a1");
  await settle();
  closeWith(sock, GONE);
  await settle();
  s?.close();

  setURL("http://localhost/?join=s3cret");
  useFakeSocket();
  const join = root();
  boot(join);
  await settle();
  expect(join.querySelector('[data-field="join-name"]')).not.toBeNull();
  expect(FakeSocket.instances).toHaveLength(0);

  setURL("http://localhost/?token=tok");
  stubMetadata({ "/api/me": { participantId: "p", name: "Watcher", role: "player" } });
  useFakeSocket();
  const again = boot(root());
  expect(dialed(FakeSocket.instances[0]!).has("log")).toBe(false);
  again?.close();
});

// VTT-815 VTT-1154
test("the ruleset's properties reach the chip and the cost, and the Story draws no resource change", async () => {
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({
    "/api/me": { participantId: "p", name: "DM", role: "dm" },
    "/api/ruleset": {
      id: "r", name: "R", conditions: [], resources: ["vigor"],
      abilities: [{ id: "jab", name: "Jab", range: 1, maxTargets: 1, usage: { kind: "resource", resource: "vigor", cost: 1 } }],
      properties: [{ key: "vigor", type: "resource", name: "Vigor Points", description: "How much fight is left." }],
      places: [NOVEMBER],
    },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  opensOn(sock, "a1");
  sock.deliver(envelope(1, { sessionStarted: { name: "Night" } }));
  sock.deliver(envelope(2, { sceneCreated: { sceneId: "s1", name: "Hall", gridWidth: 8, gridHeight: 8 } }));
  sock.deliver(envelope(3, { actorAdded: { actor: { actorId: "a1", name: "Lera", resources: { vigor: { current: 3, max: 10 } }, references: abilityRefs("jab") } } }));
  sock.deliver(envelope(4, { actorControlGranted: { actorId: "a1", participantId: "p", kind: "ACTOR_KIND_PARTY_MEMBER" } }));
  sock.deliver(envelope(5, { tokenPlaced: { tokenId: "t1", sceneId: "s1", actorId: "a1", position: { x: 1, y: 1 } } }));
  sock.deliver(envelope(6, { resourceChanged: { actorId: "a1", resource: "vigor", delta: -1, newValue: 2 } }));
  await settle();
  expect((r.querySelector(".token .chip") as HTMLElement).title).toBe("Vigor Points");
  expect(r.querySelector(".feed")?.textContent).not.toContain("Vigor Points");
  expect(r.querySelector(".feed")?.textContent).not.toContain("→");
  const jab = Array.from(r.querySelectorAll(".player button")).find((b) => b.textContent === "Jab") as HTMLElement;
  expect(jab.title).toBe("Vigor Points 2/10, costs 1");
  s?.close();
});

// VTT-1055 VTT-1218 VTT-1057
test("a ruleset answer's catalogue and places reach the player panel and the DM console", async () => {
  for (const role of ["player", "dm"]) {
    localStorage.setItem("vtt.token", "tok");
    stubMetadata({
      "/api/me": { participantId: "p", name: "Lera", role },
      "/api/ruleset": {
        id: "r", name: "R", abilities: [], conditions: [], resources: [], properties: [],
        catalogue: [{ id: "echo", name: "Echo Blade", description: "", form: "zulu", values: {} }],
        places: [{ key: "mike", name: "Mike Rack", description: "", forms: ["zulu"], copies: true, states: ["lima"] }],
      },
      "/api/adventures": { adventures: [] },
    });
    useFakeSocket();
    const r = root();
    const s = boot(r);
    const sock = FakeSocket.instances[0]!;
    sock.open();
    if (role === "player") opensOn(sock, "a1");
    seedTable(sock);
    sock.deliver(envelope(6, { referenceAdded: { actorId: "a1", referenceId: "r-b", reference: { entryId: "echo", place: "mike", state: "lima" } } }));
    await settle();
    const texts = (selector: string) => Array.from(r.querySelectorAll(selector), (n) => n.textContent);
    expect([role, texts(".player .sheet h3"), texts(".player .reference")]).toEqual([role, ["Mike Rack"], ["Echo Blade (lima)"]]);
    expect([role, texts(".dm .reference-label")]).toEqual([role, role === "dm" ? ["r-b: Echo Blade in Mike Rack (lima)"] : []]);
    s?.close();
  }
});

// VTT-1509
test("a ruleset answer's forms reach the sheet, the console, the Events panel and the question form", async () => {
  for (const role of ["player", "dm"]) {
    localStorage.setItem("vtt.token", "tok");
    stubMetadata({
      "/api/me": { participantId: "p", name: "Lera", role },
      "/api/ruleset": {
        id: "r", name: "R", abilities: [], conditions: [], resources: [], properties: [],
        forms: [{ key: "zulu", name: "Zulu", description: "", properties: [], tally: { name: "Drops", description: "" } }],
        catalogue: [{ id: "echo", name: "Echo Flask", description: "", form: "zulu", values: {} }],
        places: [{ key: "mike", name: "Mike Rack", description: "", forms: ["zulu"], copies: true, states: [] }],
      },
      "/api/adventures": { adventures: [] },
    });
    useFakeSocket();
    const r = root();
    const s = boot(r);
    const sock = FakeSocket.instances[0]!;
    sock.open();
    if (role === "player") opensOn(sock, "a1");
    seedTable(sock);
    sock.deliver(envelope(6, { referenceAdded: { actorId: "a1", referenceId: "r-b", reference: { entryId: "echo", place: "mike", tally: 3 } } }));
    sock.deliver(envelope(7, { useAsked: { useId: "u1", soFar: { actorId: "a1", abilityId: "poke", targetIds: [], useId: "u1" }, question: {
      ordinal: 1, kind: "KIND_ITEM", wording: "Which?", askedActorId: "a1", sheetActorId: "a1",
      items: [{ referenceId: "r-b", entryId: "echo", name: "Echo Flask", place: "mike" }] } } }));
    await settle();
    const texts = (selector: string) => Array.from(r.querySelectorAll(selector), (n) => n.textContent);
    expect([role, texts(".player .reference"), texts('.question [data-action="reply"]')])
      .toEqual([role, ["Echo Flask (Drops 3)"], ["Echo Flask (Mike Rack, Drops 3)"]]);
    expect([role, texts(".dm .reference-label")]).toEqual([role, role === "dm" ? ["r-b: Echo Flask in Mike Rack, Drops 3"] : []]);
    expect([role, texts(".ticker .tick").includes("Lera now holds Echo Flask in Mike Rack, Drops 3")]).toEqual([role, role === "dm"]);
    s?.close();
  }
});

/**
 * A player watching Lera at (1,1) with Poke, reach 1, on a 4-by-4 scene: Bram
 * and one goblin in reach on seen squares, a second goblin in reach on a square
 * not seen now, a third seen out of reach, and a fourth in reach by its
 * coordinates on an older scene.
 */
async function reachTable() {
  localStorage.setItem("vtt.token", "tok");
  stubMetadata({
    "/api/me": { participantId: "p", name: "Mira", role: "player" },
    "/api/ruleset": { id: "r", name: "R", abilities: [POKE], conditions: [], resources: [], places: [NOVEMBER] },
    "/api/adventures": { adventures: [] },
  });
  useFakeSocket();
  const r = root();
  const s = boot(r);
  const sock = FakeSocket.instances[0]!;
  sock.open();
  opensOn(sock, "a1", [["a1", "Lera"], ["a2", "Bram"]]);
  let seq = 0;
  const send = (payload: Frame) => sock.deliver(envelope(++seq, payload));
  send({ sessionStarted: { name: "Night" } });
  send({ sceneCreated: { sceneId: "s0", name: "Yard", gridWidth: 4, gridHeight: 4 } });
  send({ sceneCreated: { sceneId: "s1", name: "Hall", gridWidth: 4, gridHeight: 4 } });
  for (const [actorId, name] of [["a1", "Lera"], ["a2", "Bram"]]) {
    send({ actorAdded: { actor: { actorId, name, references: abilityRefs("poke") } } });
    send({ actorControlGranted: { actorId, participantId: "p", kind: "ACTOR_KIND_PARTY_MEMBER" } });
  }
  for (const actorId of ["m1", "m2", "m3", "m4"]) send({ actorAdded: { actor: { actorId, name: "Goblin" } } });
  const place = (tokenId: string, actorId: string, x: number, y: number, sceneId = "s1") =>
    send({ tokenPlaced: { tokenId, sceneId, actorId, position: { x, y } } });
  place("t1", "a1", 1, 1);
  place("t2", "a2", 1, 0);
  place("tm1", "m1", 2, 1);
  place("tm2", "m2", 0, 1);
  place("tm3", "m3", 3, 3);
  place("tm4", "m4", 1, 2, "s0");
  send({ sceneSeen: { sceneId: "s1", visible: ["1,1", "1,0", "2,1", "3,3", "3,2"] } });
  await settle();
  return { r, s, sock, send };
}

const tokenIds = (r: HTMLElement, selector: string) =>
  Array.from(r.querySelectorAll<HTMLElement>(selector), (t) => t.dataset["tokenId"]!).sort();
const buttonIds = (r: HTMLElement, selector = "[data-target-token]") =>
  Array.from(r.querySelectorAll<HTMLElement>(selector), (b) => b.dataset["targetToken"]!).sort();
const drawnToken = (r: HTMLElement, id: string) =>
  Array.from(r.querySelectorAll<HTMLElement>(".token[data-token-id]")).find((t) => t.dataset["tokenId"] === id)!;
const aimButton = (r: HTMLElement, id: string) =>
  Array.from(r.querySelectorAll<HTMLElement>("[data-target-token]")).find((b) => b.dataset["targetToken"] === id)!;
const pointAt = (e: Element) => e.dispatchEvent(new MouseEvent("mouseover", { bubbles: true }));
const pointOff = (e: Element) => e.dispatchEvent(new MouseEvent("mouseout", { bubbles: true }));
const aims = (r: HTMLElement) => ({ tokens: tokenIds(r, ".token.aim"), buttons: buttonIds(r, "[data-target-token].aim") });

// VTT-1473
test("the board marks as reachable exactly the tokens it draws that the panel draws a target button for", async () => {
  const { r, s } = await reachTable();
  expect(tokenIds(r, ".token[data-token-id]")).toEqual(["t1", "t2", "tm1", "tm3"]);
  expect(tokenIds(r, ".token.aimable")).toEqual([]);
  expect(buttonIds(r)).toEqual([]);

  pressPoke(r);
  await settle();
  const buttons = buttonIds(r);
  expect(buttons).toEqual(["t1", "t2", "tm1", "tm2"]);
  expect(buttonIds(r, '[data-action="use-ability"]')).toEqual(buttons);
  expect(tokenIds(r, ".token.aimable")).toEqual(tokenIds(r, ".token[data-token-id]").filter((id) => buttons.includes(id)));
  expect(tokenIds(r, ".token.aimable")).toEqual(["t1", "t2", "tm1"]);

  pressPoke(r);
  await settle();
  expect(tokenIds(r, ".token.aimable")).toEqual([]);
  s?.close();
});

// VTT-1473
test("a target button and a token element are not found by each other's attribute", async () => {
  const { r, s } = await reachTable();
  pressPoke(r);
  await settle();
  expect(Array.from(r.querySelectorAll("[data-token-id]")).every((e) => e.classList.contains("token"))).toBe(true);
  expect(Array.from(r.querySelectorAll("[data-target-token]"), (e) => e.tagName)).toEqual(["BUTTON", "BUTTON", "BUTTON", "BUTTON"]);
  s?.close();
});

// VTT-1473
test("with the door tool armed in a DM's window no token carries the reach mark, and the target buttons remain", async () => {
  const { r, s, sock } = await dmTable({
    "/api/ruleset": { id: "r", name: "R", conditions: [], resources: [], places: [NOVEMBER], abilities: [POKE] },
  });
  sock.deliver(envelope(2, { sceneCreated: { sceneId: "s1", name: "Hall", gridWidth: 4, gridHeight: 4 } }));
  sock.deliver(envelope(3, { actorAdded: { actor: { actorId: "g1", name: "Grukk", references: abilityRefs("poke") } } }));
  sock.deliver(envelope(4, { actorControlGranted: { actorId: "g1", participantId: "p-dm", kind: "ACTOR_KIND_NON_PARTY" } }));
  sock.deliver(envelope(5, { tokenPlaced: { tokenId: "tg", sceneId: "s1", actorId: "g1", position: { x: 1, y: 1 } } }));
  sock.deliver(envelope(6, { actorAdded: { actor: { actorId: "a1", name: "Lera", kind: "ACTOR_KIND_PARTY_MEMBER" } } }));
  sock.deliver(envelope(7, { tokenPlaced: { tokenId: "t1", sceneId: "s1", actorId: "a1", position: { x: 2, y: 1 } } }));
  sock.deliver(envelope(8, { actorAdded: { actor: { actorId: "a2", name: "Bram", kind: "ACTOR_KIND_PARTY_MEMBER" } } }));
  sock.deliver(envelope(9, { tokenPlaced: { tokenId: "t2", sceneId: "s1", actorId: "a2", position: { x: 3, y: 3 } } }));
  await settle();
  byText(r, "Grukk")!.click();
  await settle();
  pressPoke(r);
  await settle();
  expect(tokenIds(r, ".token.aimable")).toEqual(["t1", "tg"]);
  expect(buttonIds(r)).toEqual(["t1", "tg"]);

  arm(r);
  await settle();
  expect(tokenIds(r, ".token.aimable")).toEqual([]);
  expect(buttonIds(r)).toEqual(["t1", "tg"]);
  pointAt(drawnToken(r, "t1"));
  expect(aims(r)).toEqual({ tokens: [], buttons: [] });

  arm(r);
  await settle();
  expect(tokenIds(r, ".token.aimable")).toEqual(["t1", "tg"]);
  s?.close();
});

// VTT-1473
test("a pair the sheet no longer offers marks no token", async () => {
  const { r, s, send } = await reachTable();
  pressPoke(r);
  await settle();
  expect(tokenIds(r, ".token.aimable")).toEqual(["t1", "t2", "tm1"]);
  send({ referenceRemoved: { actorId: "a1", referenceId: "n-poke" } });
  await settle();
  expect(buttonIds(r)).toEqual([]);
  expect(tokenIds(r, ".token.aimable")).toEqual([]);
  s?.close();
});

// VTT-1227
test("the pointer over a target button marks that button and its one token, and leaving clears both", async () => {
  const { r, s } = await reachTable();
  pressPoke(r);
  await settle();
  for (const id of ["t1", "t2", "tm1", "tm2"]) {
    pointAt(aimButton(r, id));
    expect(aims(r)).toEqual({ tokens: id === "tm2" ? [] : [id], buttons: [id] });
    pointOff(aimButton(r, id));
    expect(aims(r)).toEqual({ tokens: [], buttons: [] });
  }
  s?.close();
});

// VTT-1227
test("the pointer over a reachable token marks that token and its one button, and leaving clears both", async () => {
  const { r, s } = await reachTable();
  pressPoke(r);
  await settle();
  for (const id of ["t1", "t2", "tm1"]) {
    pointAt(drawnToken(r, id));
    expect(aims(r)).toEqual({ tokens: [id], buttons: [id] });
    pointOff(drawnToken(r, id));
    expect(aims(r)).toEqual({ tokens: [], buttons: [] });
  }
  s?.close();
});

// VTT-1227
test("the pointer over a token out of reach, over the board, or over any token with nothing armed marks nothing", async () => {
  const { r, s } = await reachTable();
  pointAt(drawnToken(r, "t2"));
  expect(aims(r)).toEqual({ tokens: [], buttons: [] });
  pressPoke(r);
  await settle();
  pointAt(drawnToken(r, "tm3"));
  expect(aims(r)).toEqual({ tokens: [], buttons: [] });
  pointAt(drawnToken(r, "tm1"));
  pointAt(r.querySelector(".grid")!);
  expect(aims(r)).toEqual({ tokens: [], buttons: [] });
  s?.close();
});

// VTT-1227
test("the pointer over a child of a reachable token, or of a target button, links as the element itself does", async () => {
  const { r, s } = await reachTable();
  pressPoke(r);
  await settle();
  for (const child of [".initial", ".token-card", ".card-name"]) {
    pointAt(drawnToken(r, "tm1").querySelector(child)!);
    expect(aims(r)).toEqual({ tokens: ["tm1"], buttons: ["tm1"] });
    pointOff(drawnToken(r, "tm1").querySelector(child)!);
    expect(aims(r)).toEqual({ tokens: [], buttons: [] });
  }
  const inner = aimButton(r, "t2").appendChild(document.createElement("span"));
  pointAt(inner);
  expect(aims(r)).toEqual({ tokens: ["t2"], buttons: ["t2"] });
  s?.close();
});

// VTT-1227
test("the aim mark survives a repaint under a resting pointer, on a button and on a token", async () => {
  const { r, s, send } = await reachTable();
  pressPoke(r);
  await settle();
  for (const [rest, text] of [[() => aimButton(r, "t2"), "one"], [() => drawnToken(r, "tm1"), "two"]] as const) {
    const before = rest();
    pointAt(before);
    send({ narrationAdded: { text } });
    await settle();
    expect(before.isConnected).toBe(false);
    const id = before.dataset["targetToken"] ?? before.dataset["tokenId"]!;
    expect(aims(r)).toEqual({ tokens: [id], buttons: [id] });
    pointOff(rest());
    expect(aims(r)).toEqual({ tokens: [], buttons: [] });
  }
  s?.close();
});

// VTT-1227
test("a repaint drops the aim mark of a token that left the reach, and a later repaint in reach does not bring it back", async () => {
  const { r, s, send } = await reachTable();
  pressPoke(r);
  await settle();
  pointAt(drawnToken(r, "tm1"));
  send({ tokenMoved: { tokenId: "tm1", sceneId: "s1", to: { x: 3, y: 2 } } });
  await settle();
  expect(tokenIds(r, ".token[data-token-id]")).toContain("tm1");
  expect(aims(r)).toEqual({ tokens: [], buttons: [] });
  send({ tokenMoved: { tokenId: "tm1", sceneId: "s1", to: { x: 2, y: 1 } } });
  await settle();
  expect(tokenIds(r, ".token.aimable")).toContain("tm1");
  expect(aims(r)).toEqual({ tokens: [], buttons: [] });
  s?.close();
});

// VTT-1473 VTT-1227
test("once the use is sent and the pair disarms, no element carries the reach mark or the aim mark", async () => {
  const { r, s, sock } = await reachTable();
  pressPoke(r);
  await settle();
  pointAt(aimButton(r, "tm1"));
  expect(aims(r)).toEqual({ tokens: ["tm1"], buttons: ["tm1"] });
  aimButton(r, "tm1").click();
  await settle();
  expect(sentCommands(sock)).toEqual([{ useAbility: { actorId: "a1", abilityId: "poke", targetIds: ["m1"] } }]);
  expect(r.querySelectorAll(".aimable, .aim").length).toBe(0);
  pressPoke(r);
  await settle();
  expect(tokenIds(r, ".token.aimable")).toEqual(["t1", "t2", "tm1"]);
  expect(aims(r)).toEqual({ tokens: [], buttons: [] });
  s?.close();
});

const askedOf = (askedActorId: string, more: Frame = {}) => ({ useAsked: {
  useId: "use-1", soFar: { actorId: "a1", abilityId: "poke", targetIds: ["m1"] },
  question: { ordinal: 1, name: "mike", askedActorId, wording: "Who else?", kind: "KIND_TARGET", targetIds: ["a2", "m1"], ...more },
} });
const commandsSent = (sock: FakeSocket) => sock.sent.map((f) => {
  const { requestId: _, ...rest } = JSON.parse(f) as Frame;
  return rest;
});

// VTT-1459
test("a player's window draws the question over its panel and marks whom it offers, until it is closed", async () => {
  const { r, s, sock, send } = await reachTable();
  send(askedOf("a2"));
  await settle();
  expect(r.querySelector(".question")).toBeNull();
  expect(tokenIds(r, ".token.aimable")).toEqual([]);
  send({ questionClosed: { useId: "use-1" } });
  send(askedOf("a1"));
  await settle();
  expect(r.querySelector(".player")!.firstElementChild!.className).toBe("question");
  expect(r.querySelector(".question .wording")!.textContent).toBe("Who else?");
  expect(tokenIds(r, ".token.aimable")).toEqual(["t2", "tm1"]);
  clickBoard(r, ...squareAt(2, 1, 4, 4)); // tm1
  await settle();
  expect(commandsSent(sock)).toEqual([{ replyToQuestion: { useId: "use-1", given: { ordinal: 1, targetId: "m1" } } }]);
  send({ useBrokenOff: { useId: "use-1" } });
  await settle();
  expect(r.querySelector(".question")).toBeNull();
  expect(tokenIds(r, ".token.aimable")).toEqual([]);
  s?.close();
});

// VTT-1474
test("a target question disarms the armed ability, and a click on a token not offered uses nothing", async () => {
  const { r, s, sock, send } = await reachTable();
  pressPoke(r);
  await settle();
  send(askedOf("a1", { targetIds: ["m1"] }));
  await settle();
  expect(tokenIds(r, ".token.aimable")).toEqual(["tm1"]);
  expect(r.querySelectorAll(".player [data-action='use-ability']")).toHaveLength(0);
  clickBoard(r, ...squareAt(1, 0, 4, 4));
  await settle();
  expect(commandsSent(sock).filter((c) => "useAbility" in c)).toEqual([]);
  send({ useBrokenOff: { useId: "use-1" } });
  await settle();
  expect(tokenIds(r, ".token.aimable")).toEqual([]);
  s?.close();
});

// VTT-1472 VTT-1474
test("a click on a listed party member switches while a target is asked for, and replies when that member is offered", async () => {
  const { r, s, sock, send } = await reachTable();
  send(askedOf("a1", { targetIds: ["m1"] }));
  await settle();
  clickBoard(r, ...squareAt(1, 0, 4, 4)); // t2, Bram's
  await settle();
  expect(commandsSent(sock)).toEqual([{ setViewpoint: { actorId: "a2" } }]);
  send({ questionClosed: { useId: "use-1" } });
  send(askedOf("a1", { targetIds: ["a2"] }));
  await settle();
  clickBoard(r, ...squareAt(1, 0, 4, 4));
  await settle();
  expect(commandsSent(sock).slice(1)).toEqual([{ replyToQuestion: { useId: "use-1", given: { ordinal: 1, targetId: "a2" } } }]);
  s?.close();
});

// VTT-1460
test("the DM's console opens with the question, whoever is asked", async () => {
  const { r, s, sock } = await dmTable({});
  sock.deliver(envelope(2, { actorAdded: { actor: { actorId: "a1", name: "Lera", kind: "ACTOR_KIND_PARTY_MEMBER" } } }));
  sock.deliver(envelope(3, askedOf("a1")));
  await settle();
  expect(r.querySelectorAll(".question")).toHaveLength(1);
  expect(r.querySelector(".dm")!.firstElementChild!.className).toBe("question");
  s?.close();
});
