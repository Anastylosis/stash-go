package stash

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var madeUpCount atomic.Int64

// madeUp gives v a value that passes most up-front checks; no two strings are
// the same.
func madeUp(v reflect.Value, depth int) {
	if depth > 6 {
		return
	}
	// Types whose fields exclude each other, or that take only certain values.
	for _, x := range []any{IdentifyField{Field: "tags"}, CustomFieldsUpdate{Partial: map[string]any{"a": 1}}, SceneFilter{TagNames: []string{"x"}}, BackupOptions{},
		ScrapesScenes, BatchTagPerformers, BatchTagOptions{Endpoint: "x"}, time.Hour} {
		if x := reflect.ValueOf(x); x.Type() == v.Type() {
			v.Set(x)
			return
		}
	}
	switch v.Kind() {
	case reflect.String:
		v.SetString(fmt.Sprintf("x%d", madeUpCount.Add(1)))
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int64:
		v.SetInt(1)
	case reflect.Float64:
		v.SetFloat(1)
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		madeUp(v.Elem(), depth+1)
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		madeUp(v.Index(0), depth+1)
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		k, e := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
		madeUp(k, depth+1)
		if e.Kind() == reflect.Interface {
			e.Set(reflect.ValueOf("1"))
		} else {
			madeUp(e, depth+1)
		}
		v.SetMapIndex(k, e)
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Field(i).CanSet() {
				madeUp(v.Field(i), depth+1)
			}
		}
	case reflect.Interface:
		for _, x := range []any{io.Discard, strings.NewReader("x"), "x"} {
			if x := reflect.ValueOf(x); x.Type().Implements(v.Type()) {
				v.Set(x)
				return
			}
		}
	}
}

// TestSweepOfEveryMethod asks every method of Client, found by reflection, the
// questions TestEveryCallReportsABrokenServer asks its list, so a new method
// cannot be forgotten.
func TestSweepOfEveryMethod(t *testing.T) {
	// srv.Client bypasses the schema check, which made-up enum values fail.
	const key = "sweep-secret"
	broken := map[string]http.HandlerFunc{
		"graphql error": reply(`{"errors":[{"message":"no access for ` + key + `"}]}`),
		"http 500": func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "broke on "+key, http.StatusInternalServerError)
		},
		"http 401": func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "bad key "+key, http.StatusUnauthorized) },
		"not json": reply("<html>" + key + "</html>"),
	}
	// Fetch hands on whatever body it is given; subscriptions_test.go covers
	// the calls that open a websocket.
	bodyBlind := []string{"Fetch"}
	sockets := []string{"WatchJobs", "WatchLogs", "WatchScanComplete"}

	typ := reflect.TypeFor[*Client]()
	ctxType := reflect.TypeFor[context.Context]()
	for i := range typ.NumMethod() {
		m := typ.Method(i)
		if m.Type.NumIn() < 2 || m.Type.In(1) != ctxType || slices.Contains(sockets, m.Name) {
			continue
		}
		t.Run(m.Name, func(t *testing.T) {
			t.Parallel()
			for name, h := range broken {
				var asked atomic.Int32
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					asked.Add(1)
					h(w, r)
				}))
				defer srv.Close()

				args := []reflect.Value{reflect.ValueOf(NewClient(srv.URL, WithAPIKey(key), WithHTTPClient(srv.Client()))), reflect.ValueOf(context.Background())}
				for j := 2; j < m.Type.NumIn(); j++ {
					v := reflect.New(m.Type.In(j)).Elem()
					madeUp(v, 0)
					if m.Name == "FindSceneByHash" && j == 2 {
						v.SetString("oshash")
					}
					args = append(args, v)
				}
				var out []reflect.Value
				if m.Type.IsVariadic() {
					out = m.Func.CallSlice(args)
				} else {
					out = m.Func.Call(args)
				}
				if asked.Load() == 0 {
					t.Fatalf("refused its made-up arguments, so nothing was tested: %v", out[len(out)-1])
				}
				err, _ := out[len(out)-1].Interface().(error)
				if err == nil {
					if name != "graphql error" && name != "not json" || !slices.Contains(bodyBlind, m.Name) {
						t.Errorf("%s: want an error", name)
					}
					continue
				}
				if strings.Contains(err.Error(), key) {
					t.Errorf("%s: the error holds the API key: %v", name, err)
				}
			}
		})
	}
}

// TestEveryAddAndRemoveSendsItsMode finds the Add… and Remove… calls taking
// a list and the entities to change, and checks each asks for what its name
// says. The schema check in TestMain checks the rest of the request.
func TestEveryAddAndRemoveSendsItsMode(t *testing.T) {
	typ := reflect.TypeFor[*Client]()
	want := reflect.TypeFor[func(*Client, context.Context, []string, ...string) error]()
	n := 0
	for i := range typ.NumMethod() {
		m := typ.Method(i)
		mode := ""
		switch {
		case m.Type != want:
		case strings.HasPrefix(m.Name, "Add"):
			mode = "ADD"
		case strings.HasPrefix(m.Name, "Remove"):
			mode = "REMOVE"
		}
		if mode == "" {
			continue
		}
		n++
		capt := &capture{}
		srv := httptest.NewServer(capt.handler(`{"data":{}}`))
		_ = m.Func.Interface().(func(*Client, context.Context, []string, ...string) error)(
			NewClient(srv.URL), context.Background(), []string{"7"}, "1", "2")
		srv.Close()
		if len(capt.reqs) != 1 {
			t.Errorf("%s: sent %d requests, want 1", m.Name, len(capt.reqs))
			continue
		}
		b, _ := json.Marshal(capt.reqs[0].Variables)
		for _, s := range []string{`"mode":"` + mode + `"`, `["7"]`, `"ids":["1","2"]`} {
			if !strings.Contains(string(b), s) {
				t.Errorf("%s: sent %s, want %s in it", m.Name, b, s)
			}
		}
	}
	if n < 30 {
		t.Errorf("checked only %d calls", n)
	}
}
