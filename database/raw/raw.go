package raw

// Statement is a raw SQL fragment. Its ? placeholders are rebound to $n by
// Query Builder.
type Statement struct {
	Query string
	Args  []any
}

// SQL creates a raw SQL statement.
func SQL(query string, args ...any) Statement {
	return Statement{Query: query, Args: args}
}

// OrderExpr is a trusted raw ORDER BY expression (for example "id DESC").
// User input must never be placed here.
type OrderExpr struct {
	Expr string
}

// Order creates a raw ORDER BY expression.
func Order(expr string) OrderExpr {
	return OrderExpr{Expr: expr}
}
