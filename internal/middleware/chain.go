package middleware

import "net/http"

// Chain composes middlewares so they execute in the order given.
//
//	Chain(A, B, C)(handler)
//
// produces the call order: A → B → C → handler → C → B → A
// (each middleware can do work before and after calling next).
//
// Implementation: apply middlewares in reverse order. If we apply
// left-to-right, the last middleware applied becomes the outermost
// wrapper — executing first. We want the first argument to execute
// first, so we wrap from right to left.
func Chain(middlewares ...func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(final http.Handler) http.Handler {
		for i := len(middlewares) - 1; i >= 0; i-- {
			final = middlewares[i](final)
		}
		return final
	}
}
