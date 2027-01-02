# SPEC-012: What a seat may read over HTTP is decided on the server, per request

## Status

Accepted. Implemented by `internal/gateway/metadata.go` (`authed`,
`writeJSON`, `handleMe`, `handleRuleset`, `abilitiesReadBy`, `servedChart`,
`handleDerived`, `actorReadBy`, `derivedValueOf`,
`handleRulesetGuide`, `handleAdventures`, `handleAdventureGuide`,
`handleMaps`, `handleArtFile`, `adventureGuideRoles`, `rulesetGuideRoles`,
`artContentTypes`, `DefaultCellPx`, `WithAdventureGuides`),
`internal/gateway/ruleset.go` (`handleUseAbility`, `rulesetNamed`),
`internal/gateway/adventure.go` (`handleLoadAdventure`) and
`internal/gateway/server.go` (the `ruleset`, `roller`, `adventures` and
`adventureGuides` fields of `Server`, `WithRuleset`, `WithAdventures`;
`Handler` registers the routes, SPEC-011), with
`rules.Ruleset.AbilitiesOf` for the abilities a sheet holds by reference and
`rules.Ruleset.UseFault` for a use the actor's sheet refuses (SPEC-028), and
`rules.Ruleset.Derived` for an actor's derived values (SPEC-029), fed
by `cmd/vtt/serve_compose.go`'s `composeServer`, and read for the agent by
`internal/mcp/ruleset_tool.go` (`registerRulesetTool`, `handleGetRuleset`,
`getRulesetDescription`) and `internal/mcp/derived_tool.go`
(`registerDerivedTool`, `handleGetDerivedValues`,
`getDerivedValuesDescription`) through `readMetadata` in
`internal/mcp/door_tools.go`; pinned by
`internal/gateway/metadata_test.go`, `qa_me_503_test.go`,
`adventure_test.go`, `ruleset_test.go`, `ruleset_properties_test.go`,
`qa_ruleset_route_test.go`, `ruleset_by_role_test.go`,
`qa_ruleset_by_role_test.go`, `ruleset_read_by_reference_test.go`,
`ability_item_route_test.go`, `qa_ability_item_route_test.go`,
`use_ability_sheet_test.go`,
`qa_use_unnamed_test.go`, `ruleset_named_test.go`,
`qa_ruleset_named_use_test.go`, `artfile_internal_test.go`,
`qa_art_root_test.go`, `sheet_route_test.go`, `qa_sheet_route_test.go`,
`ability_description_route_test.go`,
`qa_ability_description_route_test.go`, `catalogue_route_test.go`,
`qa_catalogue_route_test.go`, `places_route_test.go`,
`qa_places_route_test.go`, `derived_route_test.go`,
`derived_route_internal_test.go`, `qa_derived_route_test.go`,
`chart_route_test.go`, `qa_chart_rows_route_test.go`,
`internal/mcp/ruleset_tool_test.go`,
`internal/mcp/derived_tool_test.go`,
`internal/mcp/qa_derived_tool_test.go`,
`tools/toolgen/main_test.go`'s
`TestAddActorSaysADerivedValueIsComputedAndNeverSetOnASheet`,
`internal/mcp/qa_ruleset_tool_description_test.go`,
`internal/mcp/qa_ruleset_catalogue_test.go`,
`internal/mcp/qa_places_description_test.go`,
`internal/mcp/qa_item_value_description_test.go`,
`internal/mcp/qa_ruleset_item_description_test.go`,
`internal/mcp/qa_get_ruleset_player_read_test.go`,
`cmd/vtt/qa_get_ruleset_test.go`, `cmd/vtt/qa_ruleset_by_role_test.go` and,
for the default cell size, `cmd/vtt/art_test.go`.

## Principles served

Principles 6, 7, 15 and 35 of `docs/blueprint.md`:

- **6.** What a seat may read over HTTP is decided on the server, on every
  request, and never by a client hiding what it was sent.
- **7.** Which abilities a participant reads, and which actors' derived
  values, is decided against their role and the fold as they stand at each
  request, so a grant, a revocation, and an ability's reference added to or
  removed from a sheet reach their next read.
- **15.** A piece of art is opened from the art directory on every request,
  and nothing is cached.
- **35.** A ruleset is served as data to whoever may see each part of it: a
  summary of every ability, with the ruleset's description of it where it gives
  one, to the DM and the agent, and to a player of each ability the sheets of
  the actors they control hold by reference; its conditions, every property it
  declares with its display name and explanation, the layout of its sheet, its
  name for an ability used at will, its forms and its catalogue, each entry
  with its explanation and its values, and the places on its sheet, each with
  its explanation, to every role, a derived property with its parts as the
  ruleset writes them; each chart's name, explanation and visibility to every
  role, and its keys, the shape of its answer and its rows to the DM and the
  agent, and of a chart that states `seen` to a player and a spectator; its
  guide to the DM and the agent; and an actor's derived values, each with its
  parts' values, to the DM, the agent and whoever controls the actor. How an
  ability resolves, and what a resource carries beyond its words, is not
  served.

## How it works

**The bearer, its one 401 and its one 503.** Every `/api/*` handler calls
`authed` first.
`authed` reads the `Authorization` header, requires the `Bearer ` prefix with
`strings.CutPrefix`, and hands the rest to `identity.Verify`; a missing
header, a header without the prefix, an unknown token and a revoked token are
all answered with status 401 and the one body `gateway: unauthorized`, so the
route tells a caller nothing about which token it tried. Any other error
`identity.Verify` returns, an identity store that cannot answer, is answered
with status 503 and the body `gateway: identity unavailable`, so a 401 means
the token is unknown or revoked and never that the store could not say
(VTT-578, VTT-581). The token travels in
a header and never in the URL; the WebSocket handshake's `?token=` is the one
exception, because a browser sets no header on that handshake (SPEC-011). What
`identity.Verify` promises, and that an unknown and a revoked credential are
answered alike, is SPEC-009's.

**The routes, and their gates.** `Handler` registers the `GET /api/*`
patterns SPEC-011 lists beside `/healthz`, `/ws`, `POST /join` and the
static route. This record's are `/api/me` (`handleMe`), `/api/ruleset`
(`handleRuleset`), `/api/ruleset/guide` (`handleRulesetGuide`),
`/api/derived` (`handleDerived`),
`/api/adventures` (`handleAdventures`), `/api/adventures/{id}/guide`
(`handleAdventureGuide`), `/api/maps` (`handleMaps`) and `/api/art/{file}`
(`handleArtFile`). `/api/join-link` and `/api/participants`, the DM's console
routes, are SPEC-009's, with their role maps `joinLinkRoles` and
`participantRoles`. Of this record's routes, the guides are gated by role:
`handleAdventureGuide` answers the roles in `adventureGuideRoles` and
`handleRulesetGuide` those in `rulesetGuideRoles`, each the DM and the
agent, and each refuses a player or a spectator with status 403 and the body
`gateway: not authorized`, a refusal carrying no guide (VTT-116, VTT-702).
An adventure guide holds the DM's secrets, and a ruleset guide is the DM's
and the agent's material and can name in prose the abilities `/api/ruleset`
withholds from a player. `adventureGuideRoles` and `rulesetGuideRoles` are
kept apart, so widening one does not widen the other. `handleRuleset`
answers every participant `authed` returns, and decides by the role which
abilities it writes and which charts it answers whole (below).
`handleDerived` answers a participant only about an actor they may read
(below).
`handleAdventures`, `handleMaps` and `handleArtFile` answer any participant
`authed` returns alike, whatever the role (VTT-709), and so does `handleMe`,
of the caller itself. The HTTP role maps are not cells of `commandRoles` in
`authz.go`: that table's keys are the `ClientCommand` oneof's fields, and
`TestEveryClientCommandHasRoleCells` walks that oneof.

**Empty is not an error, and a missing guide is.** `handleRuleset` builds its
answer with every slice non-nil (`Abilities`, `Conditions`, `Resources`,
`Properties`, `Sheet`, `Forms`, `Catalogue`, `Places` and `Charts` start as
empty slices), and `handleAdventures` and `handleMaps` start from an empty slice, so
a server with nothing loaded answers `/api/ruleset`, `/api/adventures` and
`/api/maps` with status 200 and `[]` where a client expects an array, never
`null`. A guide is different. Each guide route asks the role right after
`authed`, so a player and a spectator are answered 403 whether or not the
guide exists; to the DM and the agent, `handleRulesetGuide` answers 404 with
`gateway: no ruleset guide available` when there is no ruleset or its `Guide`
is empty, and `handleAdventureGuide` answers 404 with
`gateway: no guide for that adventure` when the id names no guide or an empty
one, because an empty document would read as a broken one (VTT-711).

**What `/api/me` answers.** `handleMe` writes `meJSON`: the `participantId`
and `name` of the `identity.Participant` `authed` returned, and the `role`
`roleIn` judges for them against `campaign.Actors()` (SPEC-013, VTT-889), and
nothing else; for anyone but the DM and the agent that is `spectator` while
the campaign is poisoned, since `Actors` then holds none. It names no actor
the caller controls: control is an `ActorControlGranted` in the log, decided in
`authz.go` against the fold (SPEC-009), and a client reads it from the folded
actors' controller ids. The
route reveals nothing the caller did not prove by holding the token.

**What `/api/ruleset` answers.** `handleRuleset` writes `rulesetJSON`: the
ruleset's `id` and `name`, `abilities` as `abilityJSON` (`id`, `name`,
`description`, `range` or `rangeFrom`, `maxTargets`, `usage`, which is
`usageJSON` with `kind` `atWill`, `kind` `resource` with `resource` and `cost`,
or `kind` `tally` with `cost`, and `item`; `description` is the ruleset's
description of the ability, VTT-851, and an ability whose ruleset declares none
has no such field, VTT-852; an ability whose targeting `range` is its item's
answers `rangeFrom`, the key of its item's value that it reads, and no `range`,
and any other answers its `range`, 0 included, and no `rangeFrom`, VTT-1100; an
ability that names an item answers `item`, its `place` and its `form`, and one
that names none answers no `item`, VTT-1098; what an item is, and where a reach
taken from it is read, is SPEC-028's; under a ruleset that sorts aim by team an
ability answers `aimAt`, the relations it may be aimed at, and otherwise none,
VTT-1308, SPEC-031), `aimByTeam`, true or false, `conditions` as
`conditionJSON` (`id`, `name`, `description`), `resources` as the keys of the
ruleset's resource properties (VTT-631), and `properties` as `propertyJSON`,
each property's `key`, `type`, `name` and `description` (VTT-619, SPEC-024),
and, for a derived property, `parts`, each part's `name` and its `expression`
as the ruleset writes it, in the order it writes them, a property that is not
derived answering no `parts` (VTT-1190, SPEC-029), for a category property,
`ordered`, true or false, and `values`, each value's `key` and `name` in the
order the ruleset lists them, a property of another type answering neither,
and, for a number written per value of a category, `per`, that category's key,
any other property answering no `per` (VTT-1425, SPEC-024), and `sheet` as
`sheetPageJSON`, the ruleset's declared pages in their order, each with its
`name` and its `sections` in order, each section `sheetSectionJSON` with its
`name`, its `kind` and the one list its kind names: `values`, the property
keys, in order, for `kind` `values`; none for `kind` `conditions`; `abilities`,
its usages in order, each a `usageJSON` with no cost, `{"kind": "atWill"}`,
`{"kind": "tally"}` or `{"kind": "resource", "resource": <key>}`, for `kind`
`abilities` (VTT-831); `places`, the place keys, in order, for `kind` `places`
(VTT-1053). `sheet` is `[]` when no ruleset is loaded or the loaded one
declares none (VTT-832). `freeUsageName` is the ruleset's name for an ability
used at will, and the field is absent when the ruleset names none or none is
loaded (VTT-859). `forms` is the ruleset's forms as `formJSON`, in declared
order, each with its `key`, `name`, `description` and `properties`, the
property keys it lists, in order, `[]` when it lists none (VTT-1004), and
`tally`, an object of the `name` and the `description` of the number each item
of the form keeps, absent for a form that keeps none (VTT-1512); `catalogue` is
its entries as `entryJSON`, each with its `id`, `name`, `description`, `form`
and `values`, an object from each property key the entry holds a plain number
under, after what it extends, to that number, and `{}` when it holds none,
since `rules.Load` gives every entry a non-nil `Values` (VTT-1005, SPEC-027),
and with `categories`, an object from each category property the entry holds to
its value's key, and `perValue`, an object from each number written per value
to an object from each value's key to its number, both after what the entry
extends and each `{}` when the entry holds none (VTT-1425); no entry's
`extends` is served. `charts` is the ruleset's charts as `chartJSON`, each
built by `servedChart` with its `id`, `name`, `description` and `visibility`,
the word its file states, `seen` or `dm` (VTT-1425, SPEC-034). A chart is
answered whole when the asker runs the table, by `runsTheTable`, or the chart
states `seen`; to anyone else, a chart stating any other word is answered by
name. Whole, it also holds `keys`, each with its `name` and one of `number`,
`category` and `words`; `answer`, with `word`, whether an answer holds one, and
`numbers`, the names of an answer's numbers, `[]` and never null for a chart of
none; and `rows`, the rows of the chart's file as it writes them,
`Chart.RowsWritten`, under the file's own names, `up_to` among them, each
number of an answer the expression the file wrote (VTT-1433). So the DM and the
agent are answered every chart whole, and a player and a spectator a `seen`
chart whole and a `dm` chart with `keys`, `answer` and `rows` absent, neither
null nor `[]` (VTT-1434). The rows served answer every combination of the keys'
values as `(*Chart).Lookup` does, which `TestTheServedRowsAnswerAsTheChartDoes`
holds with a reader of its own (VTT-1435). `places` is its places as
`placeJSON`, in declared order, each with its `key`, `name`, `description`,
`forms`, the form keys it lists, in order, `[]` for a place that holds
abilities and never null, `abilities`, true for a place that holds abilities
and false for any other, on every place, `copies` and `states`, in order, `[]`
when it names none (VTT-1052, VTT-1099, SPEC-028), and `othersMayChoose` on
every place but one that holds abilities (VTT-1512). Each of `forms`,
`catalogue`, `charts` and `places` is `[]` when no ruleset is loaded or the
loaded one declares none, which `TestNoChartsAreAnEmptyListForEveryRole` holds
of `charts`. A resource's `default_max_expr` and thresholds are not served.
Which abilities it writes is decided on every request by `abilitiesReadBy`,
from the participant `authed` returned: for the DM and the agent, every ability
`rules.Ruleset.Compiled` holds (VTT-693); for anyone else, each ability that
`rules.Ruleset.AbilitiesOf` answers for the references of an actor of
`campaign.State()` whose controllers include them (`controls`), which is each
ability that actor's sheet holds by reference in a place that holds abilities,
whether or not the item the ability names is there, whatever the actor's kind
(VTT-1105), so none for a spectator, who controls none (VTT-692), and none,
with status 200, when the state is nil, as it is for a poisoned campaign. It
reads the stored role only to tell the DM and the agent apart (`runsTheTable`):
what anyone else reads follows from what they control. It reads the sheets of
`campaign.State()` at each request and keeps nothing between requests, so an
ability whose reference an `add_reference` adds to, or a `remove_reference`
removes from, the sheet of an actor a player controls is in or out of that
player's next answer, as a grant or a revocation is
(`TestAPlayersReadFollowsAReferenceToAnAbilityAddedAndRemoved`). An id a
reference names that `Compiled` does not hold is not written. `conditions`,
`resources`, `properties`, `sheet`, `freeUsageName`, `forms`, `catalogue`,
`charts` and `places` are every role's (VTT-710, VTT-619, VTT-631, VTT-831,
VTT-859, VTT-1004, VTT-1005, VTT-1052, VTT-1425), a chart with the cut above:
the sheet names property keys, usages and places, never an ability, and a form,
an entry, a chart as it is served and a place name no ability, so none of them
holds anything `abilitiesReadBy` would filter, and an ability's description is
written with its ability, so it reaches whoever that ability reaches. The
abilities are filtered as they are read from `Compiled`, and then they, the
conditions, the catalogue and the charts are sorted by id with
`slices.SortFunc`, because `rules.Ruleset.Compiled`, `Conditions`, `Catalogue`
and `Charts` are maps and Go randomises map iteration; `resources` and
`properties` are built from `rules.Ruleset.Properties`, `sheet` from
`rules.Ruleset.Sheet`, `forms` from `rules.Ruleset.Forms` and `places` from
`rules.Ruleset.Places`, slices, and keep the ruleset's declared order.
`handleRulesetGuide` writes `{"guide": ...}` with the ruleset's `Guide`
markdown, to the DM and the agent.

**What `/api/derived` answers.** `GET /api/derived?actor=<id>` answers one
actor's derived values. After `authed`, `handleDerived` takes
`campaign.State()` and asks `actorReadBy`, which answers true when the
state holds the actor and the caller is the DM or the agent
(`runsTheTable`) or one of the actor's controllers (`controls`), whatever
the actor's kind. For anything else it answers status 404 with the one
body `gateway: no such actor`: an actor the state does not hold, an actor
the caller may not read, a request with no `actor` parameter or an empty
one (`TestTheDerivedRouteAnswersNoActorNamedAsAnUnknownOne`), and any
actor while the state is nil, as it is for a poisoned campaign
(`TestNoActorIsReadOfACampaignWithNoState`). An actor the caller may not
read is so answered exactly as one that does not exist (VTT-1192), so a
spectator, who controls none, is answered 404 for every actor. It decides
on every request, so a grant and a revocation reach the caller's next read
(`TestQADR8AControlRevokedEndsThePlayersRead`). For an actor the caller
may read it writes `derivedJSON`, with status 200: `actor`, the id asked
for, and `derived`, a list that is `[]`, never null, when no ruleset is
loaded or the loaded one declares no derived property, and otherwise one
`derivedValueJSON` for each derived property, in declared order, as
`rules.Ruleset.Derived` computes it for that state (SPEC-029). It keeps
nothing between requests, so a reference added to or removed from a place
a part sums over shows in the next read
(`TestTheDerivedRouteFollowsAReferenceAddedAndRemoved`). A value that
computes is written with its `key`, its `total`, 0 included, and its
`parts`, each a `name` and a `value`, in the parts' order (VTT-1191). An
absent value is written with its `key`, `why`, which is
`DerivedValue.Why`'s words, and either `missing`, the key the actor's
sheet lacks, with `noMaximum` true when the sheet holds that resource
with no maximum and absent otherwise, or `fault`; it has no `total` key
and no `parts` key (`TestQADR8AnAbsentValueCarriesNoTotalAndNoPartsKey`).
For a fault, `why` and `fault` are one text, `DerivedValue.Fault`'s words
unchanged (SPEC-029); the route adds nothing to them and names no value of
the sheet.

**The agent's reader.** The MCP tool `get_ruleset`, which `registerRulesetTool`
adds and `GoRegisteredToolNames` lists, takes no arguments: `handleGetRuleset`
runs `readMetadata` on `/api/ruleset` with the MCP server's own token, so it
reads what `/api/ruleset` answers that token's participant. A 200 whose body is
JSON is returned verbatim as the tool's text content (VTT-621); any other final
status is returned as an error naming the route, never as content (VTT-633).
`readMetadata` sends through `http.DefaultClient`, which follows a redirect.
`getRulesetDescription` says that the DM and the agent read every ability and a
player only the abilities the sheets of the actors they control hold by
reference (VTT-1109), and that an actor may use only those and `use_ability`
refuses any other; that an ability that draws an item answers `item`, the place
on a sheet it draws the item from and the item's form, and no `item` when it
draws none, and that a use of it names, as `use_ability`'s `referenceId`, the
reference it goes through, whose entry is the item; that an ability whose
targeting range is its item's answers `rangeFrom` in place of `range`, and any
other its `range` and no `rangeFrom` (VTT-1101); that it answers, as
`aimByTeam`, whether the ruleset sorts aim by team, and then each ability's
`aimAt` (SPEC-031); that it answers, as `sheet`, the ruleset's pages of named
sections, what each shows by its `kind`, and `[]` when it declares none
(VTT-833); that each ability carries `description`, the ruleset's own words for
what it does, absent when it gives none (VTT-853); that it answers, as
`freeUsageName`, the ruleset's name for an ability that spends no resource, to
every role, absent when it gives none (VTT-860) or none is loaded; and that it
answers, to every role, as `forms`, each form in the ruleset's order with its
key, name, description and `properties`, and its `tally` where its items keep
one, and, as `catalogue`, every entry sorted by id with its id, name,
description, `form`, `values`, `categories` and `perValue`, its numbers, its
categories' values and its numbers per value, each keyed by property after what
it extends, `forms` and `catalogue` each `[]` when the ruleset declares none
(VTT-1006); that it answers, to every role, as `places`, each place in the
ruleset's order with its key, name, description, `abilities`, true for a place
that holds abilities, `forms`, `[]` in such a place, `copies`, `states` and, in
a place of entries, `othersMayChoose`, `states` `[]` when the place names none
and `places` `[]` when the ruleset declares none (VTT-1101), and that a section
of the kind `places` shows the references in the places it lists, each by its
key (VTT-1054); and that a key a catalogue form lists names a value of the
form's entries and is refused on a sheet, `add_actor` refusing an actor that
holds one under `attributes` (VTT-1014, SPEC-025); that a property's type is
number, resource, derived or category; that a category answers `ordered` and
its `values`, each a key and a name, and a number written per value of a
category `per`, that category's key; that it answers `charts`, each chart's id,
its name, what it is for and its `visibility`, and its `keys`, `answer` and
`rows` as the chart's file writes them, of every chart for the DM and the agent
and of a `seen` chart for a player and a spectator, who are answered a `dm`
chart with all three absent (VTT-1438); where an actor holds a category's value
and a number written per value; and that a derived property also answers
`parts`, each a `name` and the `expression` it adds, in the ruleset's order;
that its value is computed from its parts and is never set on a sheet
(VTT-1206); that `add_actor` refuses an actor holding one; and that
`get_derived_values` reads a character's totals. `get_ruleset_guide`'s
description points to `get_ruleset` for what a property means.
`get_ruleset_guide` (`handleGetRulesetGuide`) reads no route: it answers with
the guide `vtt mcp --ruleset` loaded from its own directory, whatever its
token's role, so `rulesetGuideRoles` does not reach it.

The MCP tool `get_derived_values`, which `registerDerivedTool` adds and
`GoRegisteredToolNames` lists, takes `actorId`, which its schema requires.
`handleGetDerivedValues` decodes its arguments strictly and answers one it
does not know as an error result opening `mcp: get_derived_values: invalid
arguments: `; otherwise it runs `readMetadata` on `/api/derived` with the
id, escaped, as `actor`, and the MCP server's own token, so a 200 whose
body is JSON is returned verbatim as the tool's text content (VTT-1193), and
an actor the
token's participant may not read, or that does not exist, is an error
naming the route, never content. It computes nothing: `internal/mcp` does
not import `internal/rules` (`.go-arch-lint.yml`).
`getDerivedValuesDescription` says what the tool returns for a value that
computes and for one that does not; that a value with no `total` is
absent, never zero; that a derived value is computed from the sheet at
each read and is never set on a sheet; that the DM and the agent read any
actor and anyone else only an actor they control, an actor the caller may
not read being answered as one that does not exist, as an error; and that
`derived` is `[]` when the ruleset declares no derived property or none
is loaded. The `add_actor` tool's schema, which `tools/toolgen` generates
(SPEC-007), says under `attributes` and under `resources` that a derived
property's value is computed and is never set on a sheet (VTT-1205), and
that with a ruleset served a key it declares as derived refuses the whole
command; the refusal is SPEC-025's.

**Adventures, and the guide.** `handleAdventures` writes
`{"adventures": [...]}` with an `adventureJSON` (`id`, `name`) per adventure
in `Server.adventures`, sorted by id; the list is answered to every role,
because which adventures exist is not a secret. `handleAdventureGuide` looks
the path's `{id}` up in `Server.adventureGuides` and writes `{"guide": ...}`
with the markdown, to the roles above.

**`/api/maps`, and the cell size.** `handleMaps` copies the entries of
`Server.maps` out under `mapsMu.RLock` and writes the response after releasing
it, so a client that stops reading holds no lock against a `load_map`. Each
`mapMetaJSON` carries the map's `id`, `name`, `gridWidth`, `gridHeight` and
`cellPx`; `cellPx` is the map's own `CellPx` when it declares one and
`Server.cellPx` when the map's is zero, which is what a map that declared
nothing carries. The list is sorted by id, and the response carries the
campaign's own `cellPx` beside it, so a client knows both what this map draws
at and what the next map that declares nothing will draw at. `New` sets
`Server.cellPx` to `DefaultCellPx`, and `WithCellPx` overrides it with the
campaign's; `DefaultCellPx` is 64 and duplicates `campaigncfg.DefaultCellPx` on
purpose, because `.go-arch-lint.yml` gives `gateway` no edge to `campaigncfg`
(`WithCellPx` takes a number, not a path), and `cmd/vtt`'s
`TestTheServerDefaultAndTheCampaignDefaultAreTheSameNumber` holds the two
equal. How `load_map` looks a map up and grows the set is SPEC-014's; what a
map is, `internal/mapdef`'s.

**The art route.** `handleArtFile` serves one file out of the campaign's flat
art directory, `Server.artDir`, and is the only route that hands a browser raw
bytes an operator installed under a content type of their own; a guide's
markdown travels JSON-wrapped. The name is checked before anything is opened:
`artlib.IsArtFileName` admits exactly `<id>.png` and `<id>.json`, the same rule
a map load resolves art by, and everything else, a subdirectory in any spelling
included, is answered 404. The route's single-segment `{file}` pattern is not a
guard: `ServeMux` decodes `%2F` before matching, so `/api/art/a%2Fb.png`
reaches `PathValue` as one segment `a/b.png`, and `os.OpenRoot` confines a
lookup to the directory without flattening it. Then the root is opened with
`os.OpenRoot` on every request and nothing is cached, so a piece installed or
overwritten while the server runs is served on its next request; an art
directory that is unset, absent or unopenable is answered 404, never 500.
The file is reached through the root and never by path, so a symlink out of
the directory is not followed, and `root.Stat` runs before `root.Open`: the
stat requires a regular file before anything is opened, so a FIFO wearing an
art name, whose open would hold the request, is refused without being opened,
and a directory wearing an art name is 404; a file the root can stat and not
open is 404 as well. Every served file carries
`X-Content-Type-Options: nosniff` and `Cache-Control: no-cache` (a refusal the
route makes carries the `nosniff` that `http.Error` sets and no
`Cache-Control`), and the content type is set before `http.ServeContent` runs,
because net/http infers one only when none is set: a name in
`artContentTypes`, which holds `.png` alone, is served inline as `image/png`,
and any other name, which is the sidecar, as `application/octet-stream` with
`Content-Disposition: attachment`. The allowlist is closed, and the sidecar an
attachment, because a file served with a browser-executable content type at a
same-origin URL would let script read the client's bearer token from its
storage and call every route as that seat; markdown a guide route returns is
JSON-wrapped and never executed. `no-cache` rather than `no-store`: a browser
may keep the bytes and must revalidate, and `http.ServeContent`, handed the
stat's modification time, sets `Last-Modified` and answers an unchanged file's
conditional request with 304 and no body. Every refusal the route makes once
`authed` admits the caller is status 404 with the one body
`gateway: no such art`, and no response names a path on the server, because a
body reaches every authenticated seat. `http.ServeContent` itself refuses a
`Range` it cannot parse or the file cannot satisfy, with 416, and a
precondition the file fails (`If-Match`, `If-Unmodified-Since`), with 412.

**What is set at boot.** The content the routes answer is set before the
server serves and read from disk by `cmd/vtt`, not here. `WithRuleset` sets
`Server.ruleset` and pairs it with a fresh `rules.NewCryptoRoller` in
`Server.roller`; nothing configures the roller apart from the ruleset. The
roll itself, recorded on the `AbilityUsed` event and never repeated on
replay, is `internal/rules`', and what the event records of it is
SPEC-028's. `WithAdventures` takes a map keyed by each adventure's own
`Adventure.ID`, not the directory it was loaded from, and does no I/O;
`WithAdventureGuides` takes the guides' markdown keyed the same way, so an
unreadable guide fails at boot and never as a 500 mid-session; `WithCellPx`
takes the campaign's number. `composeServer` reads them: `rules.Load` for
the ruleset, `loadAdventuresDir` for the adventures, `loadAdventureGuides`
for their guides, `campaigncfg.Load` for `cell_px`. The `With*` methods
write without a lock and are called before the server serves. Apart from the
campaign's log and the identity database, which `campaign` and `identity`
hold open, this package reads a file at request time through four calls and
no other: `handleArtFile` opens the art directory; `mapByID` runs
`mapdef.LoadInstalled`, which reads the maps directory and the art
directory; and `handleLoadMap` runs `mapdef.Compile` and
`handleLoadAdventure` runs `adventure.Compile`, each of which reads an art
directory through `internal/artlib` (SPEC-014). Over the package's non-test
files, `os.` is called only in `handleArtFile`, and of its calls into
`mapdef`, `adventure`, `artlib` and `rules`, only `mapdef.LoadInstalled`,
`mapdef.Compile` and `adventure.Compile` read a file.

**The commands that spend it.** `handleCommand` runs `authorize`, which
takes `st := s.campaign.State()`, and passes that snapshot to
`handleUseAbility`
(`rules.ResolveSeen(s.ruleset, st, cmd, s.roller, seesThrough(st))`, once the
sheet's refusal and the aim check (SPEC-013, SPEC-031) have passed) or
`handleLoadAdventure`
(`adventure.Compile(adv, st)`). `handleUseAbility` then puts first in the
batch `Resolve` returns the `RulesetNamed` that `rulesetNamed` gives for
that snapshot, when SPEC-026 says one opens a use's batch (VTT-975). Each
stamps every event of its batch, that
entry included, with the fields the compile leaves
zero, `EventId` from `newEventID`, `ParticipantId`, `ActorRole` and
`OccurredAt`, because `store.AppendBatch` requires an `EventId`, and the
entry names its issuer (VTT-976); and each appends
the whole batch with `campaign.AppendBatch`, which persists all of it or
none. The result carries the first sequence of the batch, the convention
SPEC-007 states for every command, which is the entry's when one opens a
use's batch, and `handleLoadAdventure`'s carries the
compile's `Warnings` for the issuer; nothing broadcasts a warning. Every
failure is an ok=false `CommandResult` on a connection that stays open: no
ruleset (`gateway: no ruleset loaded`), the sheet's refusal of a use
(SPEC-013), a use aimed at a target its ability may not be aimed at
(SPEC-031), no adventures (`gateway: no adventures available`), an unknown
adventure id, a command `rules.ResolveSeen` refuses, a compile collision, an
`AppendBatch` refusal. That the sheet's refusal leaves the connection
usable is held by
`TestAUseTheCastersSheetDoesNotNameIsRefusedForEveryRole`, whose next
command is answered at the next sequence, and by `qaUseStillUsable` in
`internal/gateway/qa_use_unnamed_test.go`. Authorization ran in
`handleCommand` before either handler, so nothing from here on is an
authorization question.

A `reply_to_question` spends the ruleset and the roller too: `handleReply`
hands both to `rules.Continue` (SPEC-035).

**The note-key residue.** `adventure.Compile` runs `checkCollisions` against
the snapshot `authorize` took, and `campaign.AppendBatch` re-folds the batch
against a fresh snapshot under its own lock, where `engine.Apply`'s
`SceneCreated`, `ActorAdded` and `TokenPlaced` arms refuse a duplicate id and
its `NoteUpserted` arm upserts. So a second load of the same adventure is
refused by `checkCollisions`, or by the re-fold when its snapshot predates the
first, and a note upserted on the same key between the two calls is overwritten
rather than refused. The overwrite is accepted by the owner's ruling of
2026-10-15, which closes its entry in `docs/verification-debt.md`: the
adventure's note, public, then holds the key, and the log keeps the note it
replaced.

## Consequences

A client author is bound by these:

- The token goes in `Authorization: Bearer`, never in a URL. A 401 says the
  token is unknown or revoked, and not which; a 503 says the identity store
  could not answer, and the token may still be good. Of this surface's
  answers, the browser client forgets its credential only on a 401 to the
  reads it makes at load (SPEC-022).
- `[]` is an empty table, a 403 on a guide says the caller's role does not
  read it, and a 404 on a guide, which only the DM and the agent are
  answered, is "no guide"; none is an error the UI should raise.
- A player reads only the abilities the sheets of the actors they control
  hold by reference, and a spectator none, so what a player reads can change
  with a grant, a revocation, and an `add_reference` or a `remove_reference`
  of an ability, and never with an item's reference; when the browser client
  reads it again is SPEC-022's.
- An ability that answers `rangeFrom` answers no reach of its own: its reach
  is the value, under that key, of the entry a use's reference names, which
  `catalogue` serves (SPEC-028).
- What a property means is read from `/api/ruleset`'s `properties`, or
  `get_ruleset`, and not from a guide (SPEC-024), how a sheet is laid out
  from its `sheet`, and where it holds references from its `places`
  (SPEC-028).
- An entry's `values` are those it holds after what it extends, and no
  `extends` is served, so a reader cannot tell a value an entry sets from
  one it inherits (SPEC-027).
- Who the caller is comes from `/api/me`; what they control comes from the
  log, never from `/api/me`.
- A map draws at its entry's `cellPx`, and the campaign's `cellPx` is what a
  map that declares nothing will draw at.
- Art is fetched as `<id>.png` or `<id>.json` and by no other name; a browser
  reuses no art without revalidating, so an overwrite reaches the next
  reload.
- A refused `use_ability` or `load_adventure` leaves the connection usable,
  and a bundle's warnings arrive on the issuer's result.
- A reader of `/api/derived` tells an absent value by its having no
  `total`, never by a zero, and a 404 there says the caller is answered
  nothing of that actor, and not whether the actor exists.
- `/api/derived` reads no actor's kind: a participant who is not the DM or
  the agent is answered about exactly the actors they control, and which
  actors a player may come to control is SPEC-013's.
- Nothing this surface answers is filtered per seat beyond the guides' role
  gates, `/api/ruleset`'s abilities and the rows, keys and answer shape of
  its `dm` charts, and the actors `/api/derived` answers about; what a
  connection is sent of the campaign is SPEC-015's, not this record's.

## Requirements

VTT-112, VTT-113, VTT-114, VTT-116, VTT-118, VTT-119, VTT-120, VTT-121,
VTT-122, VTT-123, VTT-124, VTT-125, VTT-126, VTT-127, VTT-128, VTT-129,
VTT-130, VTT-131, VTT-132, VTT-133, VTT-134, VTT-135, VTT-136, VTT-137,
VTT-578, VTT-581, VTT-619, VTT-620, VTT-621, VTT-631, VTT-632, VTT-633,
VTT-682, VTT-692, VTT-693, VTT-702, VTT-709, VTT-710, VTT-711, VTT-831,
VTT-832, VTT-833, VTT-851, VTT-852, VTT-853, VTT-859, VTT-860, VTT-889,
VTT-975, VTT-976, VTT-1004, VTT-1005, VTT-1006, VTT-1052, VTT-1053, VTT-1054,
VTT-1098, VTT-1099, VTT-1100, VTT-1101, VTT-1105, VTT-1109, VTT-1190, VTT-1191,
VTT-1192, VTT-1193, VTT-1205, VTT-1206, VTT-1425, VTT-1433, VTT-1434, VTT-1435,
VTT-1438, VTT-1512.
