package app

import (
	"context"

	"github.com/metruzanca/gothic"
	"github.com/metruzanca/gothic/html"
)

type Todo struct {
	ID        int64
	Title     string
	Completed bool
}

type TodoItemProps struct {
	Todo     Todo
	Filter   string
	Editing  bool
	EditText string
}

type TodoData struct {
	Todos          []Todo
	ActiveCount    int
	CompletedCount int
	HasTodos       bool
	HasCompleted   bool
	AllDone        bool
	ItemWord       string
}

type Model struct {
	Draft          string
	Todos          []Todo
	ActiveCount    int
	CompletedCount int
	HasTodos       bool
	HasCompleted   bool
	AllDone        bool
	ItemWord       string
	Filter         string
	EditingID      int64
	EditText       string
	Failure        string
}

func NewModel(data TodoData) Model {
	return NewModelAt(data, "/")
}

func NewModelAt(data TodoData, path string) Model {
	return Model{
		Todos:          data.Todos,
		ActiveCount:    data.ActiveCount,
		CompletedCount: data.CompletedCount,
		HasTodos:       data.HasTodos,
		HasCompleted:   data.HasCompleted,
		AllDone:        data.AllDone,
		ItemWord:       data.ItemWord,
		Filter:         filterForPath(path),
	}
}

func filterForPath(path string) string {
	switch path {
	case "/active":
		return "active"
	case "/completed":
		return "completed"
	default:
		return "all"
	}
}

type DraftChanged struct{ Text string }
type AddClicked struct{}
type ToggleClicked struct{ ID int64 }
type DeleteClicked struct{ ID int64 }
type ToggleAll struct{ Checked bool }
type ClearCompletedClicked struct{}
type StartEdit struct {
	ID   int64
	Text string
}
type EditChanged struct{ Text string }
type SaveEdit struct{ ID int64 }
type CancelEdit struct{ ID int64 }
type TodosLoaded struct{ Data TodoData }
type TodoFailed struct{ Message string }
type LocationChanged struct {
	Path  string
	Query string
	Hash  string
}

type SetTodoTitleArgs struct {
	ID    int64
	Title string
}

type Procedures interface {
	gothic.RPCService
	ListTodos(ctx context.Context) (TodoData, error)
	AddTodo(ctx context.Context, title string) error
	SetTodoTitle(ctx context.Context, args SetTodoTitleArgs) error
	ToggleTodo(ctx context.Context, id int64) error
	SetAllCompleted(ctx context.Context, completed bool) error
	DeleteTodo(ctx context.Context, id int64) error
	ClearCompleted(ctx context.Context) error
}

func (m Model) Init() gothic.Cmd {
	return loadTodos
}

func (m Model) Update(msg gothic.Msg) (gothic.Model, gothic.Cmd) {
	switch msg := msg.(type) {
	case LocationChanged:
		switch msg.Path {
		case "/active":
			m.Filter = "active"
		case "/completed":
			m.Filter = "completed"
		default:
			m.Filter = "all"
		}
	case DraftChanged:
		m.Draft = msg.Text
	case AddClicked:
		title := m.Draft
		if title == "" {
			return m, nil
		}
		m.Draft = ""
		return m, func() gothic.Msg {
			err := AddTodo(title)
			if err != nil {
				return TodoFailed{Message: err.Error()}
			}
			return loadTodos()
		}
	case ToggleClicked:
		id := msg.ID
		return m, func() gothic.Msg {
			err := ToggleTodo(id)
			if err != nil {
				return TodoFailed{Message: err.Error()}
			}
			return loadTodos()
		}
	case ToggleAll:
		checked := msg.Checked
		return m, func() gothic.Msg {
			err := SetAllCompleted(checked)
			if err != nil {
				return TodoFailed{Message: err.Error()}
			}
			return loadTodos()
		}
	case ClearCompletedClicked:
		return m, func() gothic.Msg {
			err := ClearCompleted()
			if err != nil {
				return TodoFailed{Message: err.Error()}
			}
			return loadTodos()
		}
	case DeleteClicked:
		id := msg.ID
		return m, func() gothic.Msg {
			err := DeleteTodo(id)
			if err != nil {
				return TodoFailed{Message: err.Error()}
			}
			return loadTodos()
		}
	case StartEdit:
		m.EditingID = msg.ID
		m.EditText = msg.Text
	case EditChanged:
		m.EditText = msg.Text
	case SaveEdit:
		if m.EditingID != msg.ID {
			return m, nil
		}
		id := msg.ID
		title := m.EditText
		m.EditingID = 0
		m.EditText = ""
		if title == "" {
			return m, func() gothic.Msg {
				err := DeleteTodo(id)
				if err != nil {
					return TodoFailed{Message: err.Error()}
				}
				return loadTodos()
			}
		}
		return m, func() gothic.Msg {
			err := SetTodoTitle(SetTodoTitleArgs{ID: id, Title: title})
			if err != nil {
				return TodoFailed{Message: err.Error()}
			}
			return loadTodos()
		}
	case CancelEdit:
		m.EditingID = 0
		m.EditText = ""
	case TodosLoaded:
		m.Todos = msg.Data.Todos
		m.ActiveCount = msg.Data.ActiveCount
		m.CompletedCount = msg.Data.CompletedCount
		m.HasTodos = msg.Data.HasTodos
		m.HasCompleted = msg.Data.HasCompleted
		m.AllDone = msg.Data.AllDone
		m.ItemWord = msg.Data.ItemWord
		m.Failure = ""
	case TodoFailed:
		m.Failure = msg.Message
	}
	return m, nil
}

func loadTodos() gothic.Msg {
	data, err := ListTodos()
	if err != nil {
		return TodoFailed{Message: err.Error()}
	}
	return TodosLoaded{Data: data}
}

func (m Model) View() gothic.Component {
	return App(m)
}

func App(model Model) gothic.Component {
	return html.Section(
		html.Attrs{html.Class("todoapp")},
		html.Header(
			html.Attrs{html.Class("header")},
			html.H1(nil, html.Static("todos")),
			html.Input(html.Attrs{
				html.Class("new-todo"),
				html.Attr("placeholder", "What needs to be done?"),
				html.Attr("autofocus", ""),
				html.Value(model.Draft),
				html.OnInput(func(e gothic.Event) gothic.Msg {
					return DraftChanged{Text: e.TargetValue()}
				}),
				html.OnEnter(AddClicked{}),
			}),
			html.If(model.Failure != "",
				html.P(html.Attrs{html.Class("error")}, html.Text(model.Failure)),
			),
		),
		html.If(!model.HasTodos,
			html.P(html.Attrs{html.Class("empty-state")}, html.Static("No todos yet. Add one above.")),
		),
		html.Section(
			html.Attrs{
				html.Attr("id", "main"),
				html.Class("main"),
				html.ClassIf(!model.HasTodos, "hidden"),
			},
			html.Input(html.Attrs{
				html.Attr("id", "toggle-all"),
				html.Class("toggle-all"),
				html.Attr("type", "checkbox"),
				html.Checked(model.AllDone),
				html.OnChange(func(e gothic.Event) gothic.Msg {
					return ToggleAll{Checked: e.TargetChecked()}
				}),
			}),
			html.Label(html.Attrs{html.Attr("for", "toggle-all")}, html.Static("Mark all as complete")),
			html.Ul(
				html.Attrs{html.Class("todo-list")},
				html.For(model.Todos, func(todo Todo, i int) gothic.Component {
					return html.Keyed(todo.ID, TodoItem(TodoItemProps{
						Todo:     todo,
						Filter:   model.Filter,
						Editing:  todo.ID == model.EditingID,
						EditText: model.EditText,
					}))
				}),
			),
		),
		html.Footer(
			html.Attrs{
				html.Attr("id", "footer"),
				html.Class("footer"),
				html.ClassIf(!model.HasTodos, "hidden"),
			},
			html.Span(
				html.Attrs{html.Class("todo-count")},
				html.Strong(nil, html.Text(model.ActiveCount)),
				html.Static(" "),
				html.Text(model.ItemWord),
				html.Static(" left"),
			),
			html.Ul(
				html.Attrs{html.Class("filters")},
				html.Li(nil, html.A(html.Attrs{
					html.ClassIf(model.Filter == "all", "selected"),
					html.Attr("href", "/"),
					html.Route(),
				}, html.Static("All"))),
				html.Li(nil, html.A(html.Attrs{
					html.ClassIf(model.Filter == "active", "selected"),
					html.Attr("href", "/active"),
					html.Route(),
				}, html.Static("Active"))),
				html.Li(nil, html.A(html.Attrs{
					html.ClassIf(model.Filter == "completed", "selected"),
					html.Attr("href", "/completed"),
					html.Route(),
				}, html.Static("Completed"))),
			),
			html.Button(
				html.Attrs{
					html.Class("clear-completed"),
					html.ClassIf(!model.HasCompleted, "hidden"),
					html.OnClick(ClearCompletedClicked{}),
				},
				html.Static("Clear completed"),
			),
		),
	)
}
