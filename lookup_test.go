package stash

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestFindScenesByOSHash(t *testing.T) {
	capt := &capture{}
	_, c := server(t, capt.handler(`{"data":{"s0":{"id":"4"},"s1":null}}`, `{"data":{"s0":{"id":"9"}}}`))
	hashes := []string{"aa", "bb"}
	for i := range 48 {
		hashes = append(hashes, fmt.Sprintf("x%d", i))
	}
	got, err := c.FindScenesByOSHash(context.Background(), append(hashes, "last"), "id")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["aa"].ID != "4" || got["last"].ID != "9" {
		t.Errorf("got %v", got)
	}
	if len(capt.reqs) != 2 || len(capt.reqs[0].Variables) != 50 || capt.reqs[0].Variables["h1"] != "bb" {
		t.Errorf("%d requests, the first with %d hashes", len(capt.reqs), len(capt.reqs[0].Variables))
	}
	if !strings.Contains(capt.reqs[0].Query, "s1: findSceneByHash(input: {oshash: $h1}) {id}") {
		t.Errorf("query = %s", capt.reqs[0].Query)
	}
	if _, err := c.FindScenesByMD5(context.Background(), []string{"cc"}, SceneFields); err != nil {
		t.Fatal(err)
	}
	if q := capt.reqs[2].Query; !strings.Contains(q, "{checksum: $h0}") {
		t.Errorf("query = %s", q)
	}
}

func TestFindScenesByStashID(t *testing.T) {
	capt := &capture{}
	_, c := server(t, capt.handler(`{"data":{"findScenes":{"count":3,"scenes":[
		{"id":"1","stash_ids":[{"endpoint":"https://a.test/graphql","stash_id":"x"},{"endpoint":"https://b.test/graphql","stash_id":"y"}]},
		{"id":"2","stash_ids":[{"endpoint":"https://a.test/graphql","stash_id":"x"},{"endpoint":"https://b.test/graphql","stash_id":"other"}]},
		{"id":"3","stash_ids":[{"endpoint":"https://a.test/graphql","stash_id":"y"},{"endpoint":"https://b.test/graphql","stash_id":"y"}]}]}}}`))
	ids := func(m map[string][]Scene) map[string][]string {
		out := map[string][]string{}
		for k, v := range m {
			for _, s := range v {
				out[k] = append(out[k], s.ID)
			}
		}
		return out
	}
	got, err := c.FindScenesByStashID(context.Background(), "https://a.test/graphql", []string{"y", "x", "x", "gone"}, "id")
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string][]string{"x": {"1", "2"}, "y": {"3"}}; !reflect.DeepEqual(ids(got), want) {
		t.Errorf("got %v, want %v", ids(got), want)
	}
	crit := capt.reqs[0].Variables["scene_filter"].(map[string]any)["stash_ids_endpoint"].(map[string]any)
	if fmt.Sprint(crit["stash_ids"]) != "[gone x y]" || crit["endpoint"] != "https://a.test/graphql" || crit["modifier"] != "EQUALS" {
		t.Errorf("criterion = %v", crit)
	}
	got, err = c.FindScenesByStashID(context.Background(), "", []string{"x", "y"}, "id")
	if want := map[string][]string{"x": {"1", "2"}, "y": {"1", "3"}}; err != nil || !reflect.DeepEqual(ids(got), want) {
		t.Errorf("any endpoint: got %v, %v", ids(got), err)
	}
}

func TestLookupsRefuseBlanks(t *testing.T) {
	capt := &capture{}
	_, c := server(t, capt.handler(`{"data":{}}`))
	ctx := context.Background()
	for name, call := range map[string]func() error{
		"hash":            func() error { _, err := c.FindScenesByOSHash(ctx, []string{"a", " "}, "id"); return err },
		"hash fields":     func() error { _, err := c.FindScenesByMD5(ctx, []string{"a"}, ""); return err },
		"stash id":        func() error { _, err := c.FindScenesByStashID(ctx, "", []string{""}, "id"); return err },
		"stash id fields": func() error { _, err := c.FindScenesByStashID(ctx, "", []string{"a"}, " "); return err },
	} {
		if call() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if m, err := c.FindScenesByStashID(ctx, "", nil, "id"); err != nil || len(m) != 0 {
		t.Errorf("nothing to look up = %v, %v", m, err)
	}
	if len(capt.reqs) != 0 {
		t.Errorf("%d requests sent", len(capt.reqs))
	}
}

func TestDistinctLeavesTheCallersSliceAlone(t *testing.T) {
	in := []string{"b", "a", "b"}
	if got := distinct(in); !slices.Equal(got, []string{"a", "b"}) || in[0] != "b" {
		t.Errorf("distinct = %v, in = %v", got, in)
	}
}

func TestFindScenesByOSHashIgnoresCaseAndRepeats(t *testing.T) {
	capt := &capture{}
	_, c := server(t, capt.handler(`{"data":{"s0":{"id":"4"}}}`))
	got, err := c.FindScenesByOSHash(context.Background(), []string{" ABC", "abc", "abc"}, "id")
	if err != nil || len(got) != 2 || got[" ABC"].ID != "4" || got["abc"].ID != "4" {
		t.Errorf("got %v, %v", got, err)
	}
	if v := capt.reqs[0].Variables; len(v) != 1 || v["h0"] != "abc" {
		t.Errorf("asked for %v", v)
	}
}

func TestFindScenesByStashIDListsASceneOnce(t *testing.T) {
	var page []string
	for i := range 100 {
		page = append(page, fmt.Sprintf(`{"id":"%d","stash_ids":[{"endpoint":"e","stash_id":"x"}]}`, i))
	}
	body := func(scenes ...string) string {
		return `{"data":{"findScenes":{"count":101,"scenes":[` + strings.Join(scenes, ",") + `]}}}`
	}
	_, c := server(t, (&capture{}).handler(body(page...), body(page[99])))
	got, err := c.FindScenesByStashID(context.Background(), "e", []string{"x"}, "id")
	if err != nil || len(got["x"]) != 100 {
		t.Errorf("%d scenes, %v", len(got["x"]), err)
	}
}
