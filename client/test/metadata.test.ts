import { test, expect } from "bun:test";
import { fetchRuleset, fetchAdventures, fetchRulesetGuide, fetchAdventureGuide, fetchMe,
  fetchJoinLink, fetchParticipants, fetchMaps, type MapsResponse } from "../src/metadata";

function fakeAPI(routes: Record<string, { status?: number; body: unknown }>) {
  const seenAuth: string[] = [];
  const seenPaths: string[] = [];
  const server = Bun.serve({
    port: 0,
    fetch(req) {
      seenAuth.push(req.headers.get("Authorization") ?? "");
      const path = new URL(req.url).pathname;
      seenPaths.push(path);
      const r = routes[path];
      if (!r) return new Response("not found", { status: 404 });
      return new Response(JSON.stringify(r.body), {
        status: r.status ?? 200,
        headers: { "content-type": "application/json" },
      });
    },
  });
  return { base: `http://localhost:${server.port}`, seenAuth, seenPaths, stop: () => server.stop(true) };
}

test("the token travels as a Bearer header, never in the URL", async () => {
  // A token in a query string leaks into access logs, Referer and browser
  // history. internal/gateway/metadata.go rejects that posture deliberately;
  // this pins the client half of the same decision.
  const api = fakeAPI({ "/api/ruleset": { body: { id: "rs", name: "RS", abilities: [], conditions: [], resources: [] } } });
  try {
    await fetchRuleset(api.base, "secret-token");
    expect(api.seenAuth[0]).toBe("Bearer secret-token");
  } finally {
    api.stop();
  }
});

test("an empty ruleset is a value, not an error", async () => {
  // The server answers 200 with empty collections when nothing is loaded, so
  // the UI can render an empty picker instead of an error banner.
  const api = fakeAPI({
    "/api/ruleset": { body: { id: "", name: "", abilities: [], conditions: [], resources: [] } },
  });
  try {
    const rs = await fetchRuleset(api.base, "t");
    expect(rs.abilities).toEqual([]);
    expect(rs.resources).toEqual([]);
  } finally {
    api.stop();
  }
});

test("a missing guide returns null rather than throwing", async () => {
  // 404 here means "there is no guide", which is ordinary. Throwing would
  // make every caller wrap this in try/catch to render an empty panel.
  const api = fakeAPI({ "/api/ruleset/guide": { status: 404, body: {} } });
  try {
    expect(await fetchRulesetGuide(api.base, "t")).toBeNull();
  } finally {
    api.stop();
  }
});

test("an adventure guide refused by role is distinguishable from an absent one", async () => {
  // 403 and 404 mean different things to a DM debugging why a panel is empty:
  // "you may not read this" versus "there is nothing to read".
  const api = fakeAPI({ "/api/adventures/x/guide": { status: 403, body: {} } });
  try {
    await expect(fetchAdventureGuide(api.base, "t", "x")).rejects.toThrow(/forbidden/i);
  } finally {
    api.stop();
  }
});

test("adventures decode into id/name pairs", async () => {
  const api = fakeAPI({
    "/api/adventures": { body: { adventures: [{ id: "a", name: "A" }, { id: "b", name: "B" }] } },
  });
  try {
    const advs = await fetchAdventures(api.base, "t");
    expect(advs.map((a) => a.id)).toEqual(["a", "b"]);
  } finally {
    api.stop();
  }
});

test("maps decode into id, name and geometry, and carry no container", async () => {
  // THIS ASSERTED A PACK REFERENCE — id, name and cellPx, by field — until
  // 2026-09-05, and by then no server could send one: Task 5 of
  // 2026-09-02-art-is-a-flat-library deleted mapdef.Map.Pack and handleMaps
  // dropped its packRefJSON with it. What the entry carries now is the map's own
  // identity and geometry, which is what the DM console's picker needs and all
  // it ever needed.
  //
  // ASSERTED ON THE RAW OBJECT for the "pack" half, because a typed decode
  // cannot see a field the type has nowhere to put: TypeScript erases at
  // runtime, so `maps[0].pack` on a MapMeta without the field is a compile
  // error rather than a runtime observation, and JSON.parse keeps whatever the
  // server sent. The server-side guard is
  // internal/gateway's TestMapsListedForEveryRole, which makes the same
  // assertion from the other end.
  const api = fakeAPI({
    "/api/maps": {
      body: {
        cellPx: 64,
        maps: [
          { id: "cellar", name: "The Sunken Cellar", gridWidth: 10, gridHeight: 9, cellPx: 128 },
          { id: "bare", name: "Bare Room", gridWidth: 2, gridHeight: 2, cellPx: 64 },
        ],
      },
    },
  });
  try {
    const maps = await fetchMaps(api.base, "t");
    expect(maps).toHaveLength(2);
    expect(maps[0]).toEqual({
      id: "cellar", name: "The Sunken Cellar", gridWidth: 10, gridHeight: 9, cellPx: 128,
    });
    // A map's OWN resolution, already resolved by the server — two maps of one
    // campaign may legitimately differ, which is Patrik's 2026-09-05 ruling.
    expect(maps[1]!.cellPx).toBe(64);
    expect((maps[1] as unknown as Record<string, unknown>)["pack"]).toBeUndefined();
  } finally {
    api.stop();
  }
});

test("the campaign's cellPx rides beside the list, not on each entry", async () => {
  // cellPx is a property of the CAMPAIGN (design spec §6), so it is read off the
  // response rather than off a map. fetchMaps deliberately returns only the
  // list — nothing in this renderer reads cellPx, and MapsResponse's own doc
  // comment says at length why that is correct rather than an oversight — so
  // this asserts the SHAPE the server sends, which is what a future reader
  // would have to fetch to use it.
  const api = fakeAPI({
    "/api/maps": { body: { cellPx: 32, maps: [] } },
  });
  try {
    const resp = await fetch(api.base + "/api/maps", { headers: { Authorization: "Bearer t" } });
    const body = (await resp.json()) as MapsResponse;
    expect(body.cellPx).toBe(32);
    expect(body.maps).toEqual([]);
  } finally {
    api.stop();
  }
});

test("no maps installed is an empty list, not a crash and not a placeholder", async () => {
  const api = fakeAPI({});
  try {
    const maps = await fetchMaps(api.base, "t");
    expect(maps).toEqual([]);
  } finally {
    api.stop();
  }
});

test("an unauthorized response is surfaced, not silently empty", async () => {
  // A silently-empty ruleset on a bad token would look identical to a server
  // with nothing loaded, and the user would never learn their token expired.
  const api = fakeAPI({ "/api/ruleset": { status: 401, body: {} } });
  try {
    await expect(fetchRuleset(api.base, "bad")).rejects.toThrow(/unauthorized/i);
  } finally {
    api.stop();
  }
});

// The participant id is the load-bearing half and the reason this asserts it
// separately from the role: control is a membership test of THIS id inside
// each actor's controllerIds (player.ts), so an id that arrives wrong hides a
// player's own characters from them. /api/me answers no control question
// itself — it stopped carrying a `controls` list on 2026-08-24, because the
// column behind it was never what granted anything.
test("fetchMe reports who the caller is", async () => {
  const api = fakeAPI({
    "/api/me": { body: { participantId: "p-1", name: "Lera", role: "player" } },
  });
  try {
    const me = await fetchMe(api.base, "t");
    expect(me.role).toBe("player");
    expect(me.participantId).toBe("p-1");
    expect(me.name).toBe("Lera");
  } finally {
    api.stop();
  }
});

// --- the failure paths ------------------------------------------------------
//
// Everything below pins an error path. The pattern the mutation gate keeps
// exposing across this client is that the happy path is tested and the
// refusals are not — so a blanked message or a deleted guard survives every
// test in the file. These assert the exact wording, because these strings are
// the only explanation a user or a DM ever gets.

test("an unexpected status names the route and the code", async () => {
  // Not 200/404/401/403 — a 500, a 502 from a proxy, anything. The default
  // arm is what turns "the panel is empty" into something reportable, and it
  // has to say WHICH route and WHAT code or it is no better than silence.
  const api = fakeAPI({ "/api/ruleset": { status: 500, body: {} } });
  try {
    await expect(fetchRuleset(api.base, "t")).rejects.toThrow("metadata: /api/ruleset returned 500");
  } finally {
    api.stop();
  }
});

test("a 404 on /api/me is a failure, not an absence", async () => {
  // Unlike a guide, identity has no meaningful "not there" state: a client
  // that cannot learn its own role cannot decide which panels to render, so
  // returning null would push an impossible state into every caller.
  const api = fakeAPI({});
  try {
    await expect(fetchMe(api.base, "t")).rejects.toThrow("metadata: /api/me is unavailable");
  } finally {
    api.stop();
  }
});

test("a 404 on /api/ruleset means the route is missing, and says so", async () => {
  // The server answers 200-with-empty-collections when nothing is loaded, so
  // a 404 cannot mean "no ruleset" — it means the endpoint is not there at
  // all, which is a different problem with a different fix.
  const api = fakeAPI({});
  try {
    await expect(fetchRuleset(api.base, "t")).rejects.toThrow("metadata: /api/ruleset is unavailable");
  } finally {
    api.stop();
  }
});

test("absent adventures are an empty list, not a crash and not a placeholder", async () => {
  // getJSON returns null on 404, so the optional chain and the `?? []` are
  // both load-bearing: without the chain this throws on null, and without the
  // fallback the caller gets undefined and renders nothing at all. The list
  // must also be EMPTY — a non-empty default would put a phantom adventure in
  // the picker.
  const api = fakeAPI({});
  try {
    const advs = await fetchAdventures(api.base, "t");
    expect(advs).toEqual([]);
    expect(advs.length).toBe(0);
  } finally {
    api.stop();
  }
});

test("the ruleset guide is read from /api/ruleset/guide and returned verbatim", async () => {
  // Asserting the TEXT, not just non-null: the path is a bare string literal,
  // and a blanked one still yields a well-formed null via the 404 arm — which
  // the "missing guide returns null" test above accepts. Only a guide that
  // actually comes back distinguishes the right route from no route.
  const api = fakeAPI({ "/api/ruleset/guide": { body: { guide: "# How to play\nRoll high." } } });
  try {
    expect(await fetchRulesetGuide(api.base, "t")).toBe("# How to play\nRoll high.");
    expect(api.seenPaths).toContain("/api/ruleset/guide");
  } finally {
    api.stop();
  }
});

test("an adventure guide is returned verbatim, and its absence is null", async () => {
  // fetchAdventureGuide's own `?? null` was unpinned: every existing test hit
  // its 403 arm. `??` and `&&` differ exactly here — on a guide that EXISTS,
  // `&&` yields null and the panel silently renders empty for an adventure
  // that has a guide.
  const api = fakeAPI({ "/api/adventures/keep/guide": { body: { guide: "The keep is cold." } } });
  try {
    expect(await fetchAdventureGuide(api.base, "t", "keep")).toBe("The keep is cold.");
    expect(await fetchAdventureGuide(api.base, "t", "absent")).toBeNull();
  } finally {
    api.stop();
  }
});

test("an adventure id is URL-encoded on the way into the path", async () => {
  const api = fakeAPI({});
  try {
    await fetchAdventureGuide(api.base, "t", "a b/c");
    expect(api.seenPaths).toContain("/api/adventures/a%20b%2Fc/guide");
  } finally {
    api.stop();
  }
});

test("the join link and roster are read from the routes the server actually serves", async () => {
  // The PATHS, spelled out. Both are new routes with no other caller, so a
  // typo here is a 404 the console degrades around silently — the DM simply
  // never sees a sharing panel and nothing says why.
  const seen: string[] = [];
  const server = Bun.serve({
    port: 0,
    fetch(req) {
      const path = new URL(req.url).pathname;
      seen.push(path);
      if (path === "/api/join-link") return Response.json({ open: true, secret: "s3cret" });
      if (path === "/api/participants") {
        return Response.json([{ participantId: "p-1", name: "Ari", role: "dm" }]);
      }
      return new Response("", { status: 404 });
    },
  });
  const base = `http://127.0.0.1:${server.port}`;
  try {
    const link = await fetchJoinLink(base, "tok");
    expect(link).toEqual({ open: true, secret: "s3cret" });

    const roster = await fetchParticipants(base, "tok");
    expect(roster).toEqual([{ participantId: "p-1", name: "Ari", role: "dm" }]);

    expect(seen).toEqual(["/api/join-link", "/api/participants"]);
  } finally {
    server.stop(true);
  }
});

test("a refused roster REJECTS rather than answering with an empty table", async () => {
  // 403 is not absence. [] would say "nobody is here", which can never be
  // true — the caller is always in their own roster — so answering it would
  // let the console drop its panel and blame the data instead of the
  // permission. getJSON's existing posture, asserted here because these two
  // routes are the first whose 403 is reachable in normal play: a participant
  // revoked mid-session hits it on the very next refresh.
  const server = Bun.serve({ port: 0, fetch: () => new Response("", { status: 403 }) });
  const base = `http://127.0.0.1:${server.port}`;
  try {
    await expect(fetchParticipants(base, "tok")).rejects.toThrow(/forbidden/);
    await expect(fetchJoinLink(base, "tok")).rejects.toThrow(/forbidden/);
  } finally {
    server.stop(true);
  }
});

test("the ruleset keeps an ability's item and rangeFrom and a place's abilities, and no item or rangeFrom the server does not send", async () => {
  const item = { place: "mike", form: "zulu" };
  const api = fakeAPI({
    "/api/ruleset": {
      body: {
        id: "rs", name: "RS", conditions: [], resources: [], properties: [], sheet: [], forms: [], catalogue: [],
        abilities: [
          { id: "golf", name: "Golf", range: 1, maxTargets: 1, usage: { kind: "atWill" }, item },
          { id: "hotel", name: "Hotel", range: 0, maxTargets: 1, usage: { kind: "atWill" } },
          { id: "juliet", name: "Juliet", maxTargets: 1, usage: { kind: "atWill" }, item, rangeFrom: "romeo" },
        ],
        places: [
          { key: "mike", name: "Mike", description: "Both forms.", forms: ["zulu", "yankee"], copies: true, states: [],
            abilities: false },
          { key: "november", name: "November", description: "Abilities.", forms: [], copies: false, states: [],
            abilities: true },
        ],
      },
    },
  });
  try {
    const rs = await fetchRuleset(api.base, "t");
    const byId = new Map(rs.abilities.map((a) => [a.id, a]));
    expect(byId.get("golf")?.item).toEqual(item);
    expect(byId.get("juliet")?.item).toEqual(item);
    expect(byId.get("juliet")?.rangeFrom).toBe("romeo");
    expect(Object.keys(byId.get("hotel") ?? {})).not.toContain("item");
    expect(Object.keys(byId.get("hotel") ?? {})).not.toContain("rangeFrom");
    expect(Object.keys(byId.get("golf") ?? {})).not.toContain("rangeFrom");
    expect(rs.places.map((p) => [p.key, p.abilities])).toEqual([["mike", false], ["november", true]]);
  } finally {
    api.stop();
  }
});
