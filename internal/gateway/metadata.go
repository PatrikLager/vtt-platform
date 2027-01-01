package gateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/artlib"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// Keep the HTTP gates out of commandRoles: its keys are the ClientCommand
// oneof's fields, which TestEveryClientCommandHasRoleCells walks (SPEC-012).
var adventureGuideRoles = map[identity.Role]bool{
	identity.RoleDM:    true,
	identity.RoleAgent: true,
}

// Keep this apart from adventureGuideRoles: widening one must not widen the other.
var rulesetGuideRoles = map[identity.Role]bool{
	identity.RoleDM:    true,
	identity.RoleAgent: true,
}

// Keep this the join link's own gate (SPEC-009).
var joinLinkRoles = map[identity.Role]bool{
	identity.RoleDM:    true,
	identity.RoleAgent: true,
}

// Keep this a separate map from joinLinkRoles: widening one must not widen
// the other (SPEC-009).
var participantRoles = map[identity.Role]bool{
	identity.RoleDM:    true,
	identity.RoleAgent: true,
}

// WithAdventureGuides supplies the markdown /api/adventures/{id}/guide serves,
// keyed by adventure id (SPEC-012).
func (s *Server) WithAdventureGuides(guides map[string]string) *Server {
	s.adventureGuides = guides
	return s
}

func (s *Server) authed(w http.ResponseWriter, r *http.Request) *identity.Participant {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		http.Error(w, "gateway: unauthorized", http.StatusUnauthorized)
		return nil
	}
	p, err := s.ids.Verify(token)
	if errors.Is(err, identity.ErrInvalidToken) {
		// Answer an unknown and a revoked token alike: telling them apart is a
		// token-probing oracle (SPEC-009).
		http.Error(w, "gateway: unauthorized", http.StatusUnauthorized)
		return nil
	}
	if err != nil {
		// VTT-578
		http.Error(w, "gateway: identity unavailable", http.StatusServiceUnavailable)
		return nil
	}
	return p
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	// Discard the encode error: the status line is already written.
	_ = json.NewEncoder(w).Encode(v)
}

type meJSON struct {
	ParticipantID string `json:"participantId"`
	Name          string `json:"name"`
	Role          string `json:"role"`
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	p := s.authed(w, r)
	if p == nil {
		return
	}
	// Do not answer control here: the log's ActorControlGranted is the only
	// authority (SPEC-012).
	writeJSON(w, meJSON{
		ParticipantID: p.ID,
		Name:          p.Name,
		Role:          string(roleIn(p, s.campaign.Actors()).Role),
	})
}

// Keep Range a pointer: a range of 0 is answered, an item's range is not (VTT-1100).
type abilityJSON struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Description string           `json:"description,omitempty"`
	Range       *int             `json:"range,omitempty"`
	RangeFrom   string           `json:"rangeFrom,omitempty"`
	MaxTargets  int              `json:"maxTargets"`
	Usage       usageJSON        `json:"usage"`
	Item        *itemJSON        `json:"item,omitempty"`
	AimAt       []rules.Relation `json:"aimAt,omitempty"`
}

// VTT-1098
type itemJSON struct {
	Place string `json:"place"`
	Form  string `json:"form"`
}

type usageJSON struct {
	Kind     string `json:"kind"`
	Resource string `json:"resource,omitempty"`
	Cost     int    `json:"cost,omitempty"`
}

type conditionJSON struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type rulesetJSON struct {
	ID            string          `json:"id"`
	Name          string          `json:"name"`
	Abilities     []abilityJSON   `json:"abilities"`
	Conditions    []conditionJSON `json:"conditions"`
	Resources     []string        `json:"resources"`
	Properties    []propertyJSON  `json:"properties"`
	Sheet         []sheetPageJSON `json:"sheet"`
	Forms         []formJSON      `json:"forms"`
	Catalogue     []entryJSON     `json:"catalogue"`
	Places        []placeJSON     `json:"places"`
	Charts        []chartJSON     `json:"charts"`
	FreeUsageName string          `json:"freeUsageName,omitempty"`
	AimByTeam     bool            `json:"aimByTeam"`
}

// VTT-1052 VTT-1099
type placeJSON struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Forms       []string `json:"forms"`
	Abilities   bool     `json:"abilities"`
	Copies      bool     `json:"copies"`
	States      []string `json:"states"`
	// Keep the pointer: a place holding abilities states neither (VTT-1512).
	OthersMayChoose *bool `json:"othersMayChoose,omitempty"`
}

// VTT-1004
type formJSON struct {
	Key         string         `json:"key"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Properties  []string       `json:"properties"`
	Tally       *formTallyJSON `json:"tally,omitempty"`
}

type formTallyJSON struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// VTT-1005 VTT-1425
type entryJSON struct {
	ID          string                    `json:"id"`
	Name        string                    `json:"name"`
	Description string                    `json:"description"`
	Form        string                    `json:"form"`
	Values      map[string]int            `json:"values"`
	Categories  map[string]string         `json:"categories"`
	PerValue    map[string]map[string]int `json:"perValue"`
}

// VTT-1425 VTT-1433 VTT-1434
type chartJSON struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Visibility  string            `json:"visibility"`
	Keys        []chartKeyJSON    `json:"keys,omitempty"`
	Answer      *chartAnswerJSON  `json:"answer,omitempty"`
	Rows        []json.RawMessage `json:"rows,omitempty"`
}

type chartKeyJSON struct {
	Name     string   `json:"name"`
	Number   bool     `json:"number,omitempty"`
	Category string   `json:"category,omitempty"`
	Words    []string `json:"words,omitempty"`
}

type chartAnswerJSON struct {
	Word    bool     `json:"word"`
	Numbers []string `json:"numbers"`
}

// Keep Numbers non-nil: a chart of no number writes [] (VTT-1433).
func servedChart(c *rules.Chart, whole bool) chartJSON {
	out := chartJSON{ID: c.ID, Name: c.Name, Description: c.Description, Visibility: c.Visibility}
	if !whole {
		return out
	}
	for _, k := range c.Keys {
		out.Keys = append(out.Keys, chartKeyJSON{Name: k.Name, Number: k.Number, Category: k.Category, Words: k.Words})
	}
	out.Answer = &chartAnswerJSON{Word: c.Word, Numbers: append([]string{}, c.Numbers...)}
	out.Rows = c.RowsWritten
	return out
}

// VTT-831
type sheetPageJSON struct {
	Name     string             `json:"name"`
	Sections []sheetSectionJSON `json:"sections"`
}

// Keep omitempty on every list: a section carries only the list its kind
// names (VTT-831, VTT-1053).
type sheetSectionJSON struct {
	Name      string      `json:"name"`
	Kind      string      `json:"kind"`
	Values    []string    `json:"values,omitempty"`
	Abilities []usageJSON `json:"abilities,omitempty"`
	Places    []string    `json:"places,omitempty"`
}

// Keep Ordered a pointer: a category in no order answers false, and a
// property of another type answers nothing (VTT-619, VTT-1190, VTT-1425).
type propertyJSON struct {
	Key         string      `json:"key"`
	Type        string      `json:"type"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Parts       []partJSON  `json:"parts,omitempty"`
	Ordered     *bool       `json:"ordered,omitempty"`
	Values      []valueJSON `json:"values,omitempty"`
	Per         string      `json:"per,omitempty"`
}

type valueJSON struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

type partJSON struct {
	Name       string `json:"name"`
	Expression string `json:"expression"`
}

func (s *Server) handleRuleset(w http.ResponseWriter, r *http.Request) {
	who := s.authed(w, r)
	if who == nil {
		return
	}
	// Keep every slice non-nil: a JSON null where the client expects an array
	// crashes its first .map() (SPEC-012).
	out := rulesetJSON{
		Abilities:  []abilityJSON{},
		Conditions: []conditionJSON{},
		Resources:  []string{},
		Properties: []propertyJSON{},
		Sheet:      []sheetPageJSON{},
		Forms:      []formJSON{},
		Catalogue:  []entryJSON{},
		Places:     []placeJSON{},
		Charts:     []chartJSON{},
	}
	if s.ruleset != nil {
		rs := s.ruleset
		out.ID, out.Name, out.FreeUsageName = rs.ID, rs.Name, rs.FreeUsageName
		out.AimByTeam = rs.AimByTeam

		reads := s.abilitiesReadBy(who)
		for _, p := range rs.Compiled {
			if !reads(p.ID) {
				continue
			}
			a := abilityJSON{
				ID:          p.ID,
				Name:        p.Name,
				Description: p.Description,
				RangeFrom:   p.Targeting.RangeFrom,
				MaxTargets:  p.Targeting.MaxTargets,
				AimAt:       p.Targeting.AimAt,
			}
			if p.Targeting.RangeFrom == "" {
				rng := p.Targeting.Range
				a.Range = &rng
			}
			if p.Item != nil {
				a.Item = &itemJSON{Place: p.Item.Place, Form: p.Item.Form}
			}
			switch {
			case p.Usage.Limited != nil:
				a.Usage = usageJSON{
					Kind:     "resource",
					Resource: p.Usage.Limited.Resource,
					Cost:     p.Usage.Limited.Cost,
				}
			case p.Usage.Tally != nil:
				a.Usage = usageJSON{Kind: "tally", Cost: p.Usage.Tally.Cost}
			default:
				a.Usage = usageJSON{Kind: "atWill"}
			}
			out.Abilities = append(out.Abilities, a)
		}
		// Keep the sort: Compiled is a map, and an unsorted list reshuffles the
		// picker on every request (SPEC-012).
		slices.SortFunc(out.Abilities, func(a, b abilityJSON) int { return strings.Compare(a.ID, b.ID) })

		for _, c := range rs.Conditions {
			out.Conditions = append(out.Conditions, conditionJSON{
				ID: c.ID, Name: c.Name, Description: c.Description,
			})
		}
		slices.SortFunc(out.Conditions, func(a, b conditionJSON) int { return strings.Compare(a.ID, b.ID) })

		for _, p := range rs.Properties {
			if p.Type == rules.PropertyResource {
				out.Resources = append(out.Resources, p.Key)
			}
			served := propertyJSON{Key: p.Key, Type: p.Type, Name: p.Name, Description: p.Description, Per: p.Per}
			if p.Type == rules.PropertyCategory {
				ordered := p.Ordered
				served.Ordered = &ordered
			}
			for _, v := range p.Values {
				served.Values = append(served.Values, valueJSON{Key: v.Key, Name: v.Name})
			}
			for _, part := range p.Parts {
				served.Parts = append(served.Parts, partJSON{Name: part.Name, Expression: part.ExpressionSrc})
			}
			out.Properties = append(out.Properties, served)
		}

		for _, page := range rs.Sheet {
			sections := make([]sheetSectionJSON, 0, len(page.Sections))
			for _, sec := range page.Sections {
				js := sheetSectionJSON{Name: sec.Name}
				// Keep these ifs, never a switch (tools/mutation-scope.md).
				if sec.Values != nil {
					js.Kind, js.Values = "values", sec.Values
				} else if sec.Conditions {
					js.Kind = "conditions"
				} else if sec.Places != nil {
					js.Kind, js.Places = "places", sec.Places
				} else {
					js.Kind = "abilities"
					for _, u := range sec.Abilities {
						if u.AtWill {
							js.Abilities = append(js.Abilities, usageJSON{Kind: "atWill"})
						} else if u.Tally {
							js.Abilities = append(js.Abilities, usageJSON{Kind: "tally"})
						} else {
							js.Abilities = append(js.Abilities, usageJSON{Kind: "resource", Resource: u.Resource})
						}
					}
				}
				sections = append(sections, js)
			}
			out.Sheet = append(out.Sheet, sheetPageJSON{Name: page.Name, Sections: sections})
		}

		for _, f := range rs.Forms {
			served := formJSON{
				Key: f.Key, Name: f.Name, Description: f.Description,
				Properties: append([]string{}, f.Properties...),
			}
			if f.Tally != nil {
				served.Tally = &formTallyJSON{Name: f.Tally.Name, Description: f.Tally.Description}
			}
			out.Forms = append(out.Forms, served)
		}
		for _, e := range rs.Catalogue {
			served := entryJSON{
				ID: e.ID, Name: e.Name, Description: e.Description, Form: e.Form, Values: e.Values,
				Categories: map[string]string{}, PerValue: map[string]map[string]int{},
			}
			maps.Copy(served.Categories, e.Categories)
			maps.Copy(served.PerValue, e.PerValue)
			out.Catalogue = append(out.Catalogue, served)
		}
		// Keep the sort: Catalogue is a map (VTT-1005).
		slices.SortFunc(out.Catalogue, func(a, b entryJSON) int { return strings.Compare(a.ID, b.ID) })

		for _, c := range rs.Charts {
			out.Charts = append(out.Charts, servedChart(c, runsTheTable(who.Role) || c.Visibility == rules.ChartSeen))
		}
		// Keep the sort: Charts is a map (VTT-1425).
		slices.SortFunc(out.Charts, func(a, b chartJSON) int { return strings.Compare(a.ID, b.ID) })

		for _, p := range rs.Places {
			served := placeJSON{
				Key: p.Key, Name: p.Name, Description: p.Description, Forms: append([]string{}, p.Forms...),
				Abilities: p.Abilities, Copies: p.Copies, States: append([]string{}, p.States...),
			}
			if !p.Abilities {
				may := p.OthersMayChoose
				served.OthersMayChoose = &may
			}
			out.Places = append(out.Places, served)
		}
	}
	writeJSON(w, out)
}

// Keep this decided per request through controls (VTT-1105): a set kept between
// reads outlives a revocation.
func (s *Server) abilitiesReadBy(p *identity.Participant) func(string) bool {
	if runsTheTable(p.Role) {
		return func(string) bool { return true }
	}
	var mine []*vttv1.Actor
	if st := s.campaign.State(); st != nil {
		for _, a := range st.Actors {
			if controls(a, p.ID) {
				mine = append(mine, a)
			}
		}
	}
	return func(id string) bool {
		return slices.ContainsFunc(mine, func(a *vttv1.Actor) bool {
			return slices.Contains(s.ruleset.AbilitiesOf(a.GetReferences()), id)
		})
	}
}

// Keep Total a pointer: an absent value carries no total (VTT-1191).
type derivedValueJSON struct {
	Key       string          `json:"key"`
	Total     *int            `json:"total,omitempty"`
	Parts     []partValueJSON `json:"parts,omitempty"`
	Why       string          `json:"why,omitempty"`
	Missing   string          `json:"missing,omitempty"`
	NoMaximum bool            `json:"noMaximum,omitempty"`
	Fault     string          `json:"fault,omitempty"`
}

type partValueJSON struct {
	Name  string `json:"name"`
	Value int    `json:"value"`
}

type derivedJSON struct {
	Actor   string             `json:"actor"`
	Derived []derivedValueJSON `json:"derived"`
}

// Keep nothing between requests (VTT-1191), and answer an actor the caller
// may not read exactly as one the state does not hold (VTT-1192).
func (s *Server) handleDerived(w http.ResponseWriter, r *http.Request) {
	who := s.authed(w, r)
	if who == nil {
		return
	}
	actorID := r.URL.Query().Get("actor")
	st := s.campaign.State()
	if !actorReadBy(st, who, actorID) {
		http.Error(w, "gateway: no such actor", http.StatusNotFound)
		return
	}
	out := derivedJSON{Actor: actorID, Derived: []derivedValueJSON{}}
	if s.ruleset != nil {
		for _, v := range s.ruleset.Derived(st, actorID) {
			out.Derived = append(out.Derived, derivedValueOf(v))
		}
	}
	writeJSON(w, out)
}

func actorReadBy(st *engine.State, p *identity.Participant, actorID string) bool {
	if st == nil {
		return false
	}
	a, held := st.Actors[actorID]
	if !held {
		return false
	}
	return runsTheTable(p.Role) || controls(a, p.ID)
}

// Never write the Total of an absent v: it is zero, and reads as a total.
func derivedValueOf(v rules.DerivedValue) derivedValueJSON {
	if v.Absent() {
		return derivedValueJSON{Key: v.Key, Why: v.Why(), Missing: v.Missing, NoMaximum: v.NoMaximum, Fault: v.Fault}
	}
	out := derivedValueJSON{Key: v.Key, Total: &v.Total}
	for _, part := range v.Parts {
		out.Parts = append(out.Parts, partValueJSON{Name: part.Name, Value: part.Value})
	}
	return out
}

func (s *Server) handleRulesetGuide(w http.ResponseWriter, r *http.Request) {
	p := s.authed(w, r)
	if p == nil {
		return
	}
	if !rulesetGuideRoles[p.Role] {
		http.Error(w, "gateway: not authorized", http.StatusForbidden)
		return
	}
	if s.ruleset == nil || s.ruleset.Guide == "" {
		http.Error(w, "gateway: no ruleset guide available", http.StatusNotFound)
		return
	}
	writeJSON(w, map[string]string{"guide": s.ruleset.Guide})
}

type adventureJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (s *Server) handleAdventures(w http.ResponseWriter, r *http.Request) {
	if s.authed(w, r) == nil {
		return
	}
	// Keep the list open to every role and the guide gated: a guide holds the
	// DM's secrets (SPEC-012).
	out := []adventureJSON{}
	for id, adv := range s.adventures {
		out = append(out, adventureJSON{ID: id, Name: adv.Name})
	}
	slices.SortFunc(out, func(a, b adventureJSON) int { return strings.Compare(a.ID, b.ID) })
	writeJSON(w, map[string]any{"adventures": out})
}

func (s *Server) handleAdventureGuide(w http.ResponseWriter, r *http.Request) {
	p := s.authed(w, r)
	if p == nil {
		return
	}
	if !adventureGuideRoles[p.Role] {
		http.Error(w, "gateway: not authorized", http.StatusForbidden)
		return
	}
	guide, ok := s.adventureGuides[r.PathValue("id")]
	if !ok || guide == "" {
		http.Error(w, "gateway: no guide for that adventure", http.StatusNotFound)
		return
	}
	writeJSON(w, map[string]string{"guide": guide})
}

type joinLinkJSON struct {
	Open       bool   `json:"open"`
	Secret     string `json:"secret"`
	Admitted   int    `json:"admitted"`
	AdmitLimit int    `json:"admitLimit"`
}

func (s *Server) handleJoinLink(w http.ResponseWriter, r *http.Request) {
	p := s.authed(w, r)
	if p == nil {
		return
	}
	if !joinLinkRoles[p.Role] {
		http.Error(w, "gateway: not authorized", http.StatusForbidden)
		return
	}
	secret, err := s.ids.JoinSecret()
	if err != nil {
		http.Error(w, "gateway: join link unavailable", http.StatusInternalServerError)
		return
	}
	admitted, limit, err := s.ids.JoinBudget()
	if err != nil {
		http.Error(w, "gateway: join link unavailable", http.StatusInternalServerError)
		return
	}
	writeJSON(w, joinLinkJSON{
		Open: s.ids.JoinOpen(), Secret: secret,
		Admitted: admitted, AdmitLimit: limit,
	})
}

type participantJSON struct {
	ParticipantID string `json:"participantId"`
	Name          string `json:"name"`
	Role          string `json:"role"`
}

func (s *Server) handleParticipants(w http.ResponseWriter, r *http.Request) {
	p := s.authed(w, r)
	if p == nil {
		return
	}
	if !participantRoles[p.Role] {
		http.Error(w, "gateway: not authorized", http.StatusForbidden)
		return
	}
	list, err := s.ids.List()
	if err != nil {
		http.Error(w, "gateway: participants unavailable", http.StatusInternalServerError)
		return
	}
	// Keep the slice non-nil: an empty table is [] to a client, never null.
	out := make([]participantJSON, 0, len(list))
	actors := s.campaign.Actors()
	for _, q := range list {
		out = append(out, participantJSON{ParticipantID: q.ID, Name: q.Name, Role: string(roleIn(q, actors).Role)})
	}
	writeJSON(w, out)
}

// DefaultCellPx is the cell size a server reports when nothing set one.
// Keep it equal to campaigncfg.DefaultCellPx without importing that package
// (TestTheServerDefaultAndTheCampaignDefaultAreTheSameNumber, SPEC-012).
const DefaultCellPx int32 = 64

type mapMetaJSON struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	GridWidth  int32  `json:"gridWidth"`
	GridHeight int32  `json:"gridHeight"`
	CellPx     int32  `json:"cellPx"`
}

func (s *Server) handleMaps(w http.ResponseWriter, r *http.Request) {
	if s.authed(w, r) == nil {
		return
	}
	out := []mapMetaJSON{}
	// Copy the entries out under mapsMu and write outside it: a client that
	// stops reading must not hold the map set shut against load_map.
	s.mapsMu.RLock()
	for id, m := range s.maps {
		// Do not read the zero check as a guard: zero is a map that declared
		// nothing (SPEC-012).
		cellPx := m.CellPx
		if cellPx == 0 {
			cellPx = s.cellPx
		}
		out = append(out, mapMetaJSON{
			ID: id, Name: m.Name, GridWidth: m.GridW, GridHeight: m.GridH, CellPx: cellPx,
		})
	}
	s.mapsMu.RUnlock()
	slices.SortFunc(out, func(a, b mapMetaJSON) int { return strings.Compare(a.ID, b.ID) })
	writeJSON(w, map[string]any{"maps": out, "cellPx": s.cellPx})
}

// Keep this allowlist closed and set the type before ServeContent, or net/http
// infers one (SPEC-012).
var artContentTypes = map[string]string{
	".png": "image/png",
}

// Check the name with artlib.IsArtFileName before opening anything: the {file}
// pattern does not stop an encoded slash, and os.OpenRoot confines without
// flattening (SPEC-012).
func (s *Server) handleArtFile(w http.ResponseWriter, r *http.Request) {
	if s.authed(w, r) == nil {
		return
	}
	name := r.PathValue("file")
	if s.artDir == "" || !artlib.IsArtFileName(name) {
		http.Error(w, "gateway: no such art", http.StatusNotFound)
		return
	}
	root, err := os.OpenRoot(s.artDir)
	if err != nil {
		// Answer an absent and an unopenable root alike, and name no path: the body
		// reaches every seat (SPEC-012).
		http.Error(w, "gateway: no such art", http.StatusNotFound)
		return
	}
	defer root.Close()

	// Stat and open through root, never by path, and stat first: a path follows
	// a symlink out (TestHandleArtFileRefusesSymlinkEscape), and an open blocks
	// on a FIFO.
	info, err := root.Stat(name)
	if err != nil || !info.Mode().IsRegular() {
		http.Error(w, "gateway: no such art", http.StatusNotFound)
		return
	}
	file, err := root.Open(name)
	if err != nil {
		http.Error(w, "gateway: no such art", http.StatusNotFound)
		return
	}
	defer file.Close()

	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Keep no-cache: without it a browser reuses month-old art for days
	// (SPEC-012).
	w.Header().Set("Cache-Control", "no-cache")
	if ct, ok := artContentTypes[filepath.Ext(name)]; ok {
		w.Header().Set("Content-Type", ct)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	}
	http.ServeContent(w, r, name, info.ModTime(), file)
}
