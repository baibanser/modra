package orm

import "context"

// BeforeCreate runs before an insert.
type BeforeCreate interface{ BeforeCreate(context.Context) error }

// AfterCreate runs after an insert.
type AfterCreate interface{ AfterCreate(context.Context) error }

// BeforeUpdate runs before an update.
type BeforeUpdate interface{ BeforeUpdate(context.Context) error }

// AfterUpdate runs after an update.
type AfterUpdate interface{ AfterUpdate(context.Context) error }

// BeforeDelete runs before a delete.
type BeforeDelete interface{ BeforeDelete(context.Context) error }

// AfterDelete runs after a delete.
type AfterDelete interface{ AfterDelete(context.Context) error }

func callBeforeCreate(ctx context.Context, v any) error {
	if h, ok := v.(BeforeCreate); ok {
		return h.BeforeCreate(ctx)
	}
	return nil
}

func callAfterCreate(ctx context.Context, v any) error {
	if h, ok := v.(AfterCreate); ok {
		return h.AfterCreate(ctx)
	}
	return nil
}

func callBeforeUpdate(ctx context.Context, v any) error {
	if h, ok := v.(BeforeUpdate); ok {
		return h.BeforeUpdate(ctx)
	}
	return nil
}

func callAfterUpdate(ctx context.Context, v any) error {
	if h, ok := v.(AfterUpdate); ok {
		return h.AfterUpdate(ctx)
	}
	return nil
}

func callBeforeDelete(ctx context.Context, v any) error {
	if h, ok := v.(BeforeDelete); ok {
		return h.BeforeDelete(ctx)
	}
	return nil
}

func callAfterDelete(ctx context.Context, v any) error {
	if h, ok := v.(AfterDelete); ok {
		return h.AfterDelete(ctx)
	}
	return nil
}
