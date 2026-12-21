package stash

import "reflect"

// FieldPolicy says how Union combines one scene field. The zero value is Keep.
type FieldPolicy int

// FieldPolicy values; see docs/usage.md#merging.
const (
	Keep FieldPolicy = iota

	FillEmpty

	PreferSource

	Combine
)

// UnionPolicy is a FieldPolicy per scene field Union can combine.
type UnionPolicy struct {
	Title    FieldPolicy
	Code     FieldPolicy
	Date     FieldPolicy
	Details  FieldPolicy
	Director FieldPolicy
	Studio   FieldPolicy

	URLs       FieldPolicy
	Tags       FieldPolicy
	Performers FieldPolicy
	Galleries  FieldPolicy
	StashIDs   FieldPolicy
	Groups     FieldPolicy

	ProductionDate FieldPolicy
	// CustomFields is decided key by key; Combine is FillEmpty.
	CustomFields FieldPolicy

	Rating100 FieldPolicy
	Organized FieldPolicy
}

// DefaultUnionPolicy unions lists, fills empty scalars, takes the highest
// rating and is organized if any copy was.
func DefaultUnionPolicy() UnionPolicy {
	return UnionPolicy{
		Title:          FillEmpty,
		Code:           FillEmpty,
		Date:           FillEmpty,
		ProductionDate: FillEmpty,
		Details:        FillEmpty,
		Director:       FillEmpty,
		Studio:         FillEmpty,
		URLs:           Combine,
		Tags:           Combine,
		Performers:     Combine,
		Galleries:      Combine,
		StashIDs:       Combine,
		Groups:         Combine,
		CustomFields:   Combine,
		Rating100:      Combine,
		Organized:      Combine,
	}
}

// Conflict is a stash id Union dropped because the scene already had another
// for the same endpoint.
type Conflict struct {
	Endpoint string
	Kept     string
	Dropped  string
}

// Union computes the partial update a merge into dst needs to keep what the
// sources know, their covers and histories aside. It is pure. See
// docs/usage.md#merging.
func Union(dst Scene, srcs []Scene, p UnionPolicy) (SceneUpdate, []Conflict) {
	var u SceneUpdate
	if len(srcs) == 0 {
		return u, nil
	}

	u.Title = unionString(p.Title, dst.Title, srcs, func(s Scene) string { return s.Title })
	u.Code = unionString(p.Code, dst.Code, srcs, func(s Scene) string { return s.Code })
	u.Date = unionString(p.Date, dst.Date, srcs, func(s Scene) string { return s.Date })
	u.ProductionDate = unionString(p.ProductionDate, dst.ProductionDate, srcs, func(s Scene) string { return s.ProductionDate })
	u.Details = unionString(p.Details, dst.Details, srcs, func(s Scene) string { return s.Details })
	u.Director = unionString(p.Director, dst.Director, srcs, func(s Scene) string { return s.Director })
	u.StudioID = unionString(p.Studio, studioID(dst), srcs, studioID)

	u.URLs = unionList(p.URLs, dst.URLs, srcs, func(s Scene) []string { return s.URLs })
	u.TagIDs = unionList(p.Tags, tagIDs(dst), srcs, tagIDs)
	u.PerformerIDs = unionList(p.Performers, performerIDs(dst), srcs, performerIDs)
	u.GalleryIDs = unionList(p.Galleries, galleryIDs(dst), srcs, galleryIDs)

	var conflicts []Conflict
	u.StashIDs, conflicts = unionStashIDs(p.StashIDs, dst.StashIDs, srcs)

	u.Groups = unionGroups(p.Groups, dst.Groups, srcs)
	u.CustomFields = unionCustomFields(p.CustomFields, dst.CustomFields, srcs)

	u.Rating100 = unionRating(p.Rating100, dst.Rating100, srcs)
	u.Organized = unionOrganized(p.Organized, dst.Organized, srcs)
	return u, conflicts
}

// unionString returns the new value for a string field, or nil to leave it.
func unionString(p FieldPolicy, have string, srcs []Scene, of func(Scene) string) *string {
	switch p {
	case FillEmpty, Combine:
		if have != "" {
			return nil
		}
	case PreferSource:
	default:
		return nil
	}
	for _, s := range srcs {
		v := of(s)
		if v == "" {
			continue
		}
		if v == have {
			return nil
		}
		return &v
	}
	return nil
}

// unionList returns the new value for a list field, or nil to leave it; empty
// ids are dropped.
func unionList(p FieldPolicy, have []string, srcs []Scene, of func(Scene) []string) []string {
	var base []string
	switch p {
	case Combine:
		base = have
	case FillEmpty:
		if len(have) > 0 {
			return nil
		}
	case PreferSource:
	default:
		return nil
	}
	seen := make(map[string]bool, len(base))
	out := make([]string, 0, len(base))
	for _, v := range base {
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	added := false
	for _, s := range srcs {
		for _, v := range of(s) {
			if v != "" && !seen[v] {
				seen[v] = true
				out = append(out, v)
				added = true
			}
		}
	}
	if !added {
		return nil
	}
	if p == PreferSource && sameStrings(out, have) {
		return nil
	}
	return out
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// unionStashIDs is unionList for stash ids, one per endpoint.
func unionStashIDs(p FieldPolicy, have []StashID, srcs []Scene) ([]StashID, []Conflict) {
	var base []StashID
	switch p {
	case Combine:
		base = have
	case FillEmpty:
		if len(have) > 0 {
			return nil, nil
		}
	case PreferSource:
	default:
		return nil, nil
	}
	byEndpoint := make(map[string]string, len(base))
	out := make([]StashID, 0, len(base))
	for _, id := range base {
		if _, ok := byEndpoint[id.Endpoint]; !ok {
			byEndpoint[id.Endpoint] = id.ID
			out = append(out, id)
		}
	}
	var conflicts []Conflict
	added := false
	for _, s := range srcs {
		for _, id := range s.StashIDs {
			kept, ok := byEndpoint[id.Endpoint]
			switch {
			case !ok:
				byEndpoint[id.Endpoint] = id.ID
				out = append(out, id)
				added = true
			case kept != id.ID:
				conflicts = append(conflicts, Conflict{Endpoint: id.Endpoint, Kept: kept, Dropped: id.ID})
			}
		}
	}
	if !added {
		return nil, conflicts
	}
	return out, conflicts
}

// unionGroups is unionList for group memberships; the first scene to name a
// group decides its index.
func unionGroups(p FieldPolicy, have []SceneGroup, srcs []Scene) []SceneGroupInput {
	groupIDs := func(gs []SceneGroup) []string {
		ids := make([]string, len(gs))
		for i, g := range gs {
			ids[i] = g.Group.ID
		}
		return ids
	}
	ids := unionList(p, groupIDs(have), srcs, func(s Scene) []string { return groupIDs(s.Groups) })
	if ids == nil {
		return nil
	}
	index := map[string]*int{}
	note := func(gs []SceneGroup) {
		for _, g := range gs {
			if _, ok := index[g.Group.ID]; !ok {
				index[g.Group.ID] = g.SceneIndex
			}
		}
	}
	if p != PreferSource {
		note(have)
	}
	for _, s := range srcs {
		note(s.Groups)
	}
	out := make([]SceneGroupInput, len(ids))
	for i, id := range ids {
		out[i] = SceneGroupInput{GroupID: id, SceneIndex: index[id]}
	}
	return out
}

func unionCustomFields(p FieldPolicy, have map[string]any, srcs []Scene) *CustomFieldsUpdate {
	if p == Keep {
		return nil
	}
	set := map[string]any{}
	for _, s := range srcs {
		for k, v := range s.CustomFields {
			old, held := have[k]
			if _, done := set[k]; done || (held && (p != PreferSource || reflect.DeepEqual(old, v))) {
				continue
			}
			set[k] = v
		}
	}
	if len(set) == 0 {
		return nil
	}
	return &CustomFieldsUpdate{Partial: set}
}

func unionRating(p FieldPolicy, have *int, srcs []Scene) *int {
	switch p {
	case Combine:
		best := have
		for _, s := range srcs {
			if s.Rating100 != nil && (best == nil || *s.Rating100 > *best) {
				best = s.Rating100
			}
		}
		if best == have || (have != nil && *best == *have) {
			return nil
		}
		v := *best
		return &v
	case FillEmpty:
		if have != nil {
			return nil
		}
		fallthrough
	case PreferSource:
		for _, s := range srcs {
			if s.Rating100 != nil {
				if have != nil && *have == *s.Rating100 {
					return nil
				}
				v := *s.Rating100
				return &v
			}
		}
	}
	return nil
}

func unionOrganized(p FieldPolicy, have bool, srcs []Scene) *bool {
	switch p {
	case Combine, FillEmpty:
		if have {
			return nil
		}
		for _, s := range srcs {
			if s.Organized {
				t := true
				return &t
			}
		}
	case PreferSource:
		if v := srcs[0].Organized; v != have {
			return &v
		}
	}
	return nil
}

func studioID(s Scene) string {
	if s.Studio == nil {
		return ""
	}
	return s.Studio.ID
}

func tagIDs(s Scene) []string { return s.TagIDs() }

func performerIDs(s Scene) []string { return s.PerformerIDs() }

func galleryIDs(s Scene) []string {
	ids := make([]string, 0, len(s.Galleries))
	for _, g := range s.Galleries {
		ids = append(ids, g.ID)
	}
	return ids
}
