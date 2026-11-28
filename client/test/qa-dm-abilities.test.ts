import { expect, test } from "bun:test";
import { create } from "@bufbuild/protobuf";
import { ActorKind, EnvelopeSchema } from "../../contract/gen/ts/vtt/v1/events_pb";
import { fold } from "../src/fold";

let seq = 0;
const env = (payload: unknown) =>
  create(EnvelopeSchema, { eventId: `qa-${++seq}`, sequence: BigInt(seq), payload: payload as never });

const added = (actorId: string, name: string, abilityIds: string[]) =>
  env({ case: "actorAdded", value: { actor: { actorId, name, kind: ActorKind.PARTY_MEMBER, abilityIds } } });

// VTT-717, VTT-720, VTT-721, VTT-722
test("qaDMAb: the client's fold refuses a give or a take the gateway refuses", () => {
  const base = () => [added("qa12-a", "Alpha", ["x", "y", "x"])];
  const given = (actorId: string, abilityId: string) => env({ case: "abilityGiven", value: { actorId, abilityId } });
  const taken = (actorId: string, abilityId: string) => env({ case: "abilityTaken", value: { actorId, abilityId } });

  expect(() => fold([...base(), given("nobody", "z")] as never)).toThrow();
  expect(() => fold([...base(), taken("nobody", "x")] as never)).toThrow();
  expect(() => fold([...base(), given("qa12-a", "x")] as never)).toThrow();
  expect(() => fold([...base(), taken("qa12-a", "z")] as never)).toThrow();
  expect(() => fold([...base(), given("qa12-a", "")] as never)).toThrow();

  const ok = fold([...base(), given("qa12-a", "z"), taken("qa12-a", "x")] as never);
  expect(ok.Actors["qa12-a"]!.abilityIds).toEqual(["y", "z"]);
});
