package app

import (
	"github.com/metruzanca/gothic"
	"github.com/metruzanca/gothic/html"
)

func TodoItem(props TodoItemProps) gothic.Component {
	return html.Li(
		html.Attrs{
			html.ClassIf(props.Todo.Completed, "completed"),
			html.ClassIf(props.Editing, "editing"),
			html.ClassIf((props.Filter == "active" && props.Todo.Completed) || (props.Filter == "completed" && !props.Todo.Completed), "hidden"),
		},
		html.If(props.Editing,
			html.Input(html.Attrs{
				html.Class("edit"),
				html.Value(props.EditText),
				html.Focus(props.Editing),
				html.OnInput(func(e gothic.Event) gothic.Msg {
					return EditChanged{Text: e.TargetValue()}
				}),
				html.OnBlur(SaveEdit{ID: props.Todo.ID}),
				html.OnEnter(SaveEdit{ID: props.Todo.ID}),
				html.OnEscape(CancelEdit{ID: props.Todo.ID}),
			}),
			html.Div(
				html.Attrs{html.Class("view")},
				html.Input(html.Attrs{
					html.Class("toggle"),
					html.Attr("type", "checkbox"),
					html.Checked(props.Todo.Completed),
					html.OnChange(func(e gothic.Event) gothic.Msg {
						return ToggleClicked{ID: props.Todo.ID}
					}),
				}),
				html.Label(
					html.Attrs{html.OnDblClick(StartEdit{ID: props.Todo.ID, Text: props.Todo.Title})},
					html.Text(props.Todo.Title),
				),
				html.Button(
					html.Attrs{
						html.Class("destroy"),
						html.OnClick(DeleteClicked{ID: props.Todo.ID}),
					},
				),
			),
		),
	)
}
