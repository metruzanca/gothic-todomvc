package main

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/metruzanca/gothic"
	app "github.com/metruzanca/gothic-todomvc/src"
	_ "modernc.org/sqlite"
)

//go:embed style.css
var styleCSS []byte

// This file is the server side of the app. It has three jobs:
//
//  1. Persist todos in SQLite.
//  2. Implement the procedures declared in src/app.go.
//  3. Serve the first HTML paint, including the initial model.
//
// The UI code lives in src/app.go, and its comments start the tour. The
// wiring here assumes that file.

// store is a thin SQLite wrapper. There is no auth and one shared list, which
// keeps the example focused on gothic instead of tenancy.
type store struct {
	db *sql.DB
}

// openStore opens the database and creates the table on first run. The app uses
// an in-memory database unless DB_PATH is set.
func openStore(path string) (*store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS todos (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			title TEXT NOT NULL,
			completed INTEGER NOT NULL DEFAULT 0
		)
	`); err != nil {
		db.Close()
		return nil, err
	}
	return &store{db: db}, nil
}

func (s *store) close() error {
	return s.db.Close()
}

// list reads the full list and computes the derived fields the view needs. The
// server owns these counts so the browser never recomputes them after an edit,
// a filter change, or a reload.
func (s *store) list(ctx context.Context) (app.TodoData, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, title, completed FROM todos ORDER BY id`)
	if err != nil {
		return app.TodoData{}, err
	}
	defer rows.Close()

	todos := make([]app.Todo, 0)
	active := 0
	completed := 0
	for rows.Next() {
		var todo app.Todo
		var done int
		if err := rows.Scan(&todo.ID, &todo.Title, &done); err != nil {
			return app.TodoData{}, err
		}
		todo.Completed = done != 0
		if todo.Completed {
			completed++
		} else {
			active++
		}
		todos = append(todos, todo)
	}
	if err := rows.Err(); err != nil {
		return app.TodoData{}, err
	}

	word := "items"
	if active == 1 {
		word = "item"
	}
	return app.TodoData{
		Todos:          todos,
		ActiveCount:    active,
		CompletedCount: completed,
		HasTodos:       len(todos) > 0,
		HasCompleted:   completed > 0,
		AllDone:        len(todos) > 0 && active == 0,
		ItemWord:       word,
	}, nil
}

func (s *store) add(ctx context.Context, title string) error {
	title = strings.TrimSpace(title)
	if title == "" {
		return errors.New("todo title is empty")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO todos(title, completed) VALUES(?, 0)`, title)
	return err
}

// setTitle deletes the row when the new title is blank, matching TodoMVC.
func (s *store) setTitle(ctx context.Context, id int64, title string) error {
	title = strings.TrimSpace(title)
	if title == "" {
		return s.delete(ctx, id)
	}
	_, err := s.db.ExecContext(ctx, `UPDATE todos SET title = ? WHERE id = ?`, title, id)
	return err
}

func (s *store) toggle(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE todos SET completed = CASE completed WHEN 0 THEN 1 ELSE 0 END WHERE id = ?`, id)
	return err
}

func (s *store) setAllCompleted(ctx context.Context, completed bool) error {
	_, err := s.db.ExecContext(ctx, `UPDATE todos SET completed = ?`, completed)
	return err
}

func (s *store) delete(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM todos WHERE id = ?`, id)
	return err
}

func (s *store) clearCompleted(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM todos WHERE completed = 1`)
	return err
}

// procedures implements the Procedures interface declared in src/app.go. The
// generator produced RegisterProcedures, which adapts these methods to JSON
// RPC: arguments are decoded, context comes from the request, and a returned
// error becomes an RPC error.
//
// In the browser, an error from one of these methods ends up as TodoFailed,
// which Update stores in model.Failure. Procedures are never called directly
// from Update; they are always called inside a Cmd.
type procedures struct {
	store *store
}

func (p procedures) ListTodos(ctx context.Context) (app.TodoData, error) {
	return p.store.list(ctx)
}

func (p procedures) AddTodo(ctx context.Context, title string) error {
	return p.store.add(ctx, title)
}

func (p procedures) SetTodoTitle(ctx context.Context, args app.SetTodoTitleArgs) error {
	return p.store.setTitle(ctx, args.ID, args.Title)
}

func (p procedures) ToggleTodo(ctx context.Context, id int64) error {
	return p.store.toggle(ctx, id)
}

func (p procedures) SetAllCompleted(ctx context.Context, completed bool) error {
	return p.store.setAllCompleted(ctx, completed)
}

func (p procedures) DeleteTodo(ctx context.Context, id int64) error {
	return p.store.delete(ctx, id)
}

func (p procedures) ClearCompleted(ctx context.Context) error {
	return p.store.clearCompleted(ctx)
}

type registrar struct {
	procedures []gothic.Procedure
}

func (r *registrar) RegisterProcedure(p gothic.Procedure) {
	r.procedures = append(r.procedures, p)
}

func main() {
	path := os.Getenv("DB_PATH")
	if path == "" {
		path = ":memory:"
	}
	st, err := openStore(path)
	if err != nil {
		log.Fatal(err)
	}
	defer st.close()

	addr := ":8080"
	if port := os.Getenv("PORT"); port != "" {
		addr = ":" + port
	}

	reg := &registrar{}
	app.RegisterProcedures(reg, procedures{store: st})
	appState := gothic.NewAppFunc(func(r *http.Request) app.Model {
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
	mux.Handle("GET /{path...}", gothic.PageHandler(appState, gothic.Document{
		Title:  "Gothic TodoMVC",
		Styles: []string{"/style.css"},
	}))
	log.Fatal(http.ListenAndServe(addr, mux))
}
