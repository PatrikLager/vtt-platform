import { test, expect } from "bun:test";
import { toJson } from "@bufbuild/protobuf";
import { ClientCommandSchema, JoinDoor, type ClientCommand } from "../../contract/gen/ts/vtt/v1/commands_pb";
import { ActorKind, NoteVisibility } from "../../contract/gen/ts/vtt/v1/events_pb";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import {
  moveToken, useAbility, addNarration, upsertNote,
  setJoinDoor, rotateJoinLink, promoteParticipant, removeParticipant, setViewpoint,
  speakAs, speakOutOfCharacter, addWhisper,
  addReference, changeReference, removeReference,
} from "../src/commands";

// Commands are asserted against the COMMITTED protojson fixtures in
// contract/testdata — the same files the Go and TS contract round-trip tests
// already use. That makes this a cross-language check rather than a
// self-consistency one: if the client's shape drifts from what the server
// parses, this fails, and no amount of "it works in my browser" hides it.
function fixture(name: string): Record<string, unknown> {
  return JSON.parse(
    readFileSync(join(import.meta.dir, "../../contract/testdata", name), "utf8"),
  ) as Record<string, unknown>;
}

/** Compare ignoring request_id, which is minted per send. */
function sameShape(got: Record<string, unknown>, want: Record<string, unknown>) {
  const { requestId: _g, ...g } = got;
  const { requestId: _w, ...w } = want;
  expect(g).toEqual(w);
}

test("moveToken matches the committed client_command fixture", () => {
  const cmd = moveToken("tok-ursus", { x: 5, y: 8 }, "charging the goblin line");
  sameShape(toJson(ClientCommandSchema, cmd) as Record<string, unknown>, fixture("client_command.json"));
});

test("useAbility matches the committed fixture, targets included", () => {
  const cmd = useAbility("act-ursus", "reckless-strike", ["act-goblin-2", "act-goblin-3"], "");
  sameShape(
    toJson(ClientCommandSchema, cmd) as Record<string, unknown>,
    fixture("use_ability_command.json"),
  );
});

// VTT-1123
test("useAbility through a reference matches the committed fixture", () => {
  const cmd = useAbility("act-ada", "golf", ["act-bo"], "ref-echo");
  sameShape(
    toJson(ClientCommandSchema, cmd) as Record<string, unknown>,
    fixture("use_ability_reference_command.json"),
  );
});

test("upsertNote matches the committed fixture", () => {
  const f = fixture("upsert_note_command.json") as { upsertNote: Record<string, string> };
  const cmd = upsertNote(f.upsertNote["key"]!, f.upsertNote["title"]!, f.upsertNote["text"]!, NoteVisibility.PUBLIC);
  sameShape(toJson(ClientCommandSchema, cmd) as Record<string, unknown>, f as never);
});

test("addWhisper matches the committed add_whisper fixture", () => {
  const f = fixture("add_whisper_command.json") as { addWhisper: { text: string; toActorIds: string[] } };
  const cmd = addWhisper(f.addWhisper.text, f.addWhisper.toActorIds);
  sameShape(toJson(ClientCommandSchema, cmd) as Record<string, unknown>, f as never);
  const toDM = toJson(ClientCommandSchema, addWhisper("I saw it", [], "act-tobbe")) as Record<string, any>;
  expect(toDM["addWhisper"]).toEqual({ text: "I saw it", fromActorId: "act-tobbe" });
});

test("addReference, changeReference and removeReference match the committed reference command fixtures", () => {
  sameShape(toJson(ClientCommandSchema, addReference("act-ada", "ref-echo", "echo", "mike", "oscar")) as Record<string, unknown>,
    fixture("add_reference_command.json"));
  sameShape(toJson(ClientCommandSchema, changeReference("act-ada", "ref-echo", "mike", "lima")) as Record<string, unknown>,
    fixture("change_reference_command.json"));
  sameShape(toJson(ClientCommandSchema, removeReference("act-ada", "ref-delta")) as Record<string, unknown>,
    fixture("remove_reference_command.json"));
});

test("a reference in a place that names no state carries none on the wire", () => {
  const added = toJson(ClientCommandSchema, addReference("act-ada", "ref-delta", "delta", "kilo", "")) as Record<string, any>;
  expect(added["addReference"]).toEqual({ actorId: "act-ada", referenceId: "ref-delta", reference: { entryId: "delta", place: "kilo" } });
  const changed = toJson(ClientCommandSchema, changeReference("act-ada", "ref-delta", "kilo", "")) as Record<string, any>;
  expect(changed["changeReference"]).toEqual({ actorId: "act-ada", referenceId: "ref-delta", place: "kilo" });
});

// VTT-1139
test("addReference carries the resources it is handed, and none when handed none", () => {
  const given = toJson(ClientCommandSchema,
    addReference("act-ada", "ref-juliet", "juliet", "november", "", { romeo: { current: 4, max: 7 } })) as Record<string, any>;
  expect(given["addReference"]).toEqual({
    actorId: "act-ada", referenceId: "ref-juliet", reference: { entryId: "juliet", place: "november" },
    resources: { romeo: { current: 4, max: 7 } },
  });
  const bare = toJson(ClientCommandSchema, addReference("act-ada", "ref-hotel", "hotel", "november", "")) as Record<string, any>;
  expect(bare["addReference"]).not.toHaveProperty("resources");
});

test("an omitted move reason is absent from the wire, not an empty string", () => {
  // protojson omits empty scalars, and sending `"reason": ""` would be a
  // different shape than the server's own fixtures show.
  const json = toJson(ClientCommandSchema, moveToken("t1", { x: 1, y: 1 })) as Record<string, any>;
  expect(json["moveToken"]).not.toHaveProperty("reason");
});

test("narration without a speaker omits `as`, and with one carries it", () => {
  const plain = toJson(ClientCommandSchema, addNarration("Table talk.")) as Record<string, any>;
  expect(plain["addNarration"]).not.toHaveProperty("as");

  const spoken = toJson(ClientCommandSchema, addNarration("You'll not pass!", "Goblin Cutter")) as Record<string, any>;
  expect(spoken["addNarration"]["as"]).toBe("Goblin Cutter");
});

// VTT-500
test("speakAs matches the committed add_narration fixture", () => {
  sameShape(toJson(ClientCommandSchema, speakAs("I draw my sword.", "act-fighter")) as Record<string, unknown>,
    fixture("add_narration_command.json"));
});

// VTT-501
test("speakOutOfCharacter matches the committed fixture, and carries a speaker only when given", () => {
  sameShape(toJson(ClientCommandSchema, speakOutOfCharacter("where is the pizza")) as Record<string, unknown>,
    fixture("add_narration_out_of_character_command.json"));
  const dm = toJson(ClientCommandSchema, speakOutOfCharacter("brb", "Goblin")) as Record<string, any>;
  expect(dm["addNarration"]["as"]).toBe("Goblin");
  expect(dm["addNarration"]["outOfCharacter"]).toBe(true);
});

test("an anchored narration sends both ends as strings (int64 on the wire)", () => {
  // int64 is a STRING in protojson. Sending numbers would be rejected by the
  // server's decoder, and only a fixture-shaped assertion catches it.
  const json = toJson(ClientCommandSchema, addNarration("Anchored.", "", [4, 6])) as Record<string, any>;
  expect(json["addNarration"]["anchorFromSeq"]).toBe("4");
  expect(json["addNarration"]["anchorToSeq"]).toBe("6");
});

test("every constructed command carries a request id", () => {
  // Without one the result is uncorrelatable and Wire.send never resolves.
  for (const cmd of [
    moveToken("t1", { x: 0, y: 0 }),
    useAbility("a1", "ab", ["a2"], ""),
    addNarration("x"),
    upsertNote("k", "t", "x", NoteVisibility.SECRET),
  ]) {
    expect(cmd.requestId).not.toBe("");
  }
});

test("request ids are unique across commands", () => {
  const ids = new Set([
    moveToken("t1", { x: 0, y: 0 }).requestId,
    moveToken("t1", { x: 0, y: 0 }).requestId,
    moveToken("t1", { x: 0, y: 0 }).requestId,
  ]);
  expect(ids.size).toBe(3);
});

// --- DM commands (T8) -------------------------------------------------------

import {
  startSession, endSession, addActor, placeToken, describeToken,
  loadAdventure, deleteNote, removeCondition, parseActorJSON,
} from "../src/commands";

test("loadAdventure matches the committed fixture", () => {
  sameShape(
    toJson(ClientCommandSchema, loadAdventure("goblin-ambush")) as Record<string, unknown>,
    fixture("load_adventure_command.json"),
  );
});

test("session start carries the name; end carries nothing", () => {
  const s = toJson(ClientCommandSchema, startSession("Night One")) as Record<string, any>;
  expect(s["startSession"]["name"]).toBe("Night One");
  const e = toJson(ClientCommandSchema, endSession()) as Record<string, any>;
  expect(e).toHaveProperty("endSession");
});

test("placeToken carries its geometry", () => {
  // WAS "createScene and placeToken carry their geometry" until 2026-09-02.
  // create_scene left the platform that day (Patrik's ruling, 2026-09-01: the
  // kernel serves maps, it does not make them), taking with it the two tests
  // that pinned its tile fan-out — the every-square rule they enforced did not
  // leave with it, it lives in internal/mapdef's CheckEverySquarePresent and
  // is exercised against real map files by internal/mapdef's own loader tests.
  const pt = toJson(ClientCommandSchema, placeToken("t1", "s1", "a1", { x: 2, y: 3 })) as Record<string, any>;
  expect(pt["placeToken"]).toMatchObject({ tokenId: "t1", sceneId: "s1", actorId: "a1" });
  expect(pt["placeToken"]["position"]).toMatchObject({ x: 2, y: 3 });
});

test("a zero position is still sent as a position, not omitted", () => {
  // protojson omits empty MESSAGES too. Placing at 0,0 must still carry a
  // position object, or the server sees "no position" and rejects the place.
  const pt = toJson(ClientCommandSchema, placeToken("t1", "s1", "a1", { x: 0, y: 0 })) as Record<string, any>;
  expect(pt["placeToken"]).toHaveProperty("position");
});

test("describeToken carries the token and all four texts", () => {
  const c = describeToken("t1", "a hunched goblin", "asleep", "Goblin Cutter", "wakes easily");
  expect(c.command.case).toBe("describeToken");
  expect(toJson(ClientCommandSchema, c) as Record<string, any>).toMatchObject({
    describeToken: { tokenId: "t1", name: "a hunched goblin", notes: "asleep", gmName: "Goblin Cutter", gmNotes: "wakes easily" },
  });
});

test("removeCondition names the actor and the condition", () => {
  const c = toJson(ClientCommandSchema, removeCondition("a1", "dazed")) as Record<string, any>;
  expect(c["removeCondition"]).toMatchObject({ actorId: "a1", conditionId: "dazed" });
});

test("deleteNote carries the key", () => {
  const d = toJson(ClientCommandSchema, deleteNote("kobold-den")) as Record<string, any>;
  expect(d["deleteNote"]["key"]).toBe("kobold-den");
});

// --- raw-JSON actor paste ---------------------------------------------------

test("a pasted actor is parsed into an addActor command", () => {
  const cmd = parseActorJSON(
    '{"actorId":"a1","name":"Lera","kind":"ACTOR_KIND_PARTY_MEMBER","attributes":{"brawn":3}}');
  expect(cmd).not.toBeInstanceOf(Error);
  const json = toJson(ClientCommandSchema, cmd as never) as Record<string, any>;
  expect(json["addActor"]["actor"]).toMatchObject({ actorId: "a1", name: "Lera" });
  expect(json["addActor"]["actor"]["attributes"]).toMatchObject({ brawn: 3 });
});

test("malformed JSON returns an explanatory Error rather than throwing", () => {
  // The DM is pasting by hand. A thrown exception blanks the console; a
  // returned error can be shown next to the box they are typing in.
  const err = parseActorJSON("{not json");
  expect(err).toBeInstanceOf(Error);
});

test("valid JSON that is not an actor is rejected before it reaches the wire", () => {
  // An actor with no id is refused by the server; catching it here tells the
  // DM which field is wrong instead of surfacing a generic rejection.
  const err = parseActorJSON('{"name":"No Id"}');
  expect(err).toBeInstanceOf(Error);
  expect((err as Error).message).toMatch(/actorId/i);
});

test("a pasted actor that does not say what it is names the field, not the wire", () => {
  // The paste path is the third way a DM creates an actor, and the server
  // refuses a kindless one exactly as it refuses a kindless form submission.
  // Catching it here names "kind" and offers the two values; the server's
  // rejection would arrive after the DM had moved on.
  const err = parseActorJSON('{"actorId":"a1","name":"Lera"}') as Error;
  expect(err).toBeInstanceOf(Error);
  // NAMING THE FIELD IS ASSERTED LITERALLY, because /kind/i cannot see it: the
  // two enum names below both contain "KIND", so the regex passes just as
  // happily on a message that opens with nothing at all and offers two values
  // for a question it never asked. Measured — emptying this fragment survived
  // the mutation gate against the loose assertion.
  expect(err.message).toContain('actor is missing "kind", which the server requires');
  expect(err.message).toContain("ACTOR_KIND_PARTY_MEMBER");
  expect(err.message).toContain("ACTOR_KIND_NON_PARTY");
});

test("a pasted actor that says what it is reaches the wire intact", () => {
  const cmd = parseActorJSON('{"actorId":"a1","name":"Lera","kind":"ACTOR_KIND_PARTY_MEMBER"}');
  expect(cmd).not.toBeInstanceOf(Error);
  const json = toJson(ClientCommandSchema, cmd as never) as Record<string, any>;
  expect(json["addActor"]["actor"]["kind"]).toBe("ACTOR_KIND_PARTY_MEMBER");
});

// VTT-672
test("a pasted actor whose resource current is null, left out or empty is refused, naming it", () => {
  const head = '{"actorId":"a1","name":"Lera","kind":"ACTOR_KIND_PARTY_MEMBER","resources":';
  for (const resources of [
    '{"focus":{"current":null,"max":3}}',
    '{"focus":{"max":3}}',
    '{"focus":{}}',
  ]) {
    const err = parseActorJSON(head + resources + "}");
    expect(err).toBeInstanceOf(Error);
    expect((err as Error).message).toContain('actor "a1": resources.focus.current');
    expect((err as Error).message).toContain("a resource gives its current");
  }
});

// VTT-672
test("a pasted actor names its first valueless resource, its keys sorted", () => {
  const err = parseActorJSON(
    '{"actorId":"a1","name":"Lera","kind":"ACTOR_KIND_PARTY_MEMBER",' +
      '"resources":{"zz":{"max":1},"aa":{"max":1},"mm":{"current":1}}}');
  expect((err as Error).message).toContain('actor "a1": resources.aa.current');
});

// VTT-672 VTT-679
test("a pasted actor whose resource current is 0, or has no maximum, reaches the wire", () => {
  const cmd = parseActorJSON(
    '{"actorId":"a1","name":"Lera","kind":"ACTOR_KIND_PARTY_MEMBER",' +
      '"resources":{"focus":{"current":0,"max":3},"spare":{"current":4}}}');
  expect(cmd).not.toBeInstanceOf(Error);
  const json = toJson(ClientCommandSchema, cmd as never) as Record<string, any>;
  expect(json["addActor"]["actor"]["resources"]).toMatchObject({ focus: { max: 3 }, spare: { current: 4 } });
});

// VTT-683
test("a pasted actor's ability ids reach the wire in their order", () => {
  const cmd = parseActorJSON(
    '{"actorId":"a1","name":"Lera","kind":"ACTOR_KIND_PARTY_MEMBER","abilityIds":["rally","fists","rally"]}');
  expect(cmd).not.toBeInstanceOf(Error);
  const json = toJson(ClientCommandSchema, cmd as never) as Record<string, any>;
  expect(json["addActor"]["actor"]["abilityIds"]).toEqual(["rally", "fists", "rally"]);
});

// VTT-672
test("a pasted actor whose resources are written null holds none, and reaches the wire", () => {
  const cmd = parseActorJSON('{"actorId":"a1","name":"Lera","kind":"ACTOR_KIND_PARTY_MEMBER","resources":null}');
  expect(cmd).not.toBeInstanceOf(Error);
});

// VTT-672
test("a pasted actor answers about its controller and its kind before a valueless current", () => {
  const resources = '"resources":{"focus":{"max":3}}';
  const ctrl = parseActorJSON(
    '{"actorId":"a1","controllerId":"p-2","kind":"ACTOR_KIND_PARTY_MEMBER",' + resources + "}") as Error;
  expect(ctrl.message).toContain("declares a controller");
  const kind = parseActorJSON('{"actorId":"a1",' + resources + "}") as Error;
  expect(kind.message).toContain('actor is missing "kind"');
});

test("a pasted actor answers about its controller before its kind, as the server does", () => {
  // Review finding, 2026-08-24. The server checks controller-before-kind on
  // purpose (gateway validateAddActor): "creation does not confer control" is a
  // misunderstanding of the model, and a caller told to add a kind first would
  // add one and resend the same forbidden shape. This file answered in the
  // OPPOSITE order, so the DM paid exactly the round trip that ordering exists
  // to prevent — locally about the kind, then over the wire about the
  // controller.
  const err = parseActorJSON('{"actorId":"a1","name":"Lera","controllerId":"p-2"}') as Error;
  expect(err).toBeInstanceOf(Error);
  expect(err.message).toMatch(/grant_actor_control/);
  // And it must not be the kind message, even though the kind is absent too.
  expect(err.message).not.toMatch(/"kind"/);
});

test("the controller refusal says what is wrong AND what confers control instead", () => {
  // One message, three fragments, and the assertion above reads only the
  // middle one — so emptying either end left a DM with a refusal that names no
  // offence, or one that names it and then stops. Both halves are load-bearing
  // for the same reason the check is: a DM who is told only "grant_actor_control"
  // does not know which of the fields they pasted offended, and a DM who is
  // told only what offended retypes the same actor with the controller moved.
  const err = parseActorJSON('{"actorId":"a1","name":"Lera","controllerId":"p-2"}') as Error;
  expect(err.message).toContain("actor declares a controller, which creating it may not do");
  expect(err.message).toContain("no controller, then grant it");
});

test("a controller declared in the REPEATED field is refused too", () => {
  // Actor carries BOTH controller fields — `controller_id` and the
  // `controller_ids` a grant appends to — and a paste can set either. The
  // repeated one is not the exotic case: it is what a DM gets by copying an
  // actor OUT of a running campaign, where every controller a grant conferred
  // lives in the list and the singular field is often empty.
  //
  // The kind is stated deliberately, so that nothing but the controller check
  // can produce a refusal here. Without it the guard one branch down answers
  // instead, and this test would pass with the controller_ids arm deleted.
  const err = parseActorJSON(
    '{"actorId":"a1","name":"Lera","kind":"ACTOR_KIND_PARTY_MEMBER","controllerIds":["p-2"]}',
  ) as Error;
  expect(err).toBeInstanceOf(Error);
  expect(err.message).toContain("actor declares a controller, which creating it may not do");
});

test("an unknown field in a pasted actor is rejected, not silently dropped", () => {
  // Silently dropping it would let a DM believe they set something they did
  // not — the same reason the server's own decoder is strict.
  const err = parseActorJSON('{"actorId":"a1","hitPoints":10}');
  expect(err).toBeInstanceOf(Error);
});

test("addActor states what the actor IS, and the kind reaches the wire", () => {
  // Actor-kind Task 7. The server refuses an add_actor that states no kind
  // (gateway validateAddActor), so a builder that could not express one would
  // put a bounced command on every caller's path — the same argument that made
  // grantActorControl's `kind` a required parameter rather than an optional
  // one with a default.
  //
  // BOTH VALUES, because a builder that hardwired either would pass a
  // single-valued assertion while making half the callers wrong.
  const pc = toJson(ClientCommandSchema, addActor("a1", "Lera", ActorKind.PARTY_MEMBER)) as Record<string, any>;
  expect(pc["addActor"]["actor"]["kind"]).toBe("ACTOR_KIND_PARTY_MEMBER");
  const npc = toJson(ClientCommandSchema, addActor("a2", "Goblin", ActorKind.NON_PARTY)) as Record<string, any>;
  expect(npc["addActor"]["actor"]["kind"]).toBe("ACTOR_KIND_NON_PARTY");
});

test("addActor cannot confer control, whatever a caller passes it", () => {
  // Visibility spec §5.1: control is conferred exactly once, by a grant that
  // says what it is conferring. The builder used to take an optional
  // `controllerId` and put it on the wire, which created a party member with
  // no kind stated and no refusal on the path.
  //
  // The SECOND assertion is the load-bearing one. Dropping the parameter from
  // the signature is a TypeScript fact, and `bun test` runs JavaScript — a
  // builder that still spread a third argument onto the actor would pass a
  // shape assertion written against a two-argument call and fail here. The
  // cast is what lets a JS caller try what the type system has stopped
  // forbidding, which is exactly the caller the server's refusal exists for.
  const npc = toJson(ClientCommandSchema, addActor("a1", "Goblin", ActorKind.NON_PARTY)) as Record<string, any>;
  expect(npc["addActor"]["actor"]).not.toHaveProperty("controllerId");
  expect(npc["addActor"]["actor"]).not.toHaveProperty("controllerIds");

  const smuggle = addActor as unknown as (...args: unknown[]) => ClientCommand;
  const pc = toJson(ClientCommandSchema, smuggle("a2", "Lera", ActorKind.PARTY_MEMBER, "p-1")) as Record<string, any>;
  expect(pc["addActor"]["actor"]).not.toHaveProperty("controllerId");
  expect(pc["addActor"]["actor"]).not.toHaveProperty("controllerIds");
});

// --- the two rejection messages, and the id fallback -------------------------

test("malformed JSON is reported AS malformed JSON, not as a bad actor", () => {
  // Both failure arms return an Error, so "is an Error" cannot tell them
  // apart — and they send the DM to different places. "not valid JSON" means
  // look at the brackets; "not a valid actor" means the shape is wrong. An
  // empty catch here silently falls through to the second arm and misreports
  // every syntax error as a schema error.
  const err = parseActorJSON("{not json") as Error;
  expect(err).toBeInstanceOf(Error);
  expect(err.message).toMatch(/^not valid JSON: /);
});

test("a well-formed non-actor is reported as a bad actor, and says why", () => {
  // The other arm, asserted the same way: the underlying decoder's complaint
  // is preserved after the prefix, because "not a valid actor" alone does not
  // say WHICH field offended.
  const err = parseActorJSON('{"actorId":"a1","hitPoints":10}') as Error;
  expect(err).toBeInstanceOf(Error);
  expect(err.message).toMatch(/^not a valid actor: /);
  expect(err.message.length).toBeGreaterThan("not a valid actor: ".length);
});

test("request ids stay unique when crypto.randomUUID is unavailable", () => {
  // The fallback exists for non-browser embedders, and nothing ever ran it —
  // every test executes under Bun, where crypto is present. Uniqueness is the
  // whole contract: Wire keys its pending map by request id, so a collision
  // resolves the WRONG caller's promise, which is a bug that presents as one
  // command's result appearing under another command.
  const real = globalThis.crypto;
  try {
    // @ts-expect-error deliberately removing a global to reach the fallback
    delete globalThis.crypto;
    const ids = [
      moveToken("t1", { x: 0, y: 0 }).requestId,
      moveToken("t1", { x: 0, y: 0 }).requestId,
      moveToken("t1", { x: 0, y: 0 }).requestId,
    ];
    expect(new Set(ids).size).toBe(3);
    for (const id of ids) {
      // `req-` then base36 time, then base36 counter. Pinned as a shape
      // because a counter running the wrong way injects a second `-` and
      // makes the two components ambiguous to anything that splits on it.
      expect(id).toMatch(/^req-[0-9a-z]+-[0-9a-z]+$/);
    }
  } finally {
    Object.defineProperty(globalThis, "crypto", { value: real, configurable: true, writable: true });
  }
});

test("crypto.randomUUID is used when it IS available", () => {
  // The other side of the same branch. Without this, a condition forced to
  // always-fallback looks identical to correct behaviour, and the platform
  // UUID — the thing that makes collisions negligible rather than merely
  // unlikely — silently stops being used.
  const real = globalThis.crypto;
  try {
    Object.defineProperty(globalThis, "crypto", {
      value: { randomUUID: () => "FIXED-UUID" },
      configurable: true,
      writable: true,
    });
    expect(moveToken("t1", { x: 0, y: 0 }).requestId).toBe("req-FIXED-UUID");
  } finally {
    Object.defineProperty(globalThis, "crypto", { value: real, configurable: true, writable: true });
  }
});

test("the door commands name themselves and carry an EXPLICIT open/closed", () => {
  // The enum is the point. protojson omits zero values, so a bool field would
  // put CLOSED on the wire as an absent field — making "shut the door"
  // indistinguishable from a client that forgot to say. The server refuses
  // UNSPECIFIED rather than guessing, so the builder must never produce it.
  const open = setJoinDoor(true);
  expect(open.command.case).toBe("setJoinDoor");
  expect(open.command.value).toMatchObject({ door: JoinDoor.OPEN });

  const shut = setJoinDoor(false);
  expect(shut.command.case).toBe("setJoinDoor");
  expect(shut.command.value).toMatchObject({ door: JoinDoor.CLOSED });
  // Asserted explicitly: OPEN and CLOSED must differ, and neither may be the
  // zero value. A builder that produced UNSPECIFIED for one of them would be
  // refused by the server every time, and the console would look broken.
  expect(JoinDoor.CLOSED).not.toBe(JoinDoor.UNSPECIFIED);
  expect(JoinDoor.OPEN).not.toBe(JoinDoor.UNSPECIFIED);
});

test("rotating the link is its own command, carrying nothing", () => {
  const cmd = rotateJoinLink();
  expect(cmd.command.case).toBe("rotateJoinLink");
  expect(cmd.requestId).not.toBe("");
});

test("a perch names the shoulder the spectator chose", () => {
  // The client half of set_viewpoint: it names the actor whose log the
  // connection is to be sent (SPEC-015).
  const cmd = setViewpoint("act-fighter");
  expect(cmd.command.case).toBe("setViewpoint");
  expect(cmd.command.value).toMatchObject({ actorId: "act-fighter" });
  expect(cmd.requestId).not.toBe("");
});

test("the empty actor id is a COMMAND, not a silence", () => {
  // "Naming no actor is how a bird LEAVES a shoulder without immediately
  // sitting on another" (internal/gateway/viewpoint.go). It is a real state
  // the server accepts and acts on, so the builder must produce a real
  // command for it — a builder that answered null, or that skipped the send,
  // would leave a spectator with no way to stop seeing.
  //
  // On the wire the empty string VANISHES, because protojson omits empty
  // scalars. That is the shape the server reads as "un-perch": what carries
  // the meaning is the PRESENCE of the set_viewpoint arm, not a field inside
  // it. Both halves are asserted, because an implementation that dropped the
  // arm as well would look identical from inside the built object.
  const cmd = setViewpoint("");
  expect(cmd.command.case).toBe("setViewpoint");
  const json = toJson(ClientCommandSchema, cmd) as Record<string, any>;
  expect(json).toHaveProperty("setViewpoint");
  expect(json["setViewpoint"]).not.toHaveProperty("actorId");
});

test("promotion names the participant and spectator, the one role it may name", () => {
  // The client half of promote_participant, which shipped without one: the
  // command reached the contract, authz and the MCP tool list in J3 and no
  // console could issue it.
  const cmd = promoteParticipant("p-7");
  expect(cmd.command.case).toBe("promoteParticipant");
  expect(cmd.command.value).toMatchObject({ participantId: "p-7", role: "spectator" });
});

test("a removal names the participant and carries a request id", () => {
  const cmd = removeParticipant("p-7");
  expect(cmd.command.case).toBe("removeParticipant");
  expect(cmd.command.value).toMatchObject({ participantId: "p-7" });
  expect(cmd.requestId).not.toBe("");
});

// --- door and map commands (Task 1: hands on the board) ---------------------

import { openDoor, closeDoor, loadMap } from "../src/commands";

// command-surface.test.ts proves each of these has a same-named builder; it
// does not look at what that builder puts on the wire. sceneId and mapId are
// both plain strings, which is exactly the shape a builder wired to the
// wrong oneof case, or with its arguments transposed, would still satisfy —
// nothing in the type checker would catch it. These three assert the EXACT
// object (toEqual, not toMatchObject), the same idiom sameShape already uses
// against a fixture: here the "fixture" is a literal, not a committed file
// (see commands.ts's file header for what that distinction is worth), but a
// subset match would still let a stray or misplaced field through unnoticed.

test("openDoor matches the client's own expected shape, scene and square in order", () => {
  const cmd = openDoor("scn-vault", { x: 3, y: 4 });
  sameShape(toJson(ClientCommandSchema, cmd) as Record<string, unknown>, {
    openDoor: { sceneId: "scn-vault", at: { x: 3, y: 4 } },
  });
});

test("closeDoor matches the client's own expected shape, scene and square in order", () => {
  const cmd = closeDoor("scn-cellar", { x: 7, y: 1 });
  sameShape(toJson(ClientCommandSchema, cmd) as Record<string, unknown>, {
    closeDoor: { sceneId: "scn-cellar", at: { x: 7, y: 1 } },
  });
});

// VTT-883
test("openDoor naming an actor matches the committed open_door_command fixture", () => {
  const cmd = openDoor("cellar", { x: 4, y: 2 }, "act-lera");
  sameShape(toJson(ClientCommandSchema, cmd) as Record<string, unknown>, fixture("open_door_command.json"));
});

test("closeDoor naming an actor carries it beside the scene and the square", () => {
  const cmd = closeDoor("cellar", { x: 4, y: 2 }, "act-lera");
  sameShape(toJson(ClientCommandSchema, cmd) as Record<string, unknown>, {
    closeDoor: { sceneId: "cellar", at: { x: 4, y: 2 }, actorId: "act-lera" },
  });
});

test("loadMap matches the client's own expected shape", () => {
  const cmd = loadMap("map-crypt");
  sameShape(toJson(ClientCommandSchema, cmd) as Record<string, unknown>, {
    loadMap: { mapId: "map-crypt" },
  });
});

// --- forward-only removals (retraction-leaves Tasks 8 and 9) -----------------

import { removeToken, removeActor } from "../src/commands";

test("removeActor matches the client's own expected shape", () => {
  // Same idiom, one level up: a bare actorId is exactly the shape a builder
  // wired to the wrong oneof case would still satisfy under toMatchObject,
  // so the full object is compared.
  const cmd = removeActor("act-goblin-2");
  sameShape(toJson(ClientCommandSchema, cmd) as Record<string, unknown>, {
    removeActor: { actorId: "act-goblin-2" },
  });
});

test("removeToken matches the client's own expected shape", () => {
  // Same idiom as openDoor/closeDoor/loadMap directly above (this file's own
  // comment on why the exact object, not a subset, is asserted): a bare
  // tokenId is exactly the shape a builder wired to the wrong oneof case
  // would still satisfy under toMatchObject, so the full object is compared.
  const cmd = removeToken("tok-goblin-2");
  sameShape(toJson(ClientCommandSchema, cmd) as Record<string, unknown>, {
    removeToken: { tokenId: "tok-goblin-2" },
  });
});
