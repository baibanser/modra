package database

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/baibanser/modra/database/raw"
)

type sqlBuilder struct {
	b    strings.Builder
	args []any
	n    int
}

func (b *sqlBuilder) write(s string) { b.b.WriteString(s) }

func (b *sqlBuilder) placeholder(value any) string {
	b.args = append(b.args, value)
	b.n++
	return "$" + strconv.Itoa(b.n)
}

func (b *sqlBuilder) raw(stmt raw.Statement) error {
	sql, args, err := rebind(stmt.Query, stmt.Args, b.n)
	if err != nil {
		return err
	}
	b.n += len(args)
	b.b.WriteString(sql)
	b.args = append(b.args, args...)
	return nil
}

func buildSelect(q *Query) (string, []any, error) {
	if q.err != nil {
		return "", nil, q.err
	}

	b := &sqlBuilder{}
	b.write("SELECT ")
	if err := writeSelectList(b, q); err != nil {
		return "", nil, err
	}
	if err := writeFrom(b, q); err != nil {
		return "", nil, err
	}
	if err := writeWhere(b, q.wheres); err != nil {
		return "", nil, err
	}
	if err := writeGroupHaving(b, q.groups, q.havings); err != nil {
		return "", nil, err
	}
	if err := writeOrder(b, q.orders); err != nil {
		return "", nil, err
	}
	writeLimitOffset(b, q.limit, q.offset)
	return b.b.String(), b.args, nil
}

func writeSelectList(b *sqlBuilder, q *Query) error {
	if len(q.selects) == 0 && len(q.rawSelects) == 0 {
		b.write("*")
		return nil
	}
	first := true
	for _, col := range q.selects {
		quoted, err := quoteIdent(col, true)
		if err != nil {
			return err
		}
		if !first {
			b.write(", ")
		}
		b.write(quoted)
		first = false
	}
	for _, expr := range q.rawSelects {
		if !first {
			b.write(", ")
		}
		if err := b.raw(expr); err != nil {
			return err
		}
		first = false
	}
	return nil
}

func writeFrom(b *sqlBuilder, q *Query) error {
	table, err := quoteIdent(q.table, false)
	if err != nil {
		return err
	}
	b.write(" FROM ")
	b.write(table)
	for _, j := range q.joins {
		jt, err := quoteIdent(j.table, false)
		if err != nil {
			return err
		}
		b.write(" ")
		b.write(j.kind)
		b.write(" ")
		b.write(jt)
		b.write(" ON ")
		if err := b.raw(j.on); err != nil {
			return err
		}
	}
	return nil
}

func writeWhere(b *sqlBuilder, wheres []where) error {
	if len(wheres) == 0 {
		return nil
	}
	b.write(" WHERE ")
	start := 0
	firstGroup := true
	for i := 1; i <= len(wheres); i++ {
		if i < len(wheres) && wheres[i].or {
			continue
		}
		if !firstGroup {
			b.write(" AND ")
		}
		if err := writeWhereGroup(b, wheres[start:i]); err != nil {
			return err
		}
		firstGroup = false
		start = i
	}
	return nil
}

func writeWhereGroup(b *sqlBuilder, group []where) error {
	if len(group) == 1 {
		return writeWhereItem(b, group[0])
	}
	b.write("(")
	for i, w := range group {
		if i > 0 {
			if w.or {
				b.write(" OR ")
			} else {
				b.write(" AND ")
			}
		}
		if err := writeWhereItem(b, w); err != nil {
			return err
		}
	}
	b.write(")")
	return nil
}

func writeWhereItem(b *sqlBuilder, w where) error {
	if w.kind == whereRaw {
		return b.raw(w.raw)
	}

	col, err := quoteIdent(w.column, false)
	if err != nil {
		return err
	}

	switch w.kind {
	case whereEq:
		b.write(col)
		b.write(" = ")
		b.write(b.placeholder(w.value))
	case whereOp:
		b.write(col)
		b.write(" ")
		b.write(string(w.op))
		b.write(" ")
		b.write(b.placeholder(w.value))
	case whereIn, whereNotIn:
		if len(w.values) == 0 {
			return ErrEmptyIn
		}
		b.write(col)
		if w.kind == whereIn {
			b.write(" IN (")
		} else {
			b.write(" NOT IN (")
		}
		for i, v := range w.values {
			if i > 0 {
				b.write(", ")
			}
			b.write(b.placeholder(v))
		}
		b.write(")")
	case whereNull:
		b.write(col)
		b.write(" IS NULL")
	case whereNotNull:
		b.write(col)
		b.write(" IS NOT NULL")
	case whereBetween:
		b.write(col)
		b.write(" BETWEEN ")
		b.write(b.placeholder(w.from))
		b.write(" AND ")
		b.write(b.placeholder(w.to))
	case whereLike:
		b.write(col)
		b.write(" LIKE ")
		b.write(b.placeholder(w.value))
	case whereILike:
		b.write(col)
		b.write(" ILIKE ")
		b.write(b.placeholder(w.value))
	default:
		return fmt.Errorf("database: unknown where kind")
	}
	return nil
}

func writeGroupHaving(b *sqlBuilder, groups []string, havings []raw.Statement) error {
	if len(groups) > 0 {
		b.write(" GROUP BY ")
		for i, col := range groups {
			quoted, err := quoteIdent(col, false)
			if err != nil {
				return err
			}
			if i > 0 {
				b.write(", ")
			}
			b.write(quoted)
		}
	}
	if len(havings) > 0 {
		b.write(" HAVING ")
		for i, expr := range havings {
			if i > 0 {
				b.write(" AND ")
			}
			if err := b.raw(expr); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeOrder(b *sqlBuilder, orders []orderItem) error {
	if len(orders) == 0 {
		return nil
	}
	b.write(" ORDER BY ")
	for i, o := range orders {
		if i > 0 {
			b.write(", ")
		}
		if o.raw != nil {
			b.write(o.raw.Expr)
			continue
		}
		col, err := quoteIdent(o.column, false)
		if err != nil {
			return err
		}
		b.write(col)
		b.write(" ")
		b.write(string(o.dir))
	}
	return nil
}

func writeLimitOffset(b *sqlBuilder, limit, offset int) {
	if limit > 0 {
		b.write(" LIMIT ")
		b.write(b.placeholder(limit))
	}
	if offset > 0 {
		b.write(" OFFSET ")
		b.write(b.placeholder(offset))
	}
}

func buildCount(q *Query) (string, []any, error) {
	if q.err != nil {
		return "", nil, q.err
	}
	b := &sqlBuilder{}
	if len(q.groups) > 0 || len(q.havings) > 0 {
		b.write("SELECT COUNT(*) FROM (SELECT 1")
		if err := writeFrom(b, q); err != nil {
			return "", nil, err
		}
		if err := writeWhere(b, q.wheres); err != nil {
			return "", nil, err
		}
		if err := writeGroupHaving(b, q.groups, q.havings); err != nil {
			return "", nil, err
		}
		b.write(`) AS "modra_count"`)
	} else {
		b.write("SELECT COUNT(*)")
		if err := writeFrom(b, q); err != nil {
			return "", nil, err
		}
		if err := writeWhere(b, q.wheres); err != nil {
			return "", nil, err
		}
	}
	return b.b.String(), b.args, nil
}

func buildExists(q *Query) (string, []any, error) {
	if q.err != nil {
		return "", nil, q.err
	}
	b := &sqlBuilder{}
	b.write("SELECT EXISTS(SELECT 1")
	if err := writeFrom(b, q); err != nil {
		return "", nil, err
	}
	if err := writeWhere(b, q.wheres); err != nil {
		return "", nil, err
	}
	if err := writeGroupHaving(b, q.groups, q.havings); err != nil {
		return "", nil, err
	}
	b.write(" LIMIT 1)")
	return b.b.String(), b.args, nil
}

func buildInsert(q *Query, values map[string]any, returningColumn string) (string, []any, error) {
	if q.err != nil {
		return "", nil, q.err
	}
	if len(values) == 0 {
		return "", nil, fmt.Errorf("database: empty insert values")
	}
	keys := sortedKeys(values)
	for _, k := range keys {
		if err := validateIdent(k, false); err != nil {
			return "", nil, err
		}
	}
	table, err := quoteIdent(q.table, false)
	if err != nil {
		return "", nil, err
	}

	b := &sqlBuilder{}
	b.write("INSERT INTO ")
	b.write(table)
	b.write(" (")
	for i, k := range keys {
		quoted, err := quoteIdent(k, false)
		if err != nil {
			return "", nil, err
		}
		if i > 0 {
			b.write(", ")
		}
		b.write(quoted)
	}
	b.write(") VALUES (")
	for i, k := range keys {
		if i > 0 {
			b.write(", ")
		}
		b.write(b.placeholder(values[k]))
	}
	b.write(")")
	if returningColumn != "" {
		col, err := quoteIdent(returningColumn, false)
		if err != nil {
			return "", nil, err
		}
		b.write(" RETURNING ")
		b.write(col)
	}
	return b.b.String(), b.args, nil
}

func buildInsertMany(q *Query, columns []string, rows [][]any) (string, []any, error) {
	if q.err != nil {
		return "", nil, q.err
	}
	if len(columns) == 0 || len(rows) == 0 {
		return "", nil, fmt.Errorf("database: empty insert")
	}
	for _, col := range columns {
		if err := validateIdent(col, false); err != nil {
			return "", nil, err
		}
	}
	for i, row := range rows {
		if len(row) != len(columns) {
			return "", nil, fmt.Errorf("database: row %d has %d value(s), want %d", i, len(row), len(columns))
		}
	}
	table, err := quoteIdent(q.table, false)
	if err != nil {
		return "", nil, err
	}

	b := &sqlBuilder{}
	b.write("INSERT INTO ")
	b.write(table)
	b.write(" (")
	for i, col := range columns {
		quoted, err := quoteIdent(col, false)
		if err != nil {
			return "", nil, err
		}
		if i > 0 {
			b.write(", ")
		}
		b.write(quoted)
	}
	b.write(") VALUES ")
	for i, row := range rows {
		if i > 0 {
			b.write(", ")
		}
		b.write("(")
		for j, v := range row {
			if j > 0 {
				b.write(", ")
			}
			b.write(b.placeholder(v))
		}
		b.write(")")
	}
	return b.b.String(), b.args, nil
}

func buildUpdate(q *Query, values map[string]any) (string, []any, error) {
	if q.err != nil {
		return "", nil, q.err
	}
	if len(values) == 0 {
		return "", nil, fmt.Errorf("database: empty update values")
	}
	if len(q.wheres) == 0 && !q.allowFull {
		return "", nil, ErrNoWhere
	}
	keys := sortedKeys(values)
	for _, k := range keys {
		if err := validateIdent(k, false); err != nil {
			return "", nil, err
		}
	}
	table, err := quoteIdent(q.table, false)
	if err != nil {
		return "", nil, err
	}

	b := &sqlBuilder{}
	b.write("UPDATE ")
	b.write(table)
	b.write(" SET ")
	for i, k := range keys {
		quoted, err := quoteIdent(k, false)
		if err != nil {
			return "", nil, err
		}
		if i > 0 {
			b.write(", ")
		}
		b.write(quoted)
		b.write(" = ")
		b.write(b.placeholder(values[k]))
	}
	if err := writeWhere(b, q.wheres); err != nil {
		return "", nil, err
	}
	return b.b.String(), b.args, nil
}

func buildDelete(q *Query) (string, []any, error) {
	if q.err != nil {
		return "", nil, q.err
	}
	if len(q.wheres) == 0 && !q.allowFull {
		return "", nil, ErrNoWhere
	}
	table, err := quoteIdent(q.table, false)
	if err != nil {
		return "", nil, err
	}

	b := &sqlBuilder{}
	b.write("DELETE FROM ")
	b.write(table)
	if err := writeWhere(b, q.wheres); err != nil {
		return "", nil, err
	}
	return b.b.String(), b.args, nil
}
