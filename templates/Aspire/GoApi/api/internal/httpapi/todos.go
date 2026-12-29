package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"

	"example.com/goapi/internal/db"
)

// TodoServer implements the generated StrictServerInterface.
// Request bodies are already validated against openapi.yaml by the
// validation middleware before these methods run.
type TodoServer struct {
	queries db.Querier
}

var _ StrictServerInterface = (*TodoServer)(nil)

// NewTodoServer creates the todo handlers on top of the database queries.
func NewTodoServer(queries db.Querier) *TodoServer {
	return &TodoServer{queries: queries}
}

// ListTodos returns every todo.
func (s *TodoServer) ListTodos(ctx context.Context, _ ListTodosRequestObject) (ListTodosResponseObject, error) {
	rows, err := s.queries.ListTodos(ctx)
	if err != nil {
		return nil, fmt.Errorf("list todos: %w", err)
	}

	todos := make(ListTodos200JSONResponse, 0, len(rows))
	for _, row := range rows {
		todos = append(todos, toAPITodo(row))
	}

	return todos, nil
}

// CreateTodo adds a todo.
func (s *TodoServer) CreateTodo(
	ctx context.Context,
	request CreateTodoRequestObject,
) (CreateTodoResponseObject, error) {
	row, err := s.queries.CreateTodo(ctx, request.Body.Title)
	if err != nil {
		return nil, fmt.Errorf("create todo: %w", err)
	}

	return CreateTodo201JSONResponse(toAPITodo(row)), nil
}

// GetTodo returns one todo, or 404 when it does not exist.
func (s *TodoServer) GetTodo(ctx context.Context, request GetTodoRequestObject) (GetTodoResponseObject, error) {
	row, err := s.queries.GetTodo(ctx, request.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return GetTodo404ApplicationProblemPlusJSONResponse{
			NotFoundApplicationProblemPlusJSONResponse: todoNotFound(ctx, request.ID),
		}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get todo %d: %w", request.ID, err)
	}

	return GetTodo200JSONResponse(toAPITodo(row)), nil
}

// UpdateTodo replaces a todo's title and completion state.
func (s *TodoServer) UpdateTodo(
	ctx context.Context,
	request UpdateTodoRequestObject,
) (UpdateTodoResponseObject, error) {
	row, err := s.queries.UpdateTodo(ctx, db.UpdateTodoParams{
		ID:        request.ID,
		Title:     request.Body.Title,
		Completed: request.Body.Completed,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return UpdateTodo404ApplicationProblemPlusJSONResponse{
			NotFoundApplicationProblemPlusJSONResponse: todoNotFound(ctx, request.ID),
		}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("update todo %d: %w", request.ID, err)
	}

	return UpdateTodo200JSONResponse(toAPITodo(row)), nil
}

// DeleteTodo removes a todo.
func (s *TodoServer) DeleteTodo(
	ctx context.Context,
	request DeleteTodoRequestObject,
) (DeleteTodoResponseObject, error) {
	deleted, err := s.queries.DeleteTodo(ctx, request.ID)
	if err != nil {
		return nil, fmt.Errorf("delete todo %d: %w", request.ID, err)
	}
	if deleted == 0 {
		return DeleteTodo404ApplicationProblemPlusJSONResponse{
			NotFoundApplicationProblemPlusJSONResponse: todoNotFound(ctx, request.ID),
		}, nil
	}

	return DeleteTodo204Response{}, nil
}

func todoNotFound(ctx context.Context, id int64) NotFoundApplicationProblemPlusJSONResponse {
	return NotFoundApplicationProblemPlusJSONResponse(
		newProblem(ctx, http.StatusNotFound, fmt.Sprintf("Todo %d was not found.", id)))
}

func toAPITodo(row db.Todo) Todo {
	return Todo{
		ID:        row.ID,
		Title:     row.Title,
		Completed: row.Completed,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}
