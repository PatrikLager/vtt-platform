import { test, expect } from "bun:test";
import { fromJson } from "@bufbuild/protobuf";
import { EnvelopeSchema, type Envelope } from "../../contract/gen/ts/vtt/v1/events_pb";
import { fold, foldToDumpJSON } from "../src/fold";
import { FoldError } from "../src/state";

// The client's arms for teamAdded and stanceChanged, mirroring engine.Apply's:
// internal/engine/team_test.go holds the server's cases.

function env(seq: number, payload: Record<string, unknown>): Envelope {
  return fromJson(EnvelopeSchema, {
    eventId: `evt-${seq}`, sequence: String(seq), sessionId: "sess-1", actorRole: "dm", participantId: "p-dm", ...payload,
  } as never);
}

type Toward = Record<string, string | number>;
const added = (seq: number, teamId: string, name: string, toward: Toward = {}) =>
  env(seq, { teamAdded: { teamId, name, stances: Object.entries(toward).map(([t, stance]) => ({ teamId: t, stance })) } });
const changed = (seq: number, teamA: string, teamB: string, stance: string | number) =>
  env(seq, { stanceChanged: { teamA, teamB, stance } });

const ENEMY = 1, NEUTRAL = 2, ALLIED = 3;
const three: Envelope[] = [
  env(1, { sessionStarted: { name: "S" } }),
  added(2, "band", "The Band"),
  added(3, "watch", "The Watch", { band: "STANCE_ALLIED" }),
  added(4, "raiders", "The Raiders", { watch: "STANCE_NEUTRAL", band: "STANCE_ENEMY" }),
];

// VTT-1252 VTT-1260
test("a teamAdded is held under its id with its name and each pair's stance, read either way", () => {
  const st = fold(three);
  expect(st).toEqual({
    ...fold(three.slice(0, 1)),
    Teams: {
      band: { Name: "The Band", Stances: { watch: ALLIED, raiders: ENEMY } },
      watch: { Name: "The Watch", Stances: { band: ALLIED, raiders: NEUTRAL } },
      raiders: { Name: "The Raiders", Stances: { band: ENEMY, watch: NEUTRAL } },
    },
  } as never);
});

// VTT-1261
test("a stanceChanged replaces its pair's stance whichever team is named first", () => {
  const st = fold([...three, changed(5, "raiders", "band", "STANCE_NEUTRAL")]);
  expect(st.Teams!["band"]!.Stances).toEqual({ watch: ALLIED, raiders: NEUTRAL });
  expect(st.Teams!["raiders"]!.Stances).toEqual({ band: NEUTRAL, watch: NEUTRAL });
  expect(st.Teams!["watch"]!.Stances).toEqual({ band: ALLIED, raiders: NEUTRAL });
});

// VTT-1253 VTT-1254 VTT-1255 VTT-1256 VTT-1257 VTT-1258 VTT-1259 VTT-1262
// VTT-1263 VTT-1264
test("the fold refuses the teamAdded and the stanceChanged the server's fold refuses", () => {
  const all = { band: "STANCE_NEUTRAL", watch: "STANCE_NEUTRAL", raiders: "STANCE_NEUTRAL" };
  const refused: Record<string, Envelope> = {
    "a held id": added(5, "watch", "Another", all),
    "an empty id": added(5, "", "The Crowd", all),
    "an over-long id": added(5, "x".repeat(129), "The Crowd", all),
    "an empty name": added(5, "crowd", "", all),
    "an over-long name": added(5, "crowd", "x".repeat(257), all),
    "a held team left without a stance": added(5, "crowd", "The Crowd", { band: "STANCE_NEUTRAL", raiders: "STANCE_NEUTRAL" }),
    "a stance toward a team not held": added(5, "crowd", "The Crowd", { ...all, ghosts: "STANCE_ENEMY" }),
    "a stance toward itself": added(5, "crowd", "The Crowd", { ...all, crowd: "STANCE_ALLIED" }),
    "an unspecified stance": added(5, "crowd", "The Crowd", { ...all, watch: "STANCE_UNSPECIFIED" }),
    "an unknown stance": added(5, "crowd", "The Crowd", { ...all, watch: 99 }),
    "a change for a team not held": changed(5, "band", "ghosts", "STANCE_ENEMY"),
    "a change for a first team not held": changed(5, "ghosts", "band", "STANCE_ENEMY"),
    "a change for a team toward itself": changed(5, "band", "band", "STANCE_ALLIED"),
    "a change to no stance": changed(5, "band", "raiders", "STANCE_UNSPECIFIED"),
    "a change to an unknown stance": changed(5, "band", "raiders", 99),
  };
  for (const [what, e] of Object.entries(refused)) {
    expect(() => fold([...three, e]), what).toThrow(FoldError);
  }
  const twice = added(5, "crowd", "The Crowd", all);
  (twice.payload.value as { stances: unknown[] }).stances.push({ teamId: "watch", stance: NEUTRAL });
  expect(() => fold([...three, twice]), "one team named twice").toThrow(FoldError);
  expect(fold([...three, added(5, "crowd", "The Crowd", all), changed(6, "band", "raiders", "STANCE_ENEMY")]).Teams!["crowd"]!.Name)
    .toBe("The Crowd");
});

test("the dump writes a campaign's teams as the server's dump does, and none when it holds none", () => {
  expect(JSON.parse(foldToDumpJSON(three.slice(0, 1)))).not.toHaveProperty("Teams");
  const one = foldToDumpJSON(three.slice(0, 2));
  expect(one).toContain(`  "Teams": {\n    "band": {\n      "Name": "The Band",\n      "Stances": {}\n    }\n  },\n`);
  const all = foldToDumpJSON(three);
  expect(all).toContain(
    `    "raiders": {\n      "Name": "The Raiders",\n      "Stances": {\n        "band": 1,\n        "watch": 2\n      }\n    },\n`);
  const keys = Object.keys(JSON.parse(all));
  expect(keys.slice(keys.indexOf("Sessions"), keys.indexOf("Tokens") + 1)).toEqual(["Sessions", "Teams", "Tokens"]);
});

const actor = (seq: number, actorId: string, teamId?: string) =>
  env(seq, { actorAdded: { actor: { actorId, name: `Actor ${actorId}`, kind: "ACTOR_KIND_NON_PARTY", teamId: teamId ?? "" } } });
const moved = (seq: number, actorId: string, teamId?: string) =>
  env(seq, { actorTeamChanged: { actorId, teamId: teamId ?? "" } });

// VTT-1271
test("an actor is folded on the team it names, and an actorTeamChanged replaces that team alone", () => {
  const cast = [...three, actor(5, "ash", "band"), actor(6, "bo"), actor(7, "cy", "a team not held")];
  const before = fold(cast);
  expect([before.Actors["ash"]!.teamId, before.Actors["bo"]!.teamId, before.Actors["cy"]!.teamId])
    .toEqual(["band", "", "a team not held"]);
  for (const team of ["raiders", "a team not held", undefined]) {
    const after = fold([...cast, moved(8, "ash", team)]);
    expect(after.Actors["ash"]!.teamId).toBe(team ?? "");
    expect(after).toEqual({ ...before, Actors: { ...before.Actors, ash: { ...before.Actors["ash"]!, teamId: team ?? "" } } });
  }
});

// VTT-1272
test("the fold refuses an actorTeamChanged for an actor it does not hold", () => {
  const cast = [...three, actor(5, "ash", "band")];
  expect(() => fold([...cast, moved(6, "nobody", "band")])).toThrow(FoldError);
  expect(() => fold([...cast, moved(6, "", "band")])).toThrow(FoldError);
});

test("the dump writes an actor's team last, and none for an actor on none", () => {
  const dump = foldToDumpJSON([...three, actor(5, "ash", "band"), actor(6, "bo")]);
  expect(dump).toContain(`    "ash": {\n      "actor_id": "ash",\n      "name": "Actor ash",\n      "kind": 2,\n      "team_id": "band"\n    }`);
  expect(dump).toContain(`    "bo": {\n      "actor_id": "bo",\n      "name": "Actor bo",\n      "kind": 2\n    }`);
});
