package orm

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"github.com/modra-framework/modra/database"
)

// Model is a typed model bound to a database or transaction.
type Model[T any] struct {
	exec querier
	meta *meta
	err  error
}

// NewModel derives metadata from T.
func NewModel[T any](db *database.DB) *Model[T] {
	if db == nil {
		return &Model[T]{err: fmt.Errorf("%w: nil database", ErrInvalidModel)}
	}
	m, err := metaFor[T]()
	return &Model[T]{exec: db, meta: m, err: err}
}

// Err returns the model construction error.
func (m *Model[T]) Err() error {
	if m == nil {
		return fmt.Errorf("%w: nil model", ErrInvalidModel)
	}
	return m.err
}

// Query returns a typed query.
func (m *Model[T]) Query() *Query[T] {
	if m == nil {
		return newQuery[T](nil, nil, fmt.Errorf("%w: nil model", ErrInvalidModel))
	}
	return newQuery[T](m.exec, m.meta, m.err)
}

// WithTx returns a model bound to a transaction.
func (m *Model[T]) WithTx(tx *database.Tx) *Model[T] {
	if m == nil {
		return &Model[T]{err: fmt.Errorf("%w: nil model", ErrInvalidModel)}
	}
	n := *m
	if tx == nil {
		n.err = fmt.Errorf("%w: nil transaction", ErrInvalidModel)
		return &n
	}
	n.exec = tx
	return &n
}

// Create inserts v, sets timestamps, and fills an auto/DB-generated primary key.
func (m *Model[T]) Create(ctx context.Context, v *T) error {
	if err := m.check(v); err != nil {
		return err
	}
	if err := callBeforeCreate(ctx, v); err != nil {
		return err
	}

	rv := reflect.ValueOf(v).Elem()
	setTimeField(rv, m.meta.createdAt)
	setTimeField(rv, m.meta.updatedAt)

	values := make(map[string]any, len(m.meta.columns))
	for _, col := range m.meta.columns {
		path := m.meta.fields[col]
		if equalPath(path, m.meta.pkIndex) || equalPath(path, m.meta.deletedAt) {
			continue
		}
		values[col] = fieldValue(rv, path)
	}

	pkField := rv.FieldByIndex(m.meta.pkIndex)
	if pkField.IsZero() {
		switch pkField.Kind() {
		case reflect.Int, reflect.Int32, reflect.Int64, reflect.String:
			if err := m.exec.Table(m.meta.table).InsertGet(ctx, values, m.meta.primaryKey, pkField.Addr().Interface()); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%w: primary key %s", ErrUnsupported, pkField.Type())
		}
	} else {
		values[m.meta.primaryKey] = pkField.Interface()
		if _, err := m.exec.Table(m.meta.table).Insert(ctx, values); err != nil {
			return err
		}
	}
	return callAfterCreate(ctx, v)
}

// Save updates all non-primary-key, non-createdAt columns.
func (m *Model[T]) Save(ctx context.Context, v *T) error {
	if err := m.check(v); err != nil {
		return err
	}

	rv := reflect.ValueOf(v).Elem()
	pkField := rv.FieldByIndex(m.meta.pkIndex)
	if pkField.IsZero() {
		return fmt.Errorf("%w: %s", ErrMissingPrimaryKey, m.meta.primaryKey)
	}
	if err := callBeforeUpdate(ctx, v); err != nil {
		return err
	}
	setTimeField(rv, m.meta.updatedAt)

	values := make(map[string]any, len(m.meta.columns))
	for _, col := range m.meta.columns {
		path := m.meta.fields[col]
		if equalPath(path, m.meta.pkIndex) || equalPath(path, m.meta.createdAt) || equalPath(path, m.meta.deletedAt) {
			continue
		}
		values[col] = fieldValue(rv, path)
	}
	tag, err := m.exec.Table(m.meta.table).
		WhereEq(m.meta.primaryKey, pkField.Interface()).
		Update(ctx, values)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return database.ErrNoRows
	}
	return callAfterUpdate(ctx, v)
}

// Delete deletes or soft-deletes one row by primary key.
func (m *Model[T]) Delete(ctx context.Context, id any) error {
	if err := m.checkMeta(); err != nil {
		return err
	}
	return m.deleteByID(ctx, id)
}

// DeleteModel runs delete hooks and deletes/soft-deletes v.
func (m *Model[T]) DeleteModel(ctx context.Context, v *T) error {
	if err := m.check(v); err != nil {
		return err
	}
	rv := reflect.ValueOf(v).Elem()
	pkField := rv.FieldByIndex(m.meta.pkIndex)
	if pkField.IsZero() {
		return fmt.Errorf("%w: %s", ErrMissingPrimaryKey, m.meta.primaryKey)
	}
	if err := callBeforeDelete(ctx, v); err != nil {
		return err
	}
	if err := m.deleteByID(ctx, pkField.Interface()); err != nil {
		return err
	}
	return callAfterDelete(ctx, v)
}

func (m *Model[T]) deleteByID(ctx context.Context, id any) error {
	if id == nil {
		return fmt.Errorf("%w: %s", ErrMissingPrimaryKey, m.meta.primaryKey)
	}
	var tag pgconnTag
	var err error
	if len(m.meta.deletedAt) > 0 {
		tag, err = m.exec.Table(m.meta.table).
			WhereEq(m.meta.primaryKey, id).
			WhereNull(m.meta.deletedCol).
			Update(ctx, map[string]any{m.meta.deletedCol: time.Now()})
	} else {
		tag, err = m.exec.Table(m.meta.table).
			WhereEq(m.meta.primaryKey, id).
			Delete(ctx)
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return database.ErrNoRows
	}
	return nil
}

type pgconnTag interface {
	RowsAffected() int64
}

func (m *Model[T]) check(v *T) error {
	if err := m.checkMeta(); err != nil {
		return err
	}
	if v == nil {
		return fmt.Errorf("%w: nil value", ErrInvalidModel)
	}
	return nil
}

func (m *Model[T]) checkMeta() error {
	if m == nil {
		return fmt.Errorf("%w: nil model", ErrInvalidModel)
	}
	if m.err != nil {
		return m.err
	}
	if m.exec == nil || m.meta == nil {
		return fmt.Errorf("%w: missing executor/meta", ErrInvalidModel)
	}
	return nil
}

func fieldValue(rv reflect.Value, path []int) any {
	return rv.FieldByIndex(path).Interface()
}

func setTimeField(rv reflect.Value, path []int) {
	if len(path) == 0 {
		return
	}
	f := rv.FieldByIndex(path)
	if f.CanSet() && f.Type() == timeType {
		f.Set(reflect.ValueOf(time.Now()))
	}
}

func equalPath(a, b []int) bool {
	if len(a) != len(b) || len(a) == 0 {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
