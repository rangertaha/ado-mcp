// SPDX-License-Identifier: MIT

// Package notes implements a local engineering-note journal, persisted to
// SQLite (via GORM) under the user's application data directory.
//
// A Note captures an engineering session or event against a project,
// environment, service, version, repo, branch, and set of users, with a real
// time range (start/stop) rather than just a duration. Notes can be searched
// and filtered by any of those dimensions or by free text, and the distinct
// values already in use for each dimension can be listed (for suggesting
// existing values rather than asking cold every time). A small key/value
// Config table lives alongside notes for remembered defaults (e.g. the
// project used most recently).
//
// Notes can optionally be synced with 7pace Timetracker: pushing a note
// sends its date/start/stop/summary as a 7pace worklog, and pulling imports
// 7pace worklogs as notes. This sync is only registered when 7pace is
// configured (see internal/sevenpace).
//
// The store is intentionally separate from server diagnostics: the server
// logs operational messages to stderr (stdout is reserved for the MCP
// protocol), while this package owns the user's persistent notes.
package notes
