// SPDX-License-Identifier: MIT

package server

// ListResult wraps a collection of items. The MCP specification requires a
// tool's structured output to be a JSON object, so list-returning tools cannot
// return a bare array; they return a ListResult instead. The wrapper also gives
// the model an explicit item count.
type ListResult[T any] struct {
	Count int `json:"count" jsonschema:"number of items returned"`
	Items []T `json:"items" jsonschema:"the returned items"`
}

// List builds a ListResult from a slice, computing the count.
func List[T any](items []T) ListResult[T] {
	return ListResult[T]{Count: len(items), Items: items}
}

// PagedListResult wraps a page of items along with the token to fetch the
// next page (empty when there is none). Use this instead of ListResult for
// endpoints whose next-page token arrives on the HTTP response rather than in
// the JSON body (e.g. Azure DevOps' Graph list endpoints, via the
// X-MS-ContinuationToken response header) — ListResult has nowhere to put it,
// which would otherwise silently truncate pagination after the first page.
type PagedListResult[T any] struct {
	Count             int    `json:"count" jsonschema:"number of items returned"`
	Items             []T    `json:"items" jsonschema:"the returned items"`
	ContinuationToken string `json:"continuationToken,omitempty" jsonschema:"pass this back in to fetch the next page; empty when there are no more results"`
}

// PagedList builds a PagedListResult from a slice and a continuation token.
func PagedList[T any](items []T, continuationToken string) PagedListResult[T] {
	return PagedListResult[T]{Count: len(items), Items: items, ContinuationToken: continuationToken}
}
