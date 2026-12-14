package orm

import (
	"context"
	"fmt"

	"github.com/modra-framework/modra/database"
	"github.com/modra-framework/modra/database/raw"
)

type querier interface {
	Table(name string) *database.Query
}

// Query is a typed model query.
type Query[T any] struct {
	exec     querier
	q        *database.Query
	meta     *meta
	preloads []string
	unscoped bool
	err      error
}

// Page is a typed page.
type Page[T any] struct {
	Items []T   `json:"items"`
	Page  int   `json:"page"`
	Size  int   `json:"size"`
	Pages int   `json:"pages"`
	Total int64 `json:"total"`
}

func newQuery[T any](exec querier, m *meta, err error) *Query[T] {
	q := &Query[T]{exec: exec, meta: m, err: err}
	if err == nil && exec != nil {
		q.q = exec.Table(m.table)
	}
	return q
}

func (q *Query[T]) clone() *Query[T] {
	n := *q
	n.preloads = append([]string{}, q.preloads...)
	return &n
}

func (q *Query[T]) setErr(err error) *Query[T] {
	if q.err == nil {
		q.err = err
	}
	return q
}

// Err returns the first construction error.
func (q *Query[T]) Err() error { return q.err }

func (q *Query[T]) apply(fn func(*database.Query) *database.Query) *Query[T] {
	n := q.clone()
	if n.err != nil {
		return n
	}
	n.q = fn(n.q)
	return n
}

// With eager-loads a relation by field name.
func (q *Query[T]) With(name string) *Query[T] {
	n := q.clone()
	if n.err != nil {
		return n
	}
	if _, ok := n.meta.relations[name]; !ok {
		return n.setErr(fmt.Errorf("%w: %s", ErrUnknownRelation, name))
	}
	n.preloads = append(n.preloads, name)
	return n
}

// Unscoped disables the soft-delete filter.
func (q *Query[T]) Unscoped() *Query[T] {
	n := q.clone()
	n.unscoped = true
	return n
}

// WithTrashed is an alias for Unscoped.
func (q *Query[T]) WithTrashed() *Query[T] { return q.Unscoped() }

func (q *Query[T]) scoped() *database.Query {
	if q.meta != nil && len(q.meta.deletedAt) > 0 && !q.unscoped {
		return q.q.WhereNull(q.meta.deletedCol)
	}
	return q.q
}

// Select sets selected columns.
func (q *Query[T]) Select(columns ...string) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.Select(columns...) })
}

// SelectRaw appends a raw select expression.
func (q *Query[T]) SelectRaw(expr raw.Statement) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.SelectRaw(expr) })
}

// WhereEq adds an equality condition.
func (q *Query[T]) WhereEq(column string, value any) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.WhereEq(column, value) })
}

// WhereOp adds a comparison condition.
func (q *Query[T]) WhereOp(column string, op database.Op, value any) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.WhereOp(column, op, value) })
}

// WhereIn adds an IN condition.
func (q *Query[T]) WhereIn(column string, values ...any) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.WhereIn(column, values...) })
}

// WhereNotIn adds a NOT IN condition.
func (q *Query[T]) WhereNotIn(column string, values ...any) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.WhereNotIn(column, values...) })
}

// WhereNull adds IS NULL.
func (q *Query[T]) WhereNull(column string) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.WhereNull(column) })
}

// WhereNotNull adds IS NOT NULL.
func (q *Query[T]) WhereNotNull(column string) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.WhereNotNull(column) })
}

// WhereBetween adds BETWEEN.
func (q *Query[T]) WhereBetween(column string, from, to any) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.WhereBetween(column, from, to) })
}

// WhereLike adds LIKE.
func (q *Query[T]) WhereLike(column, pattern string) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.WhereLike(column, pattern) })
}

// WhereILike adds ILIKE.
func (q *Query[T]) WhereILike(column, pattern string) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.WhereILike(column, pattern) })
}

// WhereRaw adds a raw condition.
func (q *Query[T]) WhereRaw(cond raw.Statement) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.WhereRaw(cond) })
}

// OrWhereEq adds OR equality.
func (q *Query[T]) OrWhereEq(column string, value any) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.OrWhereEq(column, value) })
}

// OrWhereOp adds OR comparison.
func (q *Query[T]) OrWhereOp(column string, op database.Op, value any) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.OrWhereOp(column, op, value) })
}

// OrWhereNull adds OR IS NULL.
func (q *Query[T]) OrWhereNull(column string) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.OrWhereNull(column) })
}

// OrWhereRaw adds OR raw.
func (q *Query[T]) OrWhereRaw(cond raw.Statement) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.OrWhereRaw(cond) })
}

// Join adds INNER JOIN.
func (q *Query[T]) Join(table string, on raw.Statement) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.Join(table, on) })
}

// LeftJoin adds LEFT JOIN.
func (q *Query[T]) LeftJoin(table string, on raw.Statement) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.LeftJoin(table, on) })
}

// RightJoin adds RIGHT JOIN.
func (q *Query[T]) RightJoin(table string, on raw.Statement) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.RightJoin(table, on) })
}

// InnerJoin adds INNER JOIN.
func (q *Query[T]) InnerJoin(table string, on raw.Statement) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.InnerJoin(table, on) })
}

// GroupBy adds GROUP BY columns.
func (q *Query[T]) GroupBy(columns ...string) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.GroupBy(columns...) })
}

// Having adds a raw HAVING condition.
func (q *Query[T]) Having(cond raw.Statement) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.Having(cond) })
}

// OrderBy adds ORDER BY.
func (q *Query[T]) OrderBy(column string, dir database.Direction) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.OrderBy(column, dir) })
}

// OrderByRaw adds a raw ORDER BY.
func (q *Query[T]) OrderByRaw(order raw.OrderExpr) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.OrderByRaw(order) })
}

// Limit sets LIMIT.
func (q *Query[T]) Limit(n int) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.Limit(n) })
}

// Offset sets OFFSET.
func (q *Query[T]) Offset(n int) *Query[T] {
	return q.apply(func(dq *database.Query) *database.Query { return dq.Offset(n) })
}

// Get scans all rows.
func (q *Query[T]) Get(ctx context.Context) ([]T, error) {
	if q.err != nil {
		return nil, q.err
	}
	items := make([]T, 0)
	if err := q.scoped().Scan(ctx, &items); err != nil {
		return nil, err
	}
	if err := q.preload(ctx, items); err != nil {
		return nil, err
	}
	return items, nil
}

// First scans one row.
func (q *Query[T]) First(ctx context.Context) (*T, error) {
	if q.err != nil {
		return nil, q.err
	}
	var item T
	if err := q.scoped().Limit(1).First(ctx, &item); err != nil {
		return nil, err
	}
	items := []T{item}
	if err := q.preload(ctx, items); err != nil {
		return nil, err
	}
	return &items[0], nil
}

// FindByID finds one row by primary key.
func (q *Query[T]) FindByID(ctx context.Context, id any) (*T, error) {
	if q.err != nil {
		return nil, q.err
	}
	if q.meta == nil {
		return nil, fmt.Errorf("%w: missing metadata", ErrInvalidModel)
	}
	return q.WhereEq(q.meta.primaryKey, id).First(ctx)
}

// Paginate counts and scans a page.
func (q *Query[T]) Paginate(ctx context.Context, page, size int) (*Page[T], error) {
	if q.err != nil {
		return nil, q.err
	}
	items := make([]T, 0)
	pm, err := q.scoped().Paginate(ctx, page, size, &items)
	if err != nil {
		return nil, err
	}
	if err := q.preload(ctx, items); err != nil {
		return nil, err
	}
	return &Page[T]{
		Items: items,
		Page:  pm.Page,
		Size:  pm.Size,
		Pages: pm.Pages,
		Total: pm.Total,
	}, nil
}

// Count returns the row count.
func (q *Query[T]) Count(ctx context.Context) (int64, error) {
	if q.err != nil {
		return 0, q.err
	}
	return q.scoped().Count(ctx)
}

// Exists reports whether any row matches.
func (q *Query[T]) Exists(ctx context.Context) (bool, error) {
	if q.err != nil {
		return false, q.err
	}
	return q.scoped().Exists(ctx)
}
