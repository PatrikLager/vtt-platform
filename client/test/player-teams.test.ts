import "./support/dom";
import { test, expect } from "bun:test";
import { fromJson } from "@bufbuild/protobuf";
import { EnvelopeSchema, type Envelope } from "../../contract/gen/ts/vtt/v1/events_pb";
import { fold } from "../src/fold";
import { renderSpectator } from "../src/view/spectator";
import { renderPlayerPanel } from "../src/view/player";
import type { Me } from "../src/metadata";

// A character log as a seat is sent it: each actor on the log's own team or on
// none, and a change of team for an actor that joined or left it.

function env(seq: number, payload: Record<string, unknown>): Envelope {
  return fromJson(EnvelopeSchema, { sequence: String(seq), sessionId: "sess-1", ...payload } as never);
}

function log(teams: boolean): Envelope[] {
  const on = (team: string) => (teams ? { teamId: team } : {});
  const out = [
    env(1, { sessionStarted: { name: "Night" } }),
    env(2, { sceneCreated: { sceneId: "hall", name: "Hall", gridWidth: 6, gridHeight: 6 } }),
    env(3, { actorAdded: { actor: { actorId: "a1", name: "Lera", kind: "ACTOR_KIND_PARTY_MEMBER", ...on("band") } } }),
    env(4, { actorAdded: { actor: { actorId: "a2", name: "Tobbe", kind: "ACTOR_KIND_PARTY_MEMBER", ...on("band") } } }),
    env(5, { actorAdded: { actor: { actorId: "a3", name: "Wolf", kind: "ACTOR_KIND_NON_PARTY" } } }),
    env(6, { tokenPlaced: { tokenId: "t1", sceneId: "hall", actorId: "a1", position: { x: 1, y: 1 } } }),
    env(7, { tokenPlaced: { tokenId: "t2", sceneId: "hall", actorId: "a2", position: { x: 2, y: 1 } } }),
    env(8, { tokenPlaced: { tokenId: "t3", sceneId: "hall", actorId: "a3", position: { x: 3, y: 3 } } }),
    env(9, { actorControlGranted: { actorId: "a1", participantId: "p-me", kind: "ACTOR_KIND_PARTY_MEMBER" } }),
  ];
  if (teams) {
    out.push(env(10, { actorTeamChanged: { actorId: "a3", teamId: "band" } }));
    out.push(env(11, { actorTeamChanged: { actorId: "a2" } }));
    out.push(env(12, { actorTeamChanged: { actorId: "a1", teamId: "pack" } }));
  }
  out.push(env(13, { narrationAdded: { text: "Night falls." } }));
  return out;
}

function drawn(role: Me["role"], teams: boolean): string {
  const entries = log(teams);
  const st = fold(entries);
  const me: Me = { participantId: "p-me", name: "Me", role };
  const root = document.createElement("div");
  const panel = role === "player"
    ? renderPlayerPanel(st, me, [], { selectedActorId: "a1", selectedAbilityId: "", doorsArmed: false },
        async () => { throw new Error("nothing is sent"); }, () => {})
    : undefined;
  renderSpectator(root, st, entries, "open", { panel });
  return root.innerHTML;
}

// VTT-1488
test("a player's and a spectator's window draws a log that carries teams as the same log without them", () => {
  const held = fold(log(true)).Actors;
  expect([held["a1"]!.teamId, held["a2"]!.teamId, held["a3"]!.teamId]).toEqual(["pack", "", "band"]);
  for (const role of ["player", "spectator"] as const) {
    const withTeams = drawn(role, true);
    expect(withTeams).toBe(drawn(role, false));
    expect(withTeams).toContain("Night falls.");
    expect(withTeams).toContain("Lera");
    expect(withTeams.includes("<h2>Lera</h2>")).toBe(role === "player");
    for (const word of ["band", "pack", "team"]) expect(withTeams.toLowerCase()).not.toContain(word);
  }
});
