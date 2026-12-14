package database

import "github.com/jackc/pgx/v5"

// Rows is a narrow row iterator used by Query Builder and scanning.
type Rows interface {
	Next() bool
	Scan(dest ...any) error
	Values() ([]any, error)
	Columns() []string
	Err() error
	Close()
}

// Row is a single-row scanner.
type Row interface {
	Scan(dest ...any) error
}

type pgxRows struct {
	rows    pgx.Rows
	columns []string
}

func newRows(rows pgx.Rows) *pgxRows {
	fields := rows.FieldDescriptions()
	columns := make([]string, len(fields))
	for i, f := range fields {
		columns[i] = string(f.Name)
	}
	return &pgxRows{rows: rows, columns: columns}
}

func (r *pgxRows) Next() bool             { return r.rows.Next() }
func (r *pgxRows) Scan(dest ...any) error { return r.rows.Scan(dest...) }
func (r *pgxRows) Values() ([]any, error) { return r.rows.Values() }
func (r *pgxRows) Columns() []string      { return r.columns }
func (r *pgxRows) Err() error             { return r.rows.Err() }
func (r *pgxRows) Close()                 { r.rows.Close() }
