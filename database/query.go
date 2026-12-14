package database

import (
	"context"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/modra-framework/modra/database/raw"
)

// Op is a whitelisted comparison operator.
type Op string

const (
	OpEq    Op = "="
	OpNe    Op = "<>"
	OpGt    Op = ">"
	OpGte   Op = ">="
	OpLt    Op = "<"
	OpLte   Op = "<="
	OpLike  Op = "LIKE"
	OpILike Op = "ILIKE"
)

// Direction is an ORDER BY direction.
type Direction string

const (
	Asc  Direction = "ASC"
	Desc Direction = "DESC"
)

// PageMeta describes a paginated result.
type PageMeta struct {
	Page  int
	Size  int
	Pages int
	Total int64
}

type executor interface {
	Query(ctx context.Context, sql string, args ...any) (Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type whereKind int

const (
	whereEq whereKind = iota
	whereOp
	whereIn
	whereNotIn
	whereNull
	whereNotNull
	whereBetween
	whereLike
	whereILike
	whereRaw
)

type where struct {
	kind   whereKind
	column string
	op     Op
	value  any
	values []any
	from   any
	to     any
	raw    raw.Statement
	or     bool
}

type join struct {
	kind  string
	table string
	on    raw.Statement
}

type orderItem struct {
	column string
	dir    Direction
	raw    *raw.OrderExpr
}

// Query is an immutable PostgreSQL query builder.
type Query struct {
	exec executor

	table      string
	selects    []string
	rawSelects []raw.Statement
	wheres     []where
	joins      []join
	groups     []string
	havings    []raw.Statement
	orders     []orderItem
	limit      int
	offset     int
	allowFull  bool
	err        error
}

func newQuery(exec executor, table string) *Query {
	q := &Query{exec: exec, table: table}
	if err := validateIdent(table, false); err != nil {
		q.setErr(err)
	}
	return q
}

func (q *Query) clone() *Query {
	n := *q
	n.selects = append([]string{}, q.selects...)
	n.rawSelects = append([]raw.Statement{}, q.rawSelects...)
	n.wheres = append([]where{}, q.wheres...)
	n.joins = append([]join{}, q.joins...)
	n.groups = append([]string{}, q.groups...)
	n.havings = append([]raw.Statement{}, q.havings...)
	n.orders = append([]orderItem{}, q.orders...)
	return &n
}

func (q *Query) setErr(err error) {
	if q.err == nil {
		q.err = err
	}
}

// Err returns the first construction error.
func (q *Query) Err() error { return q.err }

// Select sets the selected columns. "*" and "table.*" are allowed.
func (q *Query) Select(columns ...string) *Query {
	n := q.clone()
	if n.err != nil {
		return n
	}
	if len(columns) == 0 {
		n.setErr(fmt.Errorf("database: empty select list"))
		return n
	}
	for _, col := range columns {
		if err := validateIdent(col, true); err != nil {
			n.setErr(err)
			return n
		}
	}
	n.selects = append(n.selects, columns...)
	return n
}

// SelectRaw appends a raw select expression.
func (q *Query) SelectRaw(expr raw.Statement) *Query {
	n := q.clone()
	if n.err != nil {
		return n
	}
	n.rawSelects = append(n.rawSelects, expr)
	return n
}

func (q *Query) addWhere(w where) *Query {
	n := q.clone()
	if n.err != nil {
		return n
	}
	if w.kind != whereRaw {
		if err := validateIdent(w.column, false); err != nil {
			n.setErr(err)
			return n
		}
	}
	n.wheres = append(n.wheres, w)
	return n
}

// WhereEq adds an equality condition.
func (q *Query) WhereEq(column string, value any) *Query {
	return q.addWhere(where{kind: whereEq, column: column, value: value})
}

// WhereOp adds a comparison condition with a whitelisted operator.
func (q *Query) WhereOp(column string, op Op, value any) *Query {
	n := q.clone()
	if n.err != nil {
		return n
	}
	if !validOp(op) {
		n.setErr(fmt.Errorf("database: invalid operator %q", op))
		return n
	}
	return q.addWhere(where{kind: whereOp, column: column, op: op, value: value})
}

// WhereIn adds an IN condition. An empty list is an error.
func (q *Query) WhereIn(column string, values ...any) *Query {
	if len(values) == 0 {
		n := q.clone()
		n.setErr(ErrEmptyIn)
		return n
	}
	return q.addWhere(where{kind: whereIn, column: column, values: values})
}

// WhereNotIn adds a NOT IN condition. An empty list is an error.
func (q *Query) WhereNotIn(column string, values ...any) *Query {
	if len(values) == 0 {
		n := q.clone()
		n.setErr(ErrEmptyIn)
		return n
	}
	return q.addWhere(where{kind: whereNotIn, column: column, values: values})
}

// WhereNull adds IS NULL.
func (q *Query) WhereNull(column string) *Query {
	return q.addWhere(where{kind: whereNull, column: column})
}

// WhereNotNull adds IS NOT NULL.
func (q *Query) WhereNotNull(column string) *Query {
	return q.addWhere(where{kind: whereNotNull, column: column})
}

// WhereBetween adds BETWEEN.
func (q *Query) WhereBetween(column string, from, to any) *Query {
	return q.addWhere(where{kind: whereBetween, column: column, from: from, to: to})
}

// WhereLike adds LIKE.
func (q *Query) WhereLike(column, pattern string) *Query {
	return q.addWhere(where{kind: whereLike, column: column, value: pattern})
}

// WhereILike adds ILIKE.
func (q *Query) WhereILike(column, pattern string) *Query {
	return q.addWhere(where{kind: whereILike, column: column, value: pattern})
}

// WhereRaw adds a raw condition.
func (q *Query) WhereRaw(cond raw.Statement) *Query {
	return q.addWhere(where{kind: whereRaw, raw: cond})
}

func (q *Query) orWhere(w where) *Query {
	w.or = true
	return q.addWhere(w)
}

// OrWhereEq adds OR equality.
func (q *Query) OrWhereEq(column string, value any) *Query {
	return q.orWhere(where{kind: whereEq, column: column, value: value})
}

// OrWhereOp adds OR comparison.
func (q *Query) OrWhereOp(column string, op Op, value any) *Query {
	n := q.clone()
	if n.err != nil {
		return n
	}
	if !validOp(op) {
		n.setErr(fmt.Errorf("database: invalid operator %q", op))
		return n
	}
	return q.orWhere(where{kind: whereOp, column: column, op: op, value: value})
}

// OrWhereNull adds OR IS NULL.
func (q *Query) OrWhereNull(column string) *Query {
	return q.orWhere(where{kind: whereNull, column: column})
}

// OrWhereRaw adds OR raw.
func (q *Query) OrWhereRaw(cond raw.Statement) *Query {
	return q.orWhere(where{kind: whereRaw, raw: cond})
}

func (q *Query) addJoin(kind, table string, on raw.Statement) *Query {
	n := q.clone()
	if n.err != nil {
		return n
	}
	if err := validateIdent(table, false); err != nil {
		n.setErr(err)
		return n
	}
	n.joins = append(n.joins, join{kind: kind, table: table, on: on})
	return n
}

// Join adds INNER JOIN.
func (q *Query) Join(table string, on raw.Statement) *Query {
	return q.addJoin("JOIN", table, on)
}

// LeftJoin adds LEFT JOIN.
func (q *Query) LeftJoin(table string, on raw.Statement) *Query {
	return q.addJoin("LEFT JOIN", table, on)
}

// RightJoin adds RIGHT JOIN.
func (q *Query) RightJoin(table string, on raw.Statement) *Query {
	return q.addJoin("RIGHT JOIN", table, on)
}

// InnerJoin adds INNER JOIN.
func (q *Query) InnerJoin(table string, on raw.Statement) *Query {
	return q.addJoin("INNER JOIN", table, on)
}

// GroupBy adds GROUP BY columns.
func (q *Query) GroupBy(columns ...string) *Query {
	n := q.clone()
	if n.err != nil {
		return n
	}
	if len(columns) == 0 {
		n.setErr(fmt.Errorf("database: empty group by"))
		return n
	}
	for _, col := range columns {
		if err := validateIdent(col, false); err != nil {
			n.setErr(err)
			return n
		}
	}
	n.groups = append(n.groups, columns...)
	return n
}

// Having adds a raw HAVING condition.
func (q *Query) Having(cond raw.Statement) *Query {
	n := q.clone()
	if n.err != nil {
		return n
	}
	n.havings = append(n.havings, cond)
	return n
}

// OrderBy adds ORDER BY column direction.
func (q *Query) OrderBy(column string, dir Direction) *Query {
	n := q.clone()
	if n.err != nil {
		return n
	}
	if err := validateIdent(column, false); err != nil {
		n.setErr(err)
		return n
	}
	if dir != Asc && dir != Desc {
		n.setErr(fmt.Errorf("database: invalid order direction %q", dir))
		return n
	}
	n.orders = append(n.orders, orderItem{column: column, dir: dir})
	return n
}

// OrderByRaw adds a trusted raw ORDER BY expression.
func (q *Query) OrderByRaw(order raw.OrderExpr) *Query {
	n := q.clone()
	if n.err != nil {
		return n
	}
	o := order
	n.orders = append(n.orders, orderItem{raw: &o})
	return n
}

// Limit sets LIMIT.
func (q *Query) Limit(n int) *Query {
	next := q.clone()
	if next.err != nil {
		return next
	}
	if n < 0 {
		next.setErr(ErrInvalidPagination)
		return next
	}
	next.limit = n
	return next
}

// Offset sets OFFSET.
func (q *Query) Offset(n int) *Query {
	next := q.clone()
	if next.err != nil {
		return next
	}
	if n < 0 {
		next.setErr(ErrInvalidPagination)
		return next
	}
	next.offset = n
	return next
}

// AllowFullTable allows Update/Delete without a WHERE clause.
func (q *Query) AllowFullTable() *Query {
	n := q.clone()
	n.allowFull = true
	return n
}

// ToSQL builds the SELECT statement.
func (q *Query) ToSQL() (string, []any) {
	sql, args, err := buildSelect(q)
	if err != nil {
		return "", nil
	}
	return sql, args
}

// Rows executes the SELECT and returns rows.
func (q *Query) Rows(ctx context.Context) (Rows, error) {
	sql, args, err := buildSelect(q)
	if err != nil {
		return nil, err
	}
	return q.exec.Query(ctx, sql, args...)
}

// Scan executes the SELECT and scans all rows into dest.
func (q *Query) Scan(ctx context.Context, dest any) error {
	rows, err := q.Rows(ctx)
	if err != nil {
		return err
	}
	defer rows.Close()
	return scanRows(rows, dest)
}

// First executes the SELECT with LIMIT 1 and scans one row into dest.
func (q *Query) First(ctx context.Context, dest any) error {
	rows, err := q.Limit(1).Rows(ctx)
	if err != nil {
		return err
	}
	defer rows.Close()

	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return err
		}
		return ErrNoRows
	}
	if err := scanOne(rows, dest); err != nil {
		return err
	}
	return rows.Err()
}

// FindByID is First with an id equality condition.
func (q *Query) FindByID(ctx context.Context, id any, dest any) error {
	return q.WhereEq("id", id).First(ctx, dest)
}

// Paginate counts and scans a page.
func (q *Query) Paginate(ctx context.Context, page, size int, dest any) (*PageMeta, error) {
	if page < 1 || size < 1 {
		return nil, ErrInvalidPagination
	}
	total, err := q.Count(ctx)
	if err != nil {
		return nil, err
	}
	meta := &PageMeta{Page: page, Size: size, Total: total}
	if total > 0 {
		meta.Pages = int((total + int64(size) - 1) / int64(size))
	}
	if err := q.Limit(size).Offset((page-1)*size).Scan(ctx, dest); err != nil {
		return nil, err
	}
	return meta, nil
}

// Count returns the row count for the query conditions.
func (q *Query) Count(ctx context.Context) (int64, error) {
	sql, args, err := buildCount(q)
	if err != nil {
		return 0, err
	}
	var total int64
	if err := q.exec.QueryRow(ctx, sql, args...).Scan(&total); err != nil {
		return 0, err
	}
	return total, nil
}

// Exists reports whether the query matches at least one row.
func (q *Query) Exists(ctx context.Context) (bool, error) {
	sql, args, err := buildExists(q)
	if err != nil {
		return false, err
	}
	var exists bool
	if err := q.exec.QueryRow(ctx, sql, args...).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

// Insert inserts one row.
func (q *Query) Insert(ctx context.Context, values map[string]any) (pgconn.CommandTag, error) {
	sql, args, err := buildInsert(q, values, "")
	if err != nil {
		return pgconn.CommandTag{}, err
	}
	return q.exec.Exec(ctx, sql, args...)
}

// InsertGet inserts one row and scans a single RETURNING column into dest.
func (q *Query) InsertGet(ctx context.Context, values map[string]any, column string, dest any) error {
	sql, args, err := buildInsert(q, values, column)
	if err != nil {
		return err
	}
	return q.exec.QueryRow(ctx, sql, args...).Scan(dest)
}

// InsertMany inserts multiple rows with the given columns.
func (q *Query) InsertMany(ctx context.Context, columns []string, rows [][]any) (pgconn.CommandTag, error) {
	sql, args, err := buildInsertMany(q, columns, rows)
	if err != nil {
		return pgconn.CommandTag{}, err
	}
	return q.exec.Exec(ctx, sql, args...)
}

// InsertGetID inserts one row and returns its "id" column.
func (q *Query) InsertGetID(ctx context.Context, values map[string]any) (int64, error) {
	var id int64
	if err := q.InsertGet(ctx, values, "id", &id); err != nil {
		return 0, err
	}
	return id, nil
}

// Update updates rows. A WHERE clause or AllowFullTable is required.
func (q *Query) Update(ctx context.Context, values map[string]any) (pgconn.CommandTag, error) {
	sql, args, err := buildUpdate(q, values)
	if err != nil {
		return pgconn.CommandTag{}, err
	}
	return q.exec.Exec(ctx, sql, args...)
}

// Delete deletes rows. A WHERE clause or AllowFullTable is required.
func (q *Query) Delete(ctx context.Context) (pgconn.CommandTag, error) {
	sql, args, err := buildDelete(q)
	if err != nil {
		return pgconn.CommandTag{}, err
	}
	return q.exec.Exec(ctx, sql, args...)
}

func validOp(op Op) bool {
	switch op {
	case OpEq, OpNe, OpGt, OpGte, OpLt, OpLte, OpLike, OpILike:
		return true
	default:
		return false
	}
}

func sortedKeys(values map[string]any) []string {
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
