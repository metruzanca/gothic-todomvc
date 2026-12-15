package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/metruzanca/gothic"
	app "github.com/metruzanca/gothic-todomvc/src"
)

func newTestServer(t *testing.T, st *store) *httptest.Server {
	t.Helper()
	reg := &registrar{}
	app.RegisterProcedures(reg, procedures{store: st})
	state := gothic.NewAppFunc(func(r *http.Request) app.Model {
		data, err := st.list(r.Context())
		model := app.NewModel(data)
		if err != nil {
			model.Failure = err.Error()
		}
		return model
	})
	mux := http.NewServeMux()
	mux.Handle("GET /_gothic/{path...}", gothic.Assets())
	mux.Handle("POST /_gothic/rpc/{name}", gothic.RPC(reg.procedures))
	mux.HandleFunc("GET /style.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = w.Write(styleCSS)
	})
	mux.Handle("GET /{path...}", gothic.PageHandler(state, gothic.Document{
		Title:  "Gothic TodoMVC",
		Styles: []string{"/style.css"},
	}))
	return httptest.NewServer(mux)
}

func TestTodoApp(t *testing.T) {
	ctx := context.Background()
	st, err := openStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.close() })

	if err := st.add(ctx, "write tests"); err != nil {
		t.Fatal(err)
	}
	if err := st.add(ctx, "ship it"); err != nil {
		t.Fatal(err)
	}

	ts := newTestServer(t, st)
	defer ts.Close()

	res, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	html := string(body)
	for _, want := range []string{
		`<!doctype html>`,
		`class="todoapp"`,
		`"Todos":[{"ID":1,"Title":"write tests","Completed":false},{"ID":2,"Title":"ship it","Completed":false}]`,
		`data-gothic-key="1"`,
		`data-gothic-attr-1="checked"`,
		`data-gothic-class-0="completed"`,
		`class="new-todo"`,
		`data-gothic-on="0 1"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("SSR missing %q\n\n%s", want, html)
		}
	}
	stripped := regexp.MustCompile(`<!--.*?-->`).ReplaceAllString(html, "")
	if !strings.Contains(stripped, "<strong>2</strong> items left") {
		t.Errorf("SSR missing pluralized count\n\n%s", stripped)
	}

	res, err = http.Get(ts.URL + "/style.css")
	if err != nil {
		t.Fatal(err)
	}
	css, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !strings.Contains(string(css), ".todoapp") || !strings.Contains(string(css), ".hidden") {
		t.Fatalf("css response is not TodoMVC CSS")
	}

	res, err = http.Get(ts.URL + gothic.ModuleURL("/_gothic/modules/app_gothic.js"))
	if err != nil {
		t.Fatal(err)
	}
	js, _ := io.ReadAll(res.Body)
	res.Body.Close()
	for _, want := range []string{
		`import { attr, classToggle, entries, focus, ifBlock, len, list, on, px, readState, scroll, rpc, routeParams, routeBuild, visitClick, text, virtualRowsWindow, virtualVariableWindow, virtualWindow, mergeDevState, readDevState, writeDevState }`,
		`window.addEventListener("popstate"`,
		`{tag: "LocationChanged", Path: window.location.pathname, Query: window.location.search, Hash: window.location.hash}`,
		`list(root, "0", (todo, i) => {`,
		`(todo, i) => String(todo.ID)`,
		`event.key === "Enter"`,
		`event.key === "Escape"`,
		`await AddTodo(title)`,
		`await SetTodoTitle({tag: "SetTodoTitleArgs", ID: id, Title: title})`,
		`await ToggleTodo(id)`,
		`await SetAllCompleted(checked)`,
	} {
		if !strings.Contains(string(js), want) {
			t.Errorf("generated JS missing %q\n\n%s", want, js)
		}
	}

	postRPC(t, ts.URL, "AddTodo", `["buy milk"]`)
	data := mustList(t, ts.URL)
	if len(data.Todos) != 3 || data.Todos[2].Title != "buy milk" {
		t.Fatalf("after add: %#v", data)
	}

	postRPC(t, ts.URL, "SetTodoTitle", `[{"ID":1,"Title":"updated title"}]`)
	data = mustList(t, ts.URL)
	if data.Todos[0].Title != "updated title" {
		t.Fatalf("after title edit: %#v", data.Todos[0])
	}

	postRPC(t, ts.URL, "ToggleTodo", `[1]`)
	data = mustList(t, ts.URL)
	if !data.Todos[0].Completed || data.ActiveCount != 2 || data.CompletedCount != 1 {
		t.Fatalf("after toggle: %#v", data)
	}

	postRPC(t, ts.URL, "SetAllCompleted", `[true]`)
	data = mustList(t, ts.URL)
	if data.ActiveCount != 0 || !data.AllDone || data.ItemWord != "items" {
		t.Fatalf("after mark all: %#v", data)
	}

	postRPC(t, ts.URL, "ClearCompleted", `[]`)
	data = mustList(t, ts.URL)
	if len(data.Todos) != 0 || data.HasTodos {
		t.Fatalf("after clear completed: %#v", data)
	}

	postRPC(t, ts.URL, "AddTodo", `["shared item"]`)
	res, err = http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(res.Body)
	res.Body.Close()
	if !strings.Contains(string(body), "shared item") {
		t.Fatalf("shared list missing added todo\n\n%s", body)
	}
}

type listResponse struct {
	Todos          []app.Todo `json:"Todos"`
	ActiveCount    int        `json:"ActiveCount"`
	CompletedCount int        `json:"CompletedCount"`
	HasTodos       bool       `json:"HasTodos"`
	HasCompleted   bool       `json:"HasCompleted"`
	AllDone        bool       `json:"AllDone"`
	ItemWord       string     `json:"ItemWord"`
}

func mustList(t *testing.T, base string) listResponse {
	t.Helper()
	body := postRPC(t, base, "ListTodos", `[]`)
	var envelope struct {
		Result listResponse `json:"result"`
	}
	if err := jsonUnmarshal(body, &envelope); err != nil {
		t.Fatalf("decode list: %v\n\n%s", err, body)
	}
	return envelope.Result
}

func postRPC(t *testing.T, base, name, args string) []byte {
	t.Helper()
	body := fmt.Sprintf(`{"args":%s}`, args)
	res, err := http.Post(base+"/_gothic/rpc/"+name, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("%s returned %d: %s", name, res.StatusCode, data)
	}
	return data
}

func jsonUnmarshal(data []byte, v any) error {
	return json.Unmarshal(data, v)
}
