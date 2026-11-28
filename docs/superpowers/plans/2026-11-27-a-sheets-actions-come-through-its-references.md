# Plan: a sheet's actions come through its references, and an ability reads the item it is used with

- **Ticket:** `docs/superpowers/specs/2026-11-27-a-sheets-actions-come-through-its-references-design.md`
  (blueprint principles 5, 23, 25, 26, 27, 28, 34 and 35; ADR-012 §3, §5 and
  "Build order", step 1 item 5, the third of its three tickets).
- **Verdict:** passes, with gaps (below).
  - Verified 2026-11-27 with the dev-cycle `verify-ticket` skill against
    `bf67d34` (= `origin/main`). The work ran on
    `feat/a-sheets-actions-come-through-its-references` in the worktree
    `vtt-platform-visibility`, with the ticket untracked. The verifier did
    not write the ticket.
  - The verifier also wrote this plan, as the skill directs.
  - Nothing in the repository was edited.
  - Not run: `task check`, `task e2e`, Stryker, gremlins, `task
    build:client` and `requirement-id`.
  - Probes P1 and P2 ran in a copy of the tree made with `git archive HEAD`
    in the session's scratchpad. P2 read the copy of the alpha campaign's
    `log.db` that the brief named, and never `~/dev/vtt-alpha`.
  - `git status` afterwards showed only the ticket.
- **To be committed as:** `docs/superpowers/plans/2026-11-27-a-sheets-actions-come-through-its-references.md`.
- **Base:** `bf67d34`. **Branch:** `feat/a-sheets-actions-come-through-its-references`.
- **Owner's rulings taken in:**
  - 2026-11-24: item 5 is three tickets. 5a is done (SPEC-027) and 5b is
    done (SPEC-028). 5c, this one, covers the actions a sheet reaches
    through its references, in place of `Actor.ability_ids`. Only the DM and
    the agent change what a sheet carries until step 2 makes equipping an
    effect. tavern-brawl gets only what tests need.
  - 2026-11-24, during 5a: "Du kan sätta vilka värden du vill när det gäller
    utrustning. Det viktiga är att vi kan läsa och använda vilka värden som
    helst för vilken utrustning som helst oberoende av regelverket." An
    ability reading its item works for any form and key a ruleset declares.
    Every test uses invented forms and keys, and nothing special-cases
    dnd45e's weapon.
  - 2026-11-27, at this ticket's scoping, two answers.
    - (1) "Förmågan läser sitt föremål": an ability names the place and the
      form it draws its item from (Staggering Blow: a weapon in Wielded). It
      reads that item's values and is offered only while such an item is
      there, and a use names which item. A stolen or stowed sword stops the
      attack. An ability that uses no item (Rally) is unchanged. Not the
      other direction, an entry naming the abilities it offers.
    - (2) One ticket, its tasks committed separately (as 5b), so it also
      replaces `ability_ids` and `give_ability`/`take_ability` by
      references.
  - 2026-11-25: no player is told that their character gained or lost an
    item, so a thief's success is not announced. The sheet shows the change
    when the DM makes it. A place has no limit. No charges.
  - 2026-11-15, "an ability is given with its value": a give of a limited
    ability carries the value of the resource it spends when the sheet lacks
    it. 0 is a value, and a missing value is refused. A take removes every
    cost resource that no remaining ability on the sheet spends, and a
    shared one stays. The same holds where a sheet enters.
  - 2026-11-14: a player is told when an ability is given to, or taken
    from, a controlled party member (VTT-733).
  - 2026-11-06: sight decides; no visibility per property.
  - 2026-11-08: the DM owns the fit; no automatic default the DM did not
    write.
  - 2026-10-21: what is almost certainly theoretical gets no code, no test
    and no debt.
  - 2026-09-04: no migration; delete the old solution first.
  - 2026-11-03: a ruleset update that breaks a running campaign is
    theoretical. There is no migration mechanism: the DM updates the
    campaign and loads both again.
  - Standing rules:
    - one source per fact (2026-09-23);
    - no counts or measured figures in prose meant to last;
    - a code comment is a warning or a pointer (rule 10);
    - the client's full mutation run happens only when the owner asks;
    - push and merge happen on his word.
- **Signed off:** 2026-11-27 by the owner: OD-1 A, OD-2 A, and the rest
  "Godkänd", with D11's withdrawal of `give_ability` and `take_ability`
  named to him as a break of principle 5. OD-3 B: asked whether a bow's
  reach comes from the bow, he answered "som med alla utrusting, så ska
  utrustingen hålla sina värden …" (quoted in full under OD-3), read as B
  and told to him so. D21 carries it, with R41 to R43.
- **Ids:** Allocated at Task 0 with `requirement-id`, after sign-off,
  VTT-1076 to VTT-1154. The `R` labels below are this plan's, and each
  task's citations read through them: R1 VTT-1076, VTT-1077 (succeeds
  VTT-1017); R2 VTT-1078, VTT-1079 (succeeds VTT-1020); R3 VTT-1080
  (succeeds VTT-1037); R5 VTT-1081; R7 VTT-1082; R8 VTT-1083, VTT-1084; R9
  VTT-1085 (succeeds VTT-626), VTT-1086; R10 VTT-1087, VTT-1088; R11
  VTT-1089; R12 VTT-1090; R14 VTT-1091, VTT-1092; R41 VTT-1093, VTT-1094;
  R42 VTT-1095; R15 VTT-1096, VTT-1097; R16 VTT-1098, VTT-1099; R43
  VTT-1100, VTT-1125 (succeeds VTT-439); R17 VTT-1101; R18 VTT-1102; R19
  VTT-1103 (succeeds VTT-690); R20 VTT-1104; R21 VTT-1105 (succeeds
  VTT-691); R22 VTT-1106 (succeeds VTT-731), VTT-1107 (succeeds VTT-1031);
  R23 VTT-1108 (succeeds VTT-701), VTT-1109 (succeeds VTT-694); D6 VTT-1110
  (succeeds VTT-804); R24 VTT-1111 (succeeds VTT-1040), VTT-1112 (succeeds
  VTT-1039), VTT-1113 (succeeds VTT-1070), VTT-1114 (succeeds VTT-775); R25
  VTT-1115 (succeeds VTT-1043), VTT-1116 (succeeds VTT-1072), VTT-1117
  (succeeds VTT-776); R26 VTT-1118 (succeeds VTT-777); R27 VTT-1119
  (succeeds VTT-700), VTT-1145 (succeeds VTT-729), VTT-1146 (succeeds
  VTT-786); R29 VTT-1120 (succeeds VTT-695), VTT-1121 (succeeds VTT-843),
  VTT-1122 (succeeds VTT-846); R30 VTT-1123 (succeeds VTT-441); R31 VTT-1124
  (succeeds VTT-1056); R32 VTT-1126 (succeeds VTT-760), VTT-1127 (succeeds
  VTT-761), VTT-1131 (succeeds VTT-1046); R33 VTT-1128 (succeeds VTT-762),
  VTT-1129 (succeeds VTT-763), VTT-1130 (succeeds VTT-765), VTT-1147
  (succeeds VTT-801); R34 VTT-1132 (succeeds VTT-991), VTT-1133 (succeeds
  VTT-988), VTT-1134 (succeeds VTT-1048), VTT-1135 (succeeds VTT-1050),
  VTT-1148 (succeeds VTT-989), VTT-1149 (succeeds VTT-799), VTT-1150
  (succeeds VTT-992); R35 VTT-1136 (succeeds VTT-1051, VTT-785, VTT-735),
  VTT-1137 (succeeds VTT-787), VTT-1138; R36 VTT-1139 (succeeds VTT-788),
  VTT-1140 (succeeds VTT-730); R37 VTT-1141, VTT-1142 (withdrawn
  2026-11-28), VTT-1151 (succeeds VTT-783), VTT-1152 (succeeds VTT-784),
  VTT-1153 (succeeds VTT-1067), VTT-1154 (succeeds VTT-1029); R38
  VTT-1143; R39 VTT-1144. D6's VTT-1110 succeeds VTT-804, which Task 6
  withdraws. Allocated during the tasks:
  - VTT-1155 (Task 1, the copies rule in a place that holds abilities, R3);
  - VTT-1156 (Task 3, the walk of a branch the smoke use does not take,
    R15);
  - VTT-1157 to VTT-1161 (Task 5, the console's value fields for Task 10,
    R36);
  - VTT-1162 (Task 8, a board click with an armed pair sends no move);
  - VTT-1163 (Task 11, succeeds VTT-778: with no ruleset, no actor is
    refused for the abilities it holds by reference against its
    resources);
  - VTT-1164 (Task 11, succeeds VTT-1068: a correction's reference frames
    after its condition frames, since no correction sends ability frames).

## The verdict, check by check

1. **Every path resolves. By command.**
   - A loop over every backticked path in the ticket (`grep -oE` and `test
     -e`) finds every file and directory. Three names did not resolve, and
     none is a path: `/api/ruleset` is a route, and `guide.md` and
     `ruleset.json` stand for "each ruleset's".
   - One `grep -E` per symbol finds each where the ticket says:
     - in `internal/rules`: `compilePower`, `parseScopeName`, `Resolve`,
       `Offers`, `SheetAbilityFault`, `SheetSpendFault`, `Spends`,
       `ReferenceFault` and `checkOneNamespace`;
     - in the contract: `UseAbility`, `GiveAbility`, `AbilityGiven`,
       `AddReference`, `ClientCommand`, and `Actor.ability_ids` as field 10;
     - in the gateway and the client: `handleUseAbility`,
       `abilitiesReadBy`, `handleGiveAbility`, `handleTakeAbility`,
       `watchable`, `sheetsFit`, `offered` in `client/src/player.ts` and
       `sheetChanges` in `client/src/session.ts`.
   - In RPTool, `execResolveWeaponDice` and its `"1d4"` fallback are in
     `RuleEngine.ts`, and `basicMeleeAttack.json` composes `WeaponDamage`.
   - `WatchableActor` is in `commands.proto`, not `events.proto`. The ticket
     names no file for it; this plan's brief did.
2. **"Done" is an observation. By command for items 1 to 4, by reading for
   5 to 9.** The ticket names no test by name. Each item says that a test of
   it fails today, and P1 shows why.
   - **Item 1:** an ability file holding `"item"` is refused as `json:
     unknown field "item"`, and `rules.Parse` refuses `@item.x` and
     `@this.x` as `unknown scope`.
   - **Item 2:** `protojson` refuses a `UseAbility` holding `referenceId`
     as an unknown field.
   - **Item 3:** `rules.Offers` answers true for an actor whose
     `ability_ids` names the ability and which holds no reference, and false
     for an actor that holds the ability only as a reference.
   - **Item 4:** `ReferenceFault` refuses a reference whose id names an
     ability, in either of dnd45e's places, as "names entry "rally", which
     the catalogue does not hold".
   - **Items 5 to 8, by reading:**
     - `SheetSpendFault` takes ability ids, and its callers pass
       `ability_ids`.
     - No client code or tool description names an ability's item.
     - Every shipped actor names its abilities in `ability_ids`
       (`adventures/*/actors/*.json`).
     - `actorAddedDump` dumps `ability_ids`.
   - **Item 9** names the gate.
3. **Each rule is breakable. By reading.** Each rule line maps to rows under
   "Requirements", each with what turns it red. Two rules are thin.
   - "Offered once for each reference it fits, and only while the sheet
     holds one" does not say whether the sheet must also hold the ability
     (G3). D7 reads it as both, by the 2026-11-27 ruling.
   - "A removal takes the resource no remaining ability spends" does not say
     what else a removal writes (G6). D10 settles it.
4. **The scope matches the claim. By command, then reading** (P3, P4).
   - The callers of what the ticket changes are where it says.
   - The ticket's list omits files that this work moves (G2). Among them are
     `internal/rules/conformance/conformance.go`, which calls `Resolve`
     twice, `internal/gateway/server.go`, `reference_change.go` and
     `internal/mcp/resource_current.go`.
   - The tests that name the old list or its commands and events are wide
     (P4). D12 orders the work around them.
5. **No recorded decision is contradicted silently. By reading.**
   - Overturned by owner rulings that the ticket names:
     - SPEC-025's `ability_ids` with give and take, by the 2026-11-27
       ruling;
     - SPEC-027's "No ability reads an entry", by the same ruling;
     - `ReferenceFault`'s reading of every reference as a catalogue entry,
       by item 4.
   - Not named by the ticket:
     - **Blueprint principle 5:** "an operation, once offered, is never
       withdrawn"; "every record … opens". Giving and taking are withdrawn
       by the 2026-11-27 ruling; the old events are the subject of OD-2.
       The blueprint asks for the broken principle, its cost and who
       decided (G7).
     - **VTT-1050 against VTT-988:** VTT-1050 says no reference command
       writes a `RulesetNamed`. VTT-988 writes one before a take, because
       what a take removes is the ruleset's choice (SPEC-026, the
       2026-11-24 ruling). Item 5 makes a reference's removal take a
       resource (G6, D10).
     - **5b's D22 against item 3:** 5b's D22 put no references on the
       watchable set. Item 3, read literally for a player's `/api/ruleset`,
       would need the client to re-read at every item's move (G3, D7).
   - The 2026-11-14 ruling against the 2026-11-25 ruling: the ticket names
     the collision and leaves it to the owner (OD-1).
   - ADR-012 §5's `this` is open in the ticket. D5 keeps it for what ADR-012
     and the working draft give it.
6. **The records the work moves are named. By command, then reading.**
   - Every path under "Specifications this moves" resolves, and none is
     new.
   - The search `grep -lE
     'ability_ids|AbilityGiven|give_ability|take_ability|use_ability|UseAbility|Offers|abilitiesReadBy|caster|WatchableActor|sheetChanges'
     docs/specifications/*.md` prints SPEC-007, 012, 013, 016, 018, 022, 024,
     025 and 026, all of them named. SPEC-021 is named, and its reopen
     sentence on ability ids moves.
   - SPEC-015 is named and holds no ability prose. The watchable set's
     ability ids are SPEC-007's prose. SPEC-015 moves under no answer, and
     over-listing is harmless (G15).
   - No unnamed specification moves.

## The gaps this plan inherits

- **G1. Rule 9.** The ticket's MapTool paragraph is right. The rule-9
  section completes it with what MapTool's generic attacks read, and with
  the weapon's range, which MapTool reads and never checks (P7).
- **G2. "What it touches", measured.** Not named, and changed:
  - in the rules: `internal/rules/conformance/conformance.go` (smoke pass,
    goldens, compiled dump) and `internal/rules/testdata/valid`;
  - in the gateway: `server.go` (`handleSheetChange`, `validateForm`) and
    `reference_change.go`;
  - in the tools: `internal/mcp/resource_current.go` (VTT-787's MCP-side
    check);
  - in the client: `client/src/metadata.ts` (`Ability`, `PlaceDef`),
    `client/src/app.ts` (the watchable key), `client/src/view/feed.ts`
    (`STORY`) and `client/src/view/spectator.ts` (`describe`);
  - in the contract: `AddReference` in `commands.proto` (D10);
  - the scenarios `toy-brawl`, `goblin-fight` and `door-watch` and the
    goldens of each of them that has one (P10);
  - tests: `internal/campaign`'s ability reopen tests,
    `internal/adventure/conformance`'s `qa_data_abilities_test.go` and
    `qa_shipped_references_test.go`, and `client/e2e`;
  - `docs/requirements.md` and `tools/comment-ceilings.txt`.

  Named, and unchanged except for one arm: `internal/harness/engine.go`
  (`isBatchCommand`, D10, D11).
- **G3. Item 3 and a player's `/api/ruleset`.** Item 3, read literally,
  would have `/api/ruleset` answer an ability only while its item is there.
  The client would then have to re-read at every item's move. It learns of
  one only for the character it watches, because the watchable set carries
  no references (5b D22). Carrying them would announce a theft, against
  2026-11-25. D7 answers the abilities a player's sheets hold, and the use
  and the panel follow the items.
- **G4. Item 8 and a weapon's range.** Item 1 gives an ability's
  expressions the item, but targeting is no expression: `Targeting{Range,
  MaxTargets int}` is compiled from a literal or an int-kind param and served per ability,
  and the panel filters targets by it (`withinRange`). So the crossbow's
  `range` cannot be read under items 1 and 2, and it stands twice today
  (the crossbow 15, Crossbow Shot 15). OD-3, answered B: D21.
- **G5. Item 1's refusals are narrower than principle 25.** The ticket does
  not refuse an ability whose item's form no entry has, nor an entry of
  that form lacking a key the ability reads. Either would fail at the
  table. D5 refuses both at load.
- **G6. Item 5 needs a carrier, and a removal's batch.** `AddReference`
  carries no resources, and `remove_reference` appends one envelope through
  `ToEvent` alone. D10 adds `AddReference.resources` and makes a removal of
  an ability take its resource, opening with VTT-988's `RulesetNamed`.
- **G7. Principle 5 is not named.** OD-2 asks the owner, and D11 names the
  break that the 2026-11-27 ruling makes.
- **G8. The alpha campaign, established (P2).** In both its world log and
  its character logs, ability ids are carried by `AbilityGiven` (to `lera`
  and `tobbe`) and by `AbilityUsed`. No `ActorAdded` carries `ability_ids`,
  no `AbilityTaken` occurs, and no actor holds a reference.
- **G9. A place for abilities on a declared sheet.** 5b's every-place check
  (VTT-1020) would refuse dnd45e-minimal's place for abilities unless a
  `places` section showed it, which would list each ability twice. D3.
- **G10. The spend rule's order where a sheet enters.** It now reads what
  the references name, so it follows them. D9, with the rows it succeeds.
- **G11. Item 4's "no `ActorAdded` the server writes".** It holds only once
  the field leaves the contract (Task 11). Until then nothing writes the
  field from content, and `add_actor` passes what a caller sends, refusing
  only an empty id in it (VTT-747, until Task 11).
- **G12. Tool schemas require every field by default (P5).** A new
  `UseAbility` or `AddReference` field would be required of every caller
  unless the tool declares a required override. D6, D10.
- **G13. Melee and ranged.** This is content (D14): two weapon forms, since
  the platform offers by form, not by value.
- **G14. Which item a use went through.** The ticket does not ask for it.
  D17 leaves it to step 1 item 7.
- **G15. SPEC-015** is listed and does not move (check 6).

## Measurements this plan stands on

All taken at `bf67d34`, in the scratchpad copy unless said otherwise.

- **P1.** `go test ./internal/rules/probe5c/ -run TestProbe -v`, a probe
  test in the copy:
  - An ability file prefixed with `"item": {...}` is refused, `json: unknown
    field "item"`.
  - `rules.Parse` of `(@item.damage_dice)d(@item.damage_die)` and of the
    same with `@this` is refused, `unknown scope "item"` and `"this"`.
  - `protojson.Unmarshal` of `{"referenceId":"r"}` into `vttv1.UseAbility`
    is refused, `unknown field "referenceId"`.
  - `rules.Offers` answers true for `ability_ids: [longsword-strike]` with no
    references, and false for a sheet holding only the reference
    `{entry_id: longsword-strike, place: wielded}`.
  - `ReferenceFault` of `{entry_id: rally}` in `wielded` and in `carried`
    answers "names entry "rally", which the catalogue does not hold".
  - dnd45e-minimal declares no property `item` or `this`.
  - `git grep -n -E '"(key|id)": *"item"' -- rulesets internal cmd client`
    prints nothing.
- **P2.** `go run ./cmd/probe5c <copy>/log.db`, a program in the copy that
  decodes every `payload` of `events` and `character_events` as a
  `vtt.v1.Envelope`. In both tables:
  - the kinds carrying ability ids are `ability_given` and `ability_used`;
  - no `actor_added` carries `ability_ids`;
  - no reference is held;
  - no envelope carries unknown fields.

  The gives name `lera` (longsword-strike, rally, staggering-blow) and
  `tobbe` (crossbow-shot, hunters-flurry, rally). The uses name
  goblin-scimitar, goblin-shortbow and longsword-strike. The log holds
  payload field 36.
- **P3.** Callers:
  - `git grep -n 'rules\.Offers\|\bOffers(' -- '*.go' ':!*_test.go'`:
    `handleUseAbility`, `abilitiesReadBy` and `orphanedBy`.
  - `git grep -n 'AbilityIds\|GetAbilityIds' -- '*.go' ':!*_test.go'
    ':!contract/gen'`: `sheetsFit`, `adventure.Compile`, `toActorAddedDump`,
    `engine.Apply`, `orphanedBy`, `sheetFault`, `watchable`, the
    projection's `kindMovesList`, `beliefOf` and `statusFrames`, and
    `rules.Offers`.
  - `git grep -nE 'Sheet(Ability|Spend|Reference)Fault\(|\.Spends\(' --
    '*.go' ':!*_test.go'`: `sheetsFit`, `loadActors`, `sheetFault`,
    `validateGiveAbility`, `giveSheetFault` and `orphanedBy`.
  - `git grep -n -E 'AbilityGiven|AbilityTaken|GiveAbility|TakeAbility' --
    '*.go' ':!*_test.go' ':!contract/gen'`: `engine/apply.go`,
    `eventgen/model.go`, the gateway's `ability_change.go`,
    `ability_validate.go`, `authz.go`, `convert.go` and `server.go`,
    `harness/engine.go`, `mcp/resource_current.go`, `perceive/projection.go`
    and `tools/toolgen/main.go`.
  - `rules.Resolve`'s callers outside tests: `handleUseAbility` and
    `conformance.go` twice.
  - `EvalScoped`'s callers outside tests: `resolve.go` alone.
- **P4.** The tests the old list reaches, as counts with their commands:
  - Go tests setting ability ids and using an ability: 16 files.
    `git grep -l -E 'AbilityIds|abilityIds|ability_ids' -- '*_test.go' |
    xargs grep -l -E 'UseAbility|use_ability|useAbility|Resolve\('`
  - Go tests naming give, take, given or taken: 36 files.
    `git grep -l -E 'GiveAbility|TakeAbility|AbilityGiven|AbilityTaken|give_ability|take_ability' -- '*_test.go'`
  - Go tests naming ability ids otherwise: 40 files. The same search,
    `grep -L` of both.
  - Client tests naming `abilityIds`: 66 files, 32 of them writing
    `abilityIds: []`.
    `git grep -l -E 'abilityIds|ability_ids' -- client/test` and
    `git grep -l -E 'abilityIds: *\[ *\]' -- client/test`.
  - Client tests naming the events or the builders: 16 files.
- **P5.** By reading `tools/toolgen/main.go` (`schemaFor`'s `required`): a
  message's every field is required unless its entry declares a
  `requiredOverride`. `cmd/vtt/tools.json` answers `use_ability`'s required
  as `actorId, abilityId, targetIds` and `add_reference`'s as `actorId,
  referenceId, reference` (a `python3` read of the file). Neither entry
  declares an override.
- **P6.** `git ls-files '*abilities/*.json' | wc -l` answers 87 ability
  files, and 14 test files write abilities inline (`git grep -l abilities --
  '*_test.go' | xargs grep -l '"compose"'`).
- **P7.** RPTool at `63862e4`:
  - `basicMeleeAttack.json` and `basicRangedAttack.json` are generic
    attacks that compose the templates `MeleeAttack` and `RangedAttack`.
  - Each template sets `weaponDie`, `weaponProf` and `weaponEnh` from
    `json.get(EquippedWeapon, …)`. `RangedAttack` also sets `attackRange`
    from the weapon's `range`.
  - `grep -rn attackRange rule-framework/src` prints nothing, and the
    library only sets it.
  - `execResolveWeaponDice` multiplies the weapon's die by the power's
    `damageCount`, takes an off-hand weapon through `source: "offhand"`, and
    falls back to `"1d4"`.
- **P8.** The contract's precedents:
  - `git show 59542e1` (2026-08-31) deleted `RetractEvents` and
    `EventsRetracted`, "Field numbers 16 and 17 are left as holes with no
    `reserved`: this is a pre-release removal and the numbers are free to
    reuse".
  - `git show 0b9d6b7` (2026-09-02) deleted the `CreateScene` command,
    "Field 11 is left as a hole with no reserved, matching 59542e1's
    convention". `SceneCreated` stayed, since it is still written.
  - ADR-007's amendment of 2026-08-30 permits a breaking change before the
    first release, provided the change states its reason, and
    `check:breaking` reports and exits 0 while `contract/RELEASED` is
    absent.

  What the precedent allows: deleting a command, its arm and an event
  nothing writes, before a release, with the reason stated in the commit.
  The descriptor-driven completeness tests are satisfied by deletion. It
  does not speak to a field number that a log on disk holds (P2), and D13
  departs from it there.
- **P9.** By reading:
  - `internal/campaign`'s `foldEvents` skips an `engine.ErrUnknownVariant`
    with a warning, for the world log and each character log.
  - The client fold's `apply` ends `default: return`.
  - `Entry.Values` holds an entry's values over those its `extends` gives
    it.
  - `CompiledResolution.RollSrc` records the substituted text, so a recorded
    roll shows `@item.<key>` as it shows `@caster.<key>`.
  - `reservedScopeWords` covers property keys and condition ids.
  - `loadV2` loads the catalogue after compiling the abilities.
- **P10.** `git grep -l -E
  'ability_ids|abilityIds|abilityGiven|abilityTaken|giveAbility|takeAbility|AbilityGiven'
  -- '*.json' ':!cmd/vtt/tools.json'` lists:
  - both adventures' actors and their `goldens/compiled-batch.json`;
  - `contract/testdata`'s ability, give, take and watchable fixtures;
  - the scenarios `door-watch`, `goblin-fight` and `toy-brawl` (toy-brawl
    gives and takes);
  - the goldens of `adventure-night`, `door-watch` and `toy-brawl`.

  Both rulesets' `guide.md` name `abilityIds`.
- **P11.** The register: `grep -E '^\| VTT-' docs/requirements.md | grep
  -v '| WITHDRAWN' | grep -E -i
  'ability_ids|ability ids|abilityIds|give_ability|take_ability|AbilityGiven|AbilityTaken|abilityGiven|abilityTaken|sheet names|names the ability|sheet does not name|spend rule|WatchableChanged|watchable set|Offers|SheetSpendFault|SheetAbilityFault'`.
  - A reading of the result kept the watchable-set rows that name no
    ability ids (VTT-231 to VTT-940 of that list, viewpoint and roster
    rules).
  - It added the rows that SPEC-028's and SPEC-024's sections hold
    (VTT-626, VTT-1015 to VTT-1075) and VTT-691, VTT-694, VTT-778, VTT-786
    and VTT-846, found by reading.
  - "Rows a task withdraws or succeeds" lists the outcome.

## Constraints that bind every task

- **CLAUDE.md rules:**
  - **2.** No gate moves. A test whose assertion changes does so because a
    decision here changed the rule, and the task names that decision.
  - **3.**
    - What T2 and T9 add to the `.proto` files adds and renames nothing.
    - What T5 and T11 delete is exactly what the 2026-11-27 ruling and OD-2
      remove, with the reason in the commit, as P8's precedent does.
    - Generated code is regenerated by `task generate:contract` and
      committed with the change.
    - `check:breaking` only reports.
  - **4.** Both folds stay one each. The server's events fold in
    `engine.Apply` and nowhere else.
  - **5.** No game word goes into Go under `internal/` or `cmd/`, tests
    included. SPEC-027's search `git grep -n -i -E 'weapon|armou?r' --
    internal cmd ':!*_test.go'` keeps printing nothing.
  - **8 and 10.** Cite names, never line numbers. A new comment is a warning
    or a pointer.
  - **9.** See "Rule 9" below.
- **Principles:**
  - 5, broken only where D11 and OD-2 name it;
  - 11, both folds derive one present;
  - 23, 25, 26, 27 and 28 (D14's version);
  - 34, every description true;
  - 35, a player reads what their character holds.
- **The order of refusals.** Every refusal a ruleset or a sheet meets today
  keeps its message and its place, except where D9 moves the spend rule and
  names the rows. What this work adds comes after what is there (D1, D2,
  D5, D6), except D4's refusals and D21's `ItemFault` in `Resolve`, which
  come first and reach only an ability that names an item, which no ruleset
  can hold today (the strict decoder refuses `item`, P1), so no refusal a
  ruleset or a sheet meets today moves.
- **The mechanical gates,** as
  `docs/superpowers/plans/2026-11-25-a-sheet-refers-to-the-catalogue.md`
  lists them under its constraints:
  - mutation `PACKAGES`;
  - `cmd/vtt/webdist` rebuilt with each client change;
  - `env -u CLAUDECODE` for `bun test`;
  - `tools/ts_mutation_inputs_test.py` before a commit that adds a client
    test;
  - `tools/check-new-prose` and `python3 tools/check-comments.py` before
    each commit;
  - stage and commit in separate calls;
  - a new test after a closing brace.
- **No new gate** (apparatus work is paused, 2026-08-27).

## Rule 9: how MapTool does this

Read at RPTool `63862e4` (P7). MapTool's core has no item (5b's P15).

- **The owner's rule framework** keeps the weapon a character holds in the
  token property `EquippedWeapon`, a JSON copy of its numbers.
  - Its attacks are generic, such as Basic Melee Attack and Basic Ranged
    Attack. The template each composes reads the weapon's die, proficiency
    and enhancement, and the power's `damageCount` multiplies the die
    (ADR-012 §7's "2[W]").
  - A ranged attack reads the weapon's `range` into a variable that nothing
    checks a target against.
  - Nothing tells a sword from a bow.
  - An off-hand weapon is a second property of fixed name.
  - A weapon with no die rolls `1d4`.
- **Borrowed:** an ability reads the numbers of the item it is used with,
  its bonus and its dice. The damage is written in the ability as a dice
  form over those numbers.
- **Not borrowed:**
  - The copy on the token (principle 27): a use names a reference, and the
    resolution reads that reference's entry.
  - The property's fixed name (principle 23): the ability names a place and
    a form the ruleset declares. One place may hold several items, so a
    second weapon needs no second name.
  - The fallback die (2026-11-08): an entry lacking a key an ability reads
    refuses the ruleset (D5).
  - The unchecked range: under OD-3 B a reach comes from the item (D21)
    and is checked at every use, which MapTool's framework does not do.
  - One equipped weapon: each fitting reference is offered (D7).

## Decisions

1. **D1. A place may hold abilities.**
   - The shape:
     - A place gains `"abilities": true` (`Place.Abilities`). Such a place
       names no form, and a place holds abilities or entries of its forms,
       never both.
     - `loadPlaces` refuses, naming `places[<i>].forms`, a place that holds
       abilities and names a form.
     - Today's "must name a form" stays for a place that holds none.
     - `copies` and `states` apply as to any place.
   - **Forced by** item 4 and P6. The other way, an ability with a form of
     its own, would give each ability file a form, every fixture and inline
     test ability included, for nothing that reads the form.
   - **Preference:** the word `abilities`.
2. **D2. A reference to an ability.**
   - A reference in a place that holds abilities names an ability by its id
     in `entry_id` (SPEC-027's one namespace; rule 3 keeps the field's
     name, and its doc says so).
   - `ReferenceFault` reads the place first only to choose the reading:
     - in a place that holds abilities, it refuses an id that names no
       ability of the ruleset, naming the reference and the id, then
       checks the state as for any place;
     - in any other place, or an undeclared one, it reads the reference as
       today, in today's order and words, so an ability's id there is
       refused as an entry the catalogue does not hold.
   - The copies rule is unchanged.
   - `Ruleset.AbilitiesOf(refs) []string` answers the ability ids that
     references in places holding abilities name, in byte order, each once.
   - **Forced by** item 4 and the order constraint.
3. **D3. The sheet shows abilities by their usage.**
   - A `places` section naming a place that holds abilities is refused,
     naming the file and the field.
   - The every-place check (VTT-1020) skips such a place.
   - With no sheet declared, the panel draws no place section for it.
   - **Forced by** G9 and VTT-828: every ability's usage is already shown.
4. **D4. An ability's item.**
   - An ability file may declare `"item": {"place": "<key>", "form":
     "<key>"}` (`CompiledPower.Item`, an `AbilityItem` of place and form).
   - `compilePower` refuses first, before any binding is read, so that
     D5's and D21's checks have the item's form, naming the file and
     `item.place` or `item.form`, in this order:
     - a place absent or empty, undeclared, or holding abilities;
     - a form absent or empty, or one that place does not hold.
   - The ability draws from one place.
   - **Forced by** item 1 and the least machinery: the owner's example, a
     stowed sword, is met by one place, and several are an addition later.
5. **D5. The item in an expression is `@item.<key>`.**
   - A third scope, `item`, is valid where a two-actor reference is (a
     composed atom's `roll`, `vs` and `delta_expr`), and, under D21, as the
     whole binding of the parameter targeting's `range` names.
   - Refused at load, naming the file and the field:
     - in an ability that names no item;
     - as `#item` (a form lists number properties only, VTT-995);
     - for a key that the item's form does not lists.
   - A single-actor position already refuses any scoped reference
     (VTT-630).
   - `item` joins `reservedScopeWords`, so a property key or a condition id
     `item` is refused. P1 shows that none is shipped.
   - After the catalogue loads, the ruleset is refused, naming the
     ability's file, `item.form` or the field, and the entry, when no entry
     has the item's form, or when an entry of that form holds no value
     (after what it extends) for a key the ability reads. This is G5,
     principle 25.
   - **Forced by** G5 and by ADR-012 §5 with the draft's §4.1 and §9: both
     keep `this` for the copy an action is reached through and the instance
     that grants it, which in 5c's model is the ability's own reference, not
     its item.
   - **Preference:** the word `item`.
6. **D6. A use names its reference.**
   - `UseAbility.reference_id = 4` is additive.
   - `Ruleset.ItemFault(a, cmd)` answers, in order:
     - an ability naming an item and no `reference_id`;
     - a reference the sheet does not hold;
     - a reference in another place;
     - an entry of another form;
     - an ability naming none and a `reference_id`.
   - `Resolve` asks `ItemFault` and evaluates `@item` against the
     reference's entry's `Values`, so conformance and goldens meet the same
     refusals.
   - `Ruleset.UseFault(a, cmd)` answers first that the sheet holds the
     ability by no reference in a place that holds abilities (VTT-690's
     words kept), then `ItemFault`.
   - `handleUseAbility` calls `UseFault` where it calls `rules.Offers`
     today, and `rules.Offers` is deleted.
   - `EvalScoped` takes the item's values; its tests' calls change.
   - `use_ability`'s tool entry gains a required override without
     `referenceId` (P5) and a field doc.
   - **Forced by** item 2 and P5.
7. **D7. What is offered, and what a player reads.**
   - Offered:
     - an ability naming no item, once, while the sheet holds it;
     - one naming an item, once for each reference the sheet holds in its
       place to an entry of its form, while the sheet holds the ability.
   - `/api/ruleset` answers a player each ability a sheet they control
     holds by reference, whether its item is there or not.
   - It answers each ability's `item` (`{place, form}`, absent when none)
     and each place's `abilities`, to every role it answers them, and a
     place that holds abilities with `forms` as `[]`, never null
     (SPEC-012).
   - **Forced by** G3, the 2026-11-25 ruling and 5b's D22.
8. **D8. The watchable set carries held abilities.**
   - `WatchableActor.ability_ids` stays in the contract unchanged.
   - For a party member the participant controls, it carries
     `AbilitiesOf` of its references, and none with no ruleset served.
   - **Forced by:**
     - VTT-732, a window re-reads `/api/ruleset` when another of its
       characters gains an ability;
     - the 2026-11-25 ruling: an item's move changes nothing in the set.
   - VTT-1031 is succeeded.
9. **D9. The spend rule reads references, after them.**
   - Where a sheet enters, the order is:
     - keys;
     - an empty reference id;
     - references fit, the copies rule included;
     - then `SheetSpendFault` over the abilities the references name.
   - `SheetSpendFault` answers with field `references`, naming the first
     reference to a limited ability whose resource the sheet lacks, then
     the first resource some ability spends and none the sheet holds does.
   - **Forced by:** the rule reads what the references name, so a
     reference naming no ability must be refused as itself first, or a
     mistyped id reads as a spend fault.
   - Succeeds VTT-775 to VTT-777, VTT-1039, VTT-1040, VTT-1043, VTT-1070
     and VTT-1072.
10. **D10. Adding and removing an ability carries its resource.**
    - **Addition.** `AddReference.resources = 4` is additive,
      `map<string, Resource>`, and `add_reference`'s tool entry gains a
      required override without it (P5). It is read as `give_ability`'s
      was:
      - with no ruleset served, any key is refused;
      - with one served, a key the referenced ability does not spend is
        refused, which means any key for an entry or for an ability that
        spends nothing;
      - so is a resource the sheet holds;
      - so is a limited ability whose resource the sheet lacks and the
        addition does not carry.
      - It appends the `ReferenceAdded` and one `ResourceAdded` per carried
        resource, as one batch, with no `RulesetNamed` (VTT-990's rule).
    - **Removal.** A `remove_reference` of a reference to an ability, with
      a ruleset served, appends, as one batch:
      - any `RulesetNamed` that VTT-988's rule puts first;
      - the `ReferenceRemoved`;
      - a `ResourceRemoved` of the resource it spends when no ability the
        sheet still holds spends it (VTT-991's rule).
    - A `change_reference` cannot add or remove an ability, since D2 keeps
      one in a place that holds abilities.
    - The plumbing:
      - `handleSheetChange` dispatches `remove_reference`;
      - `isBatchCommand` gains `add_reference` and `remove_reference`;
      - `resource_current.go`'s give arm reads `vtt.v1.AddReference`.
    - **Forced by** item 5, the 2026-11-15 ruling and SPEC-026's reason
      for VTT-988.
11. **D11. Give and take leave.**
    - What goes:
      - `GiveAbility`, `TakeAbility` and `ClientCommand`'s fields 37 and
        38;
      - their handlers and `validateGiveAbility`, their cells and
        `ToEvent` arms;
      - the tool entries and the MCP give arm;
      - the harness's arms;
      - the client's builders and the console's give and take;
      - toy-brawl's steps.
    - Principle 5's "an operation, once offered, is never withdrawn" is
      broken by the owner's ruling of 2026-11-27 (2). The cost: an agent or
      a client sending them is refused as an unknown command.
    - **Forced by** that ruling.
12. **D12. The order.**
    - Give and take leave before the switch (Task 5). After them nothing
      changes `ability_ids`, and their tests, which give and then use,
      would otherwise turn red at the switch. This is delete first,
      2026-09-04.
    - The switch is cut by readers:
      - play and read first (Task 6), with content and fixtures gaining
        references to their abilities beside `ability_ids` for that one
        commit;
      - then where a sheet enters (Task 7), which drops `ability_ids` from
        every file.
    - The field and its events leave last (Task 11). The generated types
      tie the field to both folds, the projection, `eventgen` and the
      client, and the commit gate runs tier-1 tests and `client:typecheck`
      at every commit. So the field leaves in one commit with every reader
      (P3, P4).
13. **D13. Numbers are reserved.** Under OD-2 A, `Actor` 10, `Envelope` 36
    and 37 and `ClientCommand` 37 and 38 are `reserved` by number, with no
    name. **Forced by** P2: a log on this machine holds payload field 36,
    and a later message there would read it as itself. This departs from
    P8's convention for that reason.
14. **D14. The content. Preference,** under the 2026-11-24 ruling.
    - **dnd45e-minimal:**
      - Places and forms:
        - a place `powers` (abilities, once);
        - forms `melee_weapon` and `ranged_weapon` in place of `weapon`
          (G13: one form would offer Longsword Strike for the crossbow);
        - `wielded` and `carried` list both forms, and the entries take
          theirs.
      - Abilities:
        - Longsword Strike, Staggering Blow and Goblin Scimitar draw
          `melee_weapon` from `wielded`;
        - Crossbow Shot, Goblin Shortbow and Hunter's Flurry draw
          `ranged_weapon` from `wielded`;
        - Rally draws none.
      - Reading the item:
        - `weapon-attack-roll`'s `prof` becomes an `expr` param, bound to
          `@item.proficiency`;
        - damage binds `(@item.damage_dice)d(@item.damage_die)` plus what
          each power adds.
      - Under OD-3 B (D21), `ranged_weapon` keeps `range` and
        `melee_weapon` gains `reach`, each entry holding its own. Every
        power that names an item binds its delivery's reach to the item's
        (`@item.reach` or `@item.range`); Rally keeps its own.
      - The property descriptions that say no power reads them are
        rewritten (5b's "Prose 5c must rewrite").
      - `version` becomes `"2"` (principle 28): Staggering Blow now rolls
        its weapon's die.
    - **goblin-ambush:**
      - each actor holds its abilities by reference in `powers`, each
        reference's id its ability's id;
      - the fighter wields the longsword and the crossbow;
      - the archer wields the shortbow and the scimitar.
    - **tavern-brawl:** a place `moves` (abilities) and nothing else; its
      `version` stays (no outcome changes). cellar-rats holds its abilities
      by reference.
    - **guide.md:** both rulesets' guides say how.
15. **D15. The panel.**
    - An ability naming an item is drawn once per fitting reference,
      labelled "<ability> — <entry>" (by names the window holds, else
      ids), in the window's list order and then by reference id.
    - A press of the button arms the ability and the reference; a press of
      a target button sends the use with `reference_id` (VTT-441's path,
      succeeded by VTT-1123). A board click with an ability armed still
      sends nothing.
    - **Preference:** the label.
16. **D16. The console.** 5b's Catalogue group offers, for a place that
    holds abilities, the window's abilities in place of its entries. It
    shows a current and a max field exactly when the chosen ability spends
    a resource the sheet lacks (VTT-788's shape), and asks before a
    removal.
17. **D17. `AbilityUsed` is unchanged.** Recording which item a use went
    through is step 1 item 7's (principle 29); it can be added later.
18. **D18. Conformance.**
    - `goldenActor` gains `references` and `goldenFile` gains
      `reference_id`.
    - The smoke pass gives the caster a reference in an item ability's
      place to each catalogue entry of its form, in byte order, and
      resolves through each. A shipped entry whose values a use cannot
      evaluate, such as a die of 0, fails conformance, naming the ability
      and the entry.
    - The compiled dump names an ability's `item`.
19. **D19. Unchanged:**
    - targeting's maximum targets, which stays the power's own;
    - `internal/harness` but `isBatchCommand`;
    - every `RulesetNamed` writer but D10's removal;
    - `WatchableActor`'s field;
    - no absence gate for the deleted commands (apparatus paused; the
      descriptor-driven tests pass by deletion, as for `create_scene`).
20. **D20. The records.**
    - No new specification.
    - SPEC-028 gains places that hold abilities, references to them, an
      ability's item, a use through a reference and D10's batches.
    - SPEC-025 loses `ability_ids`, give and take, and its spend rule reads
      references.
    - SPEC-024 gains the `item` scope and the reserved word.
    - SPEC-027 loses "No ability reads an entry" and the numbers standing
      twice.
    - SPEC-007, 012, 013, 016, 018, 021, 022 and 026 move for their parts.
21. **D21. A reach may come from the item (OD-3 B).**
    - In an ability that names an item, the int-kind parameter that its
      targeting contribution's `range` names, and that no other field reads,
      may be bound to `"@item.<key>"` in place of a number. `bindAtom` defers
      that binding to `compileTargeting`, which keeps it as
      `Targeting.RangeFrom`, the item's key, with no `Range`.
    - `/api/ruleset` answers such an ability `rangeFrom` and no `range`
      (VTT-1100); the compiled dump's `targetingDump` gains `RangeFrom`; the
      panel's target list and its "Targets (range …)" heading read the armed
      reference's entry's value (VTT-1125).
    - `Resolve` asks `ItemFault` right after it finds the caster, before the
      targets, the resource and the range, since a reach taken from the item
      needs a valid reference.
    - Refused at load, naming the file and the field: such a binding in an
      ability that names no item; a key the item's form does not list; a
      binding of `@item` to any other int-kind param. D5's per-entry check
      also refuses an entry of the item's form whose value for the key is
      absent after what it extends, or negative, naming the entry.
    - `Resolve` checks each target's distance against the value the use's
      reference's entry holds, after what it extends.
    - **Forced by** the owner's answer to OD-3 and principle 27: the reach
      stands only in the entry. Maximum targets stays the power's (a
      volley's two targets are the power's, not the bow's).

## Open decisions for the owner

- **OD-1. Is a player told when the DM gives a character an ability, or
  takes one away? Recommended: A. Answered A (2026-11-27).**
  - Today the player is told at once, even about a character they are not
    looking through (the owner, 2026-11-14).
  - After this change the DM does it by adding or removing the ability on
    the sheet, the way an item is added or removed, and no player is told
    about items (2026-11-25).
  - Either way, a player is not told when an ability stops working because
    its item was taken or put away: that would tell them about the item.
  - **A: told, as today.** The window's message stays, fed by the same
    watchable set (D8). The tools say so.
    - Cost: rewording the rows and the tool descriptions; no new code.
  - **B: not told; the sheet shows it.**
    - Cost: the window's message and its tests go. At the alpha table, a
      change to the other character goes unnoticed until the switch.
- **OD-2. Should a campaign played before this change keep its characters'
  abilities? Recommended: A. Answered A (2026-11-27).**
  - **Ruled 2026-11-28:** the platform is not in production, has no users,
    and keeps no backward compatibility before release. How a log written
    before this change opens is therefore no rule, and VTT-1142 is
    withdrawn.
  - The alpha campaign gave its two characters their abilities the old way
    (P2).
  - **A: no. The DM adds them again as references.**
    - The old list and its two events leave the contract, as retraction
      and `create_scene` did (P8).
    - Their numbers are reserved (D13).
    - This breaks principle 5 by the owner's decision: what those events
      said is lost.
    - Cost: Lera and Tobbe start with no abilities until the DM adds them.
  - **B: yes. The platform reads the old list as well as references.**
    - Cost:
      - two lists are read wherever a sheet enters, in play, in both folds
        and in the projection, for ever;
      - an ability on the old list can never be used with an item;
      - against "delete the old solution first" (2026-09-04) and the
        ticket's rule that no other list names abilities.
- **OD-3. Does a bow's reach come from the bow? Recommended: A. Answered
  B (2026-11-27): "som med alla utrusting, så ska utrustingen hålla sina
  värden, om värdet sedan hämtas från regelverket -longsword på bladet,
  pekar på regelverket, där all utrusting har sina värden, eller hur har vi
  tänkt?" Read as B and told to him so; D21.**
  - **A: not now.** Each ranged power keeps its own reach, and the weapons
    stop carrying a number nothing reads. A power reads its weapon's reach
    when step 2 rebuilds targeting.
    - Cost: a shortbow shot through Crossbow Shot reaches as far as a
      crossbow. The catalogue loses `range`.
  - **B: yes.** A power may take its reach from its item.
    - Cost: targeting gets a second source in the format and the resolver,
      the read surface serves the key per ability, and the panel's target list
      reads the item's value.

## Requirements

These are proposed, not allocated. Task 0 runs the `requirements` sort under
the answers given. Each row reads `**OPEN — no test yet**` until its task
cites its tests, and every test uses invented keys (For Phase 4a).

| R | Item | Rule (in short) | Red under |
|---|---|---|---|
| R1 | 4 | `rules.Load` keeps a place's `abilities`. It refuses a place holding abilities that names a form, and a place holding none that names no form, the latter in today's words (succeeds VTT-1017) | loads, or refused when legal |
| R2 | 4, D3 | `rules.Load` refuses a section's `places` naming a place that holds abilities. A declared sheet need not show such a place (succeeds VTT-1020) | loads, or refused |
| R3 | 4 | `ReferenceFault` reads a reference in a place holding abilities as naming an ability and refuses an id naming none. Any other place reads as today (succeeds VTT-1037) | an ability accepted outside such a place, or an entry inside |
| R4 | 4, 5 | `AbilitiesOf` answers the abilities that references in such places name, in byte order, each once | an entry answered, or an ability missed or repeated |
| R5 | D1 | The ruleset schema describes `abilities` and that such a place names no form | undescribed |
| R6 | 1 | `rules.Load` keeps an ability's item place and form, and none when it names none | lost |
| R7 | 1 | It refuses an ability's `item.place` absent, empty, undeclared or holding abilities, and an `item.form` absent, empty or one that place does not hold, naming the file and the field | loads |
| R8 | 1, D5 | It refuses `@item` in an ability naming no item, `#item`, and an `@item` key its form does not list, and accepts `@item.<key>` in roll, vs and delta_expr | loads, or refused when legal |
| R9 | D5 | It refuses a property key or condition id `item` (succeeds VTT-626) | loads |
| R10 | D5 | It refuses an item ability whose form no entry has, or an entry of whose form lacks a key it reads after what it extends, naming the file, the field and the entry | loads |
| R11 | 2 | `Resolve` reads `@item` from the use's reference's entry after what it extends, so one ability rolls each entry's die | one entry's die for both, or extends ignored |
| R12 | 2 | `Resolve` refuses, appending nothing, each `ItemFault` in D6's order | resolves |
| R13 | 2 | `UseFault` answers "not held by reference" before `ItemFault` | nil past a fault, or out of order |
| R14 | 2 | The contract round-trips `reference_id`. `use_ability` does not require it, and documents it | lost, or required |
| R15 | 8, D18 | Conformance goldens carry references and a use's reference. The smoke pass resolves each item ability through each entry of its form and fails an unevaluable entry. The compiled golden names the item | skipped, or passes |
| R16 | 7, D7 | `/api/ruleset` answers an ability's `item` (none when absent) and a place's `abilities` | missing |
| R17 | 7 | `get_ruleset`'s description says what an ability's item is and that a place may hold abilities | sentence gone |
| R18 | D11 | The contract holds no `GiveAbility` or `TakeAbility` and reserves their numbers; no tool, builder or console control sends them | present, or a number reused |
| R19 | 3 | With a ruleset served, a held actor's use is refused for every role at the first `UseFault`, naming the actor and the ability, and appends nothing (succeeds VTT-690) | appended |
| R20 | 3 | A use through each fitting reference resolves. After the reference is removed, or moved where the ability does not draw, the use is refused | resolves after |
| R21 | D7 | `/api/ruleset` answers a player each ability their sheets hold by reference, item or not, and no other (succeeds VTT-691) | missing, or extra |
| R22 | D8 | The watchable set carries each controlled party member's held abilities in byte order, none with no ruleset. It is re-sent when a reference to an ability changes and not when one to an entry does (succeeds VTT-731, VTT-1031) | missing, or sent at an item's move |
| R23 | 7 | `use_ability`'s description says which reference a use names and what is refused; `get_ruleset`'s says a player reads what their sheets hold (succeeds VTT-701, VTT-694) | sentence gone |
| R24 | 4, 5, D9 | `add_actor`, with a ruleset served, refuses in D9's order, naming the actor, the field and the key (succeeds VTT-775, VTT-1039, VTT-1040, VTT-1070) | appended, or out of order |
| R25 | 4, 5 | `adventure.Load` refuses the same, naming the file. A file holding `ability_ids` is refused as an unknown field, and `Compile` carries the references (succeeds VTT-776, VTT-1043, VTT-1072) | loads |
| R26 | 5 | `vtt serve` with a ruleset refuses a campaign failing R24's spend rule (succeeds VTT-777; VTT-688 is succeeded by 5b's VTT-1044 with VTT-1080) | served |
| R27 | 7 | `add_actor`'s schema says a sheet holds an ability as a reference in a place that holds abilities, and what that refuses (succeeds VTT-700, VTT-729 and VTT-786; VTT-749 is withdrawn with the field, Task 11) | sentence gone |
| R28 | 8 | Each adventure's compiled golden names its actors' abilities among their references | absent |
| R29 | 6 | The panel draws D7's offers, in D15's order and labels (succeeds VTT-695, VTT-843, VTT-846) | missing, extra or misordered |
| R30 | 6 | A target button's press sends the use with the armed reference, and none for an ability naming no item (succeeds VTT-441) | wrong or missing id |
| R31 | D3 | With no sheet declared, the default page draws no section for a place that holds abilities (succeeds VTT-1056) | drawn |
| R32 | 5 | `add_reference` of a limited ability lacking its resource, carrying it, appends `ReferenceAdded` then `ResourceAdded` at the carried value, 0 included, with no `RulesetNamed`. One carrying none is refused (succeeds VTT-760, VTT-761, VTT-1046) | appended without the resource, or not appended |
| R33 | 5 | D10's refusals of `resources` (succeeds VTT-762, VTT-763, VTT-765, VTT-801) | appended |
| R34 | 5 | `remove_reference` of an ability appends D10's batch and keeps a shared resource (succeeds VTT-988, VTT-991, VTT-1048, VTT-1050, VTT-989, VTT-799, VTT-992) | a resource kept, or a shared one taken |
| R35 | 7 | `add_reference`'s and `remove_reference`'s descriptions say how an ability is added and removed. `resources` is not required, and the MCP tool refuses a null or absent current (succeeds VTT-785, VTT-787, VTT-1051, VTT-735) | sentence gone, or required |
| R36 | 6 | The console adds an ability with D16's fields and removes one, asking first (succeeds VTT-730, VTT-788; and, ruled at Task 5, VTT-789 and VTT-805 to VTT-808 by VTT-1157 to VTT-1161) | sent without the fields, or unasked |
| R37 | OD-2 A | The contract holds no `Actor.ability_ids`, `AbilityGiven` or `AbilityTaken` and reserves their numbers; VTT-783, VTT-784, VTT-1029 and VTT-1067 succeeded without their ability ids | a number reused |
| R38 | 8 | Every dnd45e ability that attacks with a weapon names its item and reads its bonus and dice from it | a number bound |
| R39 | 7 | Each guide says how a sheet holds an ability and, in dnd45e-minimal, how a use names its weapon | sentence gone |
| R40 | OD-1 A | Refused at the sort (VTT-733 holds). The window's message is shown when a controlled party member's held abilities change, and not when only its items do (succeeds VTT-733) | no message, or one at an item's move |
| R41 | OD-3 B, D21 | `rules.Load` keeps a targeting reach bound to `@item.<key>` in an ability naming an item, and refuses one in an ability naming none, a key its form does not list, `@item` bound to another int-kind param, and an entry of the form whose value for it is absent or negative, naming the file, the field and the entry | loads, or refused when legal |
| R42 | OD-3 B, D21 | `Resolve` refuses a target beyond the reach the use's reference's entry holds, after what it extends, and resolves one within it | the ability's own number used, or extends ignored |
| R43 | OD-3 B, D21 | `/api/ruleset` answers an ability's `rangeFrom` and no `range` when its range is its item's, and the panel's target list reads the armed reference's entry's value for it (succeeds VTT-439) | missing, or the wrong reach drawn |

**The sort at Task 0** (the `requirements` skill), over R1 to R43. Split
into one row per observation where a label held several: R1, R2, R8, R9,
R10, R14, R15, R16, R22, R23, R24, R25, R27, R29, R32 to R37, R41 and R43. Each row
that succeeds an existing one keeps that row's words where its rule did not
move. Refused, one line each:
- R4 (`AbilitiesOf`): how, not what; its effects are the offers, the
  player's read and the watchable set (R19 to R22).
- R6 (`rules.Load` keeps an ability's item): how; observed where a use reads
  the item (R11) and where the read surface answers it (R16).
- R13 (`UseFault`'s order): merged into R19's row, "before any refusal of
  its item".
- R15's compiled dump naming the item: not a rule; the compiled golden is
  its own pin.
- R18's "no tool, builder or console control sends them": nothing is left
  to observe once the messages are gone (R18's row).
- R25's file holding `ability_ids` refused, and `Compile` carrying the
  references: held by the decoder's unknown-field refusal and by 5b's rows.
- R28 (each compiled golden names its actors' abilities among their
  references): held by the adventure conformance suite's golden comparison.
- R40 (the window's message at a change of held abilities): VTT-733 stays
  true as worded under D8, since the set carries held abilities, and the
  half "not when only its items do" is R22's VTT-1107.

**Rows a task withdraws or succeeds** (P11), each in the task where it goes
false. Each is withdrawn in the words of VTT-625's withdrawal ("Narrower
than its tests …" or "False as worded …", "Succeeded by").

- **Task 1:** VTT-1017, VTT-1020 and VTT-1037.
- **Task 2:** VTT-626.
- **Task 5:**
  - withdrawn: VTT-716, VTT-718, VTT-764, VTT-766, VTT-768, VTT-800 and
    VTT-990;
  - withdrawn, each pointing at the successor named in the table:
    VTT-735, VTT-799, VTT-801, VTT-989, VTT-992, VTT-760 to VTT-763,
    VTT-765, VTT-785, VTT-787, VTT-788, VTT-730,
    VTT-988 and VTT-991;
  - ruled at Task 5, beyond the list above: VTT-729 (add_actor's abilityIds
    sentence named give and take), succeeded by VTT-1145; and VTT-789,
    VTT-805, VTT-806, VTT-807 and VTT-808 (the console give's value fields,
    which this list had missed), succeeded by VTT-1157 to VTT-1161, which
    Task 10 holds.
- **Task 6:** VTT-690, VTT-691, VTT-694, VTT-701, VTT-731 and VTT-1031;
  VTT-804 is succeeded by VTT-1110.
- **Task 7:** VTT-684, VTT-688, VTT-700, VTT-748, VTT-750,
  VTT-751, VTT-775 to VTT-777, VTT-786, VTT-1039, VTT-1040, VTT-1043,
  VTT-1070 and VTT-1072.
- **Task 8:**
  - VTT-695, VTT-843, VTT-846 and VTT-1056;
  - VTT-439 and VTT-441, succeeded by VTT-1125 and VTT-1123;
  - VTT-733 stays as worded (the sort refused R40).
- **Task 9:** VTT-1046, VTT-1048, VTT-1050 and VTT-1051.
- **Task 11:**
  - VTT-683, VTT-698, VTT-704, VTT-705, VTT-715, VTT-717, VTT-720 to
    VTT-722, VTT-724, VTT-727, VTT-737, VTT-738, VTT-741 to VTT-744,
    VTT-689, VTT-746, VTT-747, VTT-749 and VTT-813;
  - VTT-783, VTT-784, VTT-1029 and VTT-1067, each succeeded by the row the
    Ids bullet names, which keeps what the old row held beyond ability
    ids;
  - ruled at Task 11: VTT-778, succeeded by VTT-1163, and VTT-1068 (its
    ability frames), succeeded by VTT-1164;
  - VTT-1142, withdrawn by the owner's ruling of 2026-11-28.

**Kept as worded:** VTT-732, VTT-733, VTT-734, VTT-752 and VTT-758 (OD-1 A),
VTT-828, VTT-1021, VTT-1059 and VTT-1066.

## The existing tests and data that change

These are found by search. Each task reruns its packages first and names
what turned red.

- **Task 1:**
  - `schema_test.go`'s tables;
  - `testdata/valid/ruleset.json`, which gains a place holding abilities;
  - `git grep -n 'must name a form\|no section shows place' --
    '*_test.go'`: the messages are unchanged.
- **Task 2:**
  - `git grep -l 'EvalScoped(' -- '*_test.go'` (`expr_test.go`,
    `compile_test.go`);
  - the `reservedScopeWords` cases, `TestCompileHygienicSplice`;
  - `contract/roundtrip_test.go` and a fixture;
  - `tools/toolgen`'s goldens and `cmd/vtt/tools.json`.
- **Task 3:** `internal/rules/conformance`'s tests.
- **Task 4:** `qa_ruleset_route_test.go`'s field lists and
  `internal/mcp/ruleset_tool_test.go`.
- **Task 5:**
  - `git grep -l -E
    'GiveAbility|TakeAbility|give_ability|take_ability|giveAbility|takeAbility'
    -- '*_test.go' client/test contract scenarios`;
  - `contract/testdata/give_ability*` and `take_ability_command.json`;
  - toy-brawl and its golden, re-recorded.
- **Task 6:**
  - P4's first search, the Go tests that use an ability their actor names;
  - both adventures' actors and the scenarios (P10), whose goldens are
    re-recorded;
  - `TestQASRTheContentIsD21sAsWritten`'s digest, unless the owner cut it
    at 5b's report;
  - `TestQADataGuideStatblocksNameAbilities` (VTT-1059).
- **Task 7:**
  - `git grep -l -E 'SheetAbilityFault|SheetSpendFault|AbilityIDs|ability_ids'
    -- internal/adventure internal/gateway cmd/vtt`;
  - `TestQADataScenarioGoldensCarryAbilityIDs`;
  - both `compiled-batch.json` files and the scenario goldens.
- **Task 8:** `git grep -l -E
  'offered|sheetNames|selectedAbilityId|sheetChanges' -- client/test`.
- **Task 9:** 5b's reference command tests (`git grep -l -E
  'AddReference|RemoveReference' -- internal/gateway cmd/vtt`).
- **Task 10:** `client/test/dm-references.test.ts` and
  `qa-reference-console.test.ts`.
- **Task 11:**
  - `git grep -l -E 'AbilityIds|ability_ids|AbilityGiven|AbilityTaken' --
    '*_test.go'`;
  - `git grep -l -E 'abilityIds|abilityGiven|abilityTaken' -- client/test
    contract`;
  - `contract/testdata`'s ability fixtures;
  - `internal/campaign/ability_reopen_test.go` and
    `qa_ability_reopen_test.go`;
  - `internal/eventgen/model_test.go`.
- **Task 12:**
  - `rulesets/dnd45e-minimal/goldens/*.json` and `goldens/compiled/*.json`;
  - adventure and scenario goldens;
  - `client/e2e/table.spec.ts` and `conditions.spec.ts`.

## Tasks

### Task 0: sign-off, the records, the ids

- **Do:**
  - The owner answers OD-1 to OD-3 and approves the rest.
  - Run the `requirements` sort over R1 to R43.
  - Allocate ids with
    `~/.claude/plugins/cache/patrik-process/dev-cycle/0.4.0/bin/requirement-id`.
  - Write the rows.
  - Commit the ticket, this plan and `docs/requirements.md`.
- **True when:** `git status` is clean and the requirements chain passes.

### Task 1: places that hold abilities, and references to them (R1 to R5; D1 to D3; items 4, 5)

- **Files:**
  - `internal/rules/format.go` (`Place.Abilities`);
  - `load.go` (`placeJSON`, `loadPlaces`, `checkSection`, `checkSheet`);
  - `sheet.go` (`ReferenceFault`'s ability reading, `AbilitiesOf`);
  - `schema/ruleset.schema.json`;
  - `testdata/valid`;
  - a new test file;
  - `docs/requirements.md`.
- **True when:** the new tests pass and fail on `bf67d34` (P1); `go test
  ./internal/rules/... ./internal/gateway/ ./internal/adventure/...` passes
  with no other test changed.
- **Deliberate breaks:**
  - accept forms on a place that holds abilities;
  - read an ability id in any place;
  - repeat an id in `AbilitiesOf`;
  - drop the every-place skip.

### Task 2: an ability's item and the use that names it (R6 to R12, R14, R41, R42; D4 to D6, D21; items 1, 2)

- **Files:**
  - `contract/vtt/v1/commands.proto` (`UseAbility.reference_id`),
    regenerated; the round trip and a fixture;
  - `tools/toolgen/main.go` (`use_ability`'s override and field doc) and
    `cmd/vtt/tools.json`;
  - `internal/rules`:
    - `format.go` (`AbilityItem`, `CompiledPower.Item`);
    - `load.go` (`compositionJSON.Item`, `reservedScopeWords`, the per-entry
      check after `checkOneNamespace`);
    - `compile.go` (`compilePower`, `bindAtom`, `compileTargeting`,
      `compileTwoActorExpr`'s item scope);
    - `format.go`'s `Targeting` (`RangeFrom`, D21);
    - `expr.go` (the scope, `EvalScoped`);
    - `resolve.go`;
    - `sheet.go` (`ItemFault`, `UseFault`);
    - `schema/ability.schema.json`;
  - new tests, with forms and keys of their own.
- **Not here:** the gateway still calls `rules.Offers`, and no shipped
  ability names an item.
- **True when:** the new tests pass and fail on `bf67d34`; `go test
  ./internal/rules/... ./contract/... ./tools/toolgen/ ./internal/gateway/`
  passes; `git diff bf67d34 -- contract/vtt` only adds.
- **Deliberate breaks:**
  - read the entry's own values without its `extends`;
  - drop each refusal;
  - accept `#item`;
  - let `item` pass as a key;
  - check a target against the ability's own reach when it reads the
    item's.

### Task 3: conformance resolves an ability through its item (R15; D18; item 8)

- **Files:** `internal/rules/conformance/conformance.go` (`goldenActor`,
  `goldenFile`, `smokeTest`, `buildFixtureState`, the compiled dump and its
  `targetingDump`) and its tests.
- **True when:** a fixture ruleset with an item ability passes, and one
  with an entry a use cannot evaluate fails, naming both;
  `TestConformanceOverRulesetsGlob` passes unchanged.
- **Deliberate breaks:**
  - smoke through the first entry only (the second entry's fault passes);
  - drop `item` from the dump;
  - drop `RangeFrom` from `targetingDump`.

### Task 4: the read surface (R16, R17, R43's read half; D7, D21; item 7)

- **Files:**
  - `internal/gateway/metadata.go` (`abilityJSON.Item`,
    `abilityJSON.RangeFrom`, `placeJSON.Abilities`) and tests;
  - `internal/mcp/ruleset_tool.go` and its test;
  - `abilityJSON.Range` becomes a pointer, so a range of 0 is still
    answered and an ability whose range is its item's answers none
    (VTT-1100);
  - `client/src/metadata.ts` (`Ability.item`, `Ability.rangeFrom`,
    `PlaceDef.abilities`). `Ability.range` stays required in the client's
    type until Task 8, which makes it optional with its two reads
    (`targetableTokens` and the "Targets (range …)" heading); no shipped
    ability reads its range from an item before Task 12.
- **True when:** the new tests pass; `client:typecheck` passes;
  `cmd/vtt/webdist` is rebuilt or unchanged.
- **Deliberate breaks:**
  - answer `item: null` for an ability naming none;
  - drop the sentence.

### Task 5: give and take leave (R18; D11, D12; the 2026-11-27 ruling (2))

- **Files:**
  - `commands.proto` (the messages go, 37 and 38 reserved), regenerated;
  - `internal/gateway`'s `ability_change.go`, `ability_validate.go`,
    `authz.go`, `convert.go` and `server.go`;
  - `tools/toolgen/main.go` and `cmd/vtt/tools.json`;
  - `internal/mcp/resource_current.go`'s give arm;
  - `internal/harness/engine.go`;
  - `client/src/commands.ts` and `client/src/view/dm.ts`'s give and take;
  - `scenarios/toy-brawl.json` and its golden;
  - the tests and fixtures of the search;
  - `docs/requirements.md`.
- **Deleted, not kept** (ruled at Task 5): `appendChange` had no caller once
  give and take left, and lint refuses an unused function; Task 9 adds the
  batch stamp `add_reference` and `remove_reference` need (VTT-1149).
- **Order constraint:** the client's builders compile against the
  generated types, so the contract, the gateway and the client leave in one
  commit.
- **True when:**
  - `TestManifestCoversAllCommandMessages`, `TestEveryClientCommandConverts`,
    `TestEveryClientCommandHasRoleCells` and
    `client/test/command-surface.test.ts` pass by deletion;
  - `task check:breaking` reports the two messages and exits 0;
  - `git grep -n -i -E 'give_?ability|take_?ability' -- internal cmd
    client/src tools contract/vtt` prints nothing.
- **Deliberate breaks:** none. This is a deletion, and the gate's
  descriptor tests are its red.

### Task 6: in play and read, a sheet's abilities are its references (R19 to R23; D6 to D8; item 3)

- **Files:**
  - `internal/rules/sheet.go` (`rules.Offers` goes);
  - `internal/gateway`'s `ruleset.go` (`UseFault`), `metadata.go`
    (`abilitiesReadBy`) and `viewpoint.go` (`watchable` reads the served
    ruleset);
  - `tools/toolgen/main.go` (`use_ability`) and `internal/mcp/ruleset_tool.go`;
  - the content:
    - `rulesets/tavern-brawl/ruleset.json` (`moves`) and
      `rulesets/dnd45e-minimal/ruleset.json` (`powers`);
    - each adventure actor and each scenario's actors gain references to
      their abilities, beside `ability_ids` for this commit;
    - `guide.md` statblocks;
    - goldens re-recorded;
  - the tests of the search;
  - `docs/requirements.md`.
- **True when:**
  - each `UseFault` refusal is tested for every role, with a ruleset
    served;
  - a reference removed or moved stops its use;
  - the watchable set changes at an ability's reference and not at an
    entry's;
  - `go test ./internal/... ./cmd/vtt/` passes.
- **Deliberate breaks:**
  - offer an ability whose reference sits outside a place that holds
    abilities;
  - answer `/api/ruleset` by items;
  - send the set at an entry's change.

### Task 7: where a sheet enters, through references (R24 to R28; D9; items 4, 5, 8)

- **Files:**
  - `internal/rules/sheet.go` (`SheetSpendFault` over references;
    `SheetAbilityFault` goes);
  - `internal/gateway/add_actor_validate.go` (`sheetFault`'s order);
  - `internal/adventure/load.go` (`actorJSON` loses `AbilityIDs`) and
    `compile.go`;
  - `internal/adventure/conformance/conformance.go` (`actorAddedDump`);
  - `cmd/vtt/serve_compose.go` (`sheetsFit`);
  - `tools/toolgen/main.go` (`add_actor`) and `cmd/vtt/tools.json`;
  - the content: `ability_ids` leaves every actor and scenario; goldens are
    re-recorded;
  - tests;
  - `docs/requirements.md`.
- **True when:**
  - D9's order is tested at all three entries;
  - an adventure file holding `ability_ids` is refused;
  - `git grep -n -E 'ability_ids|abilityIds' -- adventures scenarios
    rulesets` prints nothing;
  - VTT-1073's evidence, `TestAnActorFilesSpendRuleIsReadBeforeItsReferences`,
    which D9 inverts, is renamed and re-pointed.
- **Deliberate breaks:**
  - run the spend rule before the references (the mistyped-id test);
  - count an entry as an ability.

### Task 8: the panel (R29 to R31, R43's panel half; D3, D15, D21; item 6)

- **Files:**
  - `client/src/player.ts` (`offered`, `sheetFor`'s abilities, the default
    page);
  - `client/src/view/player.ts` (buttons, the armed pair, `useAbility`'s
    reference);
  - `client/src/commands.ts` (`useAbility`);
  - `client/src/app.ts`;
  - `client/src/player.ts`'s `targetableTokens` and `client/src/view/player.ts`'s
    "Targets (range …)" heading (D21);
  - client tests and `cmd/vtt/webdist`.
- **True when:** the new tests pass and fail on `bf67d34`; `bun test`
  (`env -u CLAUDECODE`), `client:typecheck` and
  `tools/ts_mutation_inputs_test.py` pass.
- **Deliberate breaks:**
  - one button per ability;
  - send no reference;
  - draw the abilities place on the default page;
  - filter targets by the ability's own reach when it reads the item's.

### Task 9: adding and removing an ability carries its resource (R32 to R35; D10; item 5)

- **Files:**
  - `commands.proto` (`AddReference.resources`), regenerated;
  - `internal/gateway`'s `reference_change.go` and `server.go`
    (`handleSheetChange`, `validateForm`);
  - `tools/toolgen/main.go` and `cmd/vtt/tools.json`;
  - `internal/mcp/resource_current.go`;
  - `internal/harness/engine.go`;
  - tests, and an MCP e2e test as `mcp_ability_change_e2e_test.go` was;
  - `docs/requirements.md`.
- **True when:** each refusal and each batch is tested with a ruleset and
  without; `git diff bf67d34 -- contract/vtt` adds `resources` and nothing
  else in Task 9.
- **Deliberate breaks:**
  - take a shared resource;
  - write no `RulesetNamed` after a switch;
  - require `resources`.

### Task 10: the console (R36 with VTT-1157 to VTT-1161; D16; item 6)

- **Files:** `client/src/view/dm.ts` (the Catalogue group); client tests;
  `cmd/vtt/webdist`.
- **True when:** as Task 8.
- **Deliberate breaks:**
  - show the fields for a non-limited ability;
  - remove unasked.

### Task 11: the old list and its events leave (R37; OD-2 A; D12, D13)

- **Files:**
  - `events.proto` (`Actor` 10, `Envelope` 36 and 37 go, reserved),
    regenerated;
  - `internal/engine/apply.go`;
  - `internal/perceive/projection.go` (`beliefOf`, `statusFrames`,
    `kindMovesList`);
  - `internal/eventgen/model.go`;
  - `internal/gateway/add_actor_validate.go` (the empty-id check);
  - `client/src/state.ts`, `fold.ts`, `view/feed.ts` and
    `view/spectator.ts`;
  - the tests and fixtures of the search, and `cmd/vtt/webdist`;
  - `docs/requirements.md`.
- **Ruled 2026-11-28:** the platform is not in production, has no users,
  and keeps no backward compatibility before release. The alpha log's item
  and the copied log's break are struck, and VTT-1142 is withdrawn.
- **True when:**
  - every Go and client test passes;
  - `task check:breaking` reports exactly the named deletions.
- **Deliberate breaks:** reuse field 36 for a probe message;
  `TestTheContractHoldsNoAbilityListOrItsEventsAndReservesTheirNumbers`
  then fails.

### Task 12: the content reads its items (R38, R39; D14; OD-3; item 8)

- **Files:**
  - `rulesets/dnd45e-minimal/` (`ruleset.json`, `abilities/`,
    `atoms/weapon-attack-roll.json`, `catalogue/`, `guide.md`, `goldens/`);
  - `adventures/goblin-ambush/actors/` and goldens;
  - the scenario goldens;
  - `client/e2e/*.spec.ts`.
- **Order constraint:** after Tasks 3 and 8, so conformance and the panel
  can carry item abilities.
- **True when:**
  - `TestConformanceOverRulesetsGlob`, the adventure conformance suite,
    `TestFoldGoldenCorpus` and `TestScenarioGoldenStreamsHaveNotDrifted`
    pass;
  - `git grep -n -E '"prof": [0-9]|1d[0-9]+ *\+' --
    rulesets/dnd45e-minimal/abilities` prints nothing;
  - `git grep -n -E '"(reach|distance)": [0-9]' --
    rulesets/dnd45e-minimal/abilities` prints only `rally.json` (D21).
- **Deliberate breaks:**
  - bind a number;
  - leave a golden unmoved.

### Task 13: the gate (item 9)

As 5b's Task 13:
- `python3 tools/check-comments.py main`, and `--write-ledger` once, last;
- `go clean -cache`, then check free space and the load;
- `task check` whole, detached under `/bin/sh`, requiring its completion
  line;
- `task e2e`;
- tell the owner what `task check` judged of the client's stored mutation
  report (SPEC-023).

### Task 14: the report, then the specifications

- **The report:** `docs/reports/2026-11-27-a-sheets-actions-come-through-its-references.md`,
  written with the `implementation-report` skill. It holds:
  - each Done item and its observation;
  - each R and what turned it red;
  - rule 9 and G1 to G15;
  - each OD's answer;
  - Phase 4a's adjudications;
  - the gate.
- **The specifications** (D20), with the `specification` skill, from the
  report. Each changed sentence is re-run by someone other than its writer.
- Push and merge on the owner's word.

## For Phase 4a

- **What each QA agent is handed:**
  - its task's rows and the specification drafts;
  - the surfaces as signatures, never the source: `go doc ./internal/rules`
    (`Load`, `Ruleset`, `Place`, `AbilityItem`, `CompiledPower`, `Parse`,
    `EvalScoped`, `Resolve`, `ItemFault`, `UseFault`, `AbilitiesOf`,
    `ReferenceFault`, `SheetSpendFault`);
  - `go doc` of `vttv1.UseAbility`, `AddReference` and `WatchableActor`;
  - the schemas, `/api/ruleset` as SPEC-012 states it, and the tools'
    descriptions from `cmd/vtt/tools.json`.
- **What it is told:**
  - never run `task check`, `task e2e`, Stryker or gremlins;
  - write new `qa_` files only;
  - semgrep bans game words in Go, tests included;
  - go-arch-lint holds the imports;
  - the tree is hashed before and after.
- **Invented keys only:**
  - number properties `quebec` and `romeo`, which forms list, and `sierra`,
    which none does; resource `tango`;
  - forms `zulu` and `yankee`;
  - places `mike` (both forms, copies), `kilo` (`yankee`, once, state
    `lima`) and `november` (abilities);
  - entries `echo` (`zulu`: quebec 2, romeo 6), `foxtrot` (`zulu`, extends
    `echo`, romeo 8) and `delta` (`yankee`: quebec 1, romeo 4);
  - abilities `golf` (item `zulu` from `mike`, rolling `1d20 +
    @item.quebec` and damaging `(@item.quebec)d(@item.romeo)`), `hotel` (no
    item), `india` (limited, spends `tango`, item `yankee` from `kilo`) and
    `juliet` (item `zulu` from `mike`, its targeting `range` bound to
    `@item.romeo`, so `echo` reaches less far than `foxtrot`).
- **Known, and not findings:**
  - two additions of one ability to a place that holds it once, each judged
    before the other lands (5b's ruling of 2026-10-21);
  - a recorded roll shows `@item.<key>`, not the value (P9);
  - an item ability whose form a sheet never holds is never offered.

## For Phase 4b

Hand the reviewer `git diff HEAD` and tell it to check:
- that each scope claim ("every", "only", "never") names the search that
  bounds it, P3's above all;
- that each comment under `internal/`, `cmd/` and `client/src` is a warning
  or a pointer;
- that `git grep -n -i -E 'weapon|armou?r' -- internal cmd ':!*_test.go'`
  prints nothing;
- that every refusal a ruleset or sheet meets today keeps its message and
  order, except where D9 moves it;
- that both folds agree;
- that a targeting range read from the item is checked at each use and
  drawn by the panel through the armed reference (D21);
- that `git diff bf67d34 -- contract/vtt` adds in Tasks 2 and 9 and deletes
  in Tasks 5 and 11 exactly what D11 and D13 name, numbers reserved;
- that `cmd/vtt/webdist` is rebuilt with each client change;
- that no task touched `~/dev/vtt-alpha`.

