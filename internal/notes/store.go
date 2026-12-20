// SPDX-License-Identifier: MIT

package notes

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	gormlogger "gorm.io/gorm/logger"
)

// dbFileName is the SQLite database file created within the data directory.
const dbFileName = "ado-mcp.db"

// DBPath returns the notes database path within a data directory.
func DBPath(dataDir string) string { return filepath.Join(dataDir, dbFileName) }

// Note is a single engineering note: a session or event recorded against a
// project, environment, service, version, repo, branch, and set of users,
// with a real time range rather than just a duration.
type Note struct {
	ID      uint       `gorm:"primaryKey" json:"id"`
	Date    string     `gorm:"index" json:"date"` // YYYY-MM-DD (defaults to today)
	Start   *time.Time `gorm:"index" json:"start,omitempty"`
	Stop    *time.Time `json:"stop,omitempty"`
	Summary string     `json:"summary"` // short summary of the session
	Body    string     `json:"body,omitempty"`
	Project string     `gorm:"index" json:"project,omitempty"`
	Env     string     `gorm:"index" json:"env,omitempty"`
	Service string     `gorm:"index" json:"service,omitempty"`
	Version string     `json:"version,omitempty"`
	Repo    string     `gorm:"index" json:"repo,omitempty"`
	Branch  string     `json:"branch,omitempty"`
	// Users is a comma-separated list of user identities involved.
	Users     string    `json:"users,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Config is a generic key/value settings store living alongside notes, for
// remembered defaults (e.g. the project used most recently) so an
// interactive note-entry flow can suggest "same as last time?" instead of
// asking cold every time.
type Config struct {
	Key   string `gorm:"primaryKey" json:"key"`
	Value string `json:"value"`
}

// Store is a GORM-backed SQLite store for notes and their config.
type Store struct {
	db *gorm.DB
}

// Open opens (creating if needed) the SQLite database at path and migrates the
// schema. GORM's own logger is silenced so it never writes to stdout, which the
// MCP protocol owns.
func Open(path string) (*Store, error) {
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: gormlogger.Discard})
	if err != nil {
		return nil, fmt.Errorf("opening database %s: %w", path, err)
	}
	// SQLite allows only one writer at a time; without this, concurrent tool
	// calls (a real MCP client can fire several in a burst) hit sporadic
	// "database is locked" errors instead of simply queuing, since Go's
	// default connection pool lets multiple goroutines open separate
	// connections to the same file. Capping the pool at one connection
	// serializes all access through GORM instead.
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := db.AutoMigrate(&Note{}, &Config{}); err != nil {
		return nil, fmt.Errorf("migrating schema: %w", err)
	}
	return &Store{db: db}, nil
}

// Add inserts a new note and returns it (with its assigned ID).
func (s *Store) Add(n *Note) (*Note, error) {
	if err := s.db.Create(n).Error; err != nil {
		return nil, err
	}
	return n, nil
}

// Get returns a single note by ID.
func (s *Store) Get(id uint) (*Note, error) {
	var n Note
	if err := s.db.First(&n, id).Error; err != nil {
		return nil, err
	}
	return &n, nil
}

// ListFilter scopes a List query. Empty fields are ignored.
type ListFilter struct {
	Date    string // exact date, YYYY-MM-DD
	From    string // inclusive lower bound, YYYY-MM-DD
	To      string // inclusive upper bound, YYYY-MM-DD
	Project string
	Env     string
	Service string
	Version string
	Repo    string
	Branch  string
	User    string // matches one entry of the comma-separated Users list
	Search  string // substring match over summary or body
	Limit   int    // max rows (default 200)
}

// scope applies a ListFilter's where-clauses to a query.
func (s *Store) scope(f ListFilter) *gorm.DB {
	q := s.db.Model(&Note{})
	if f.Date != "" {
		q = q.Where("date = ?", f.Date)
	}
	if f.From != "" {
		q = q.Where("date >= ?", f.From)
	}
	if f.To != "" {
		q = q.Where("date <= ?", f.To)
	}
	if f.Project != "" {
		q = q.Where("project = ?", f.Project)
	}
	if f.Env != "" {
		q = q.Where("env = ?", f.Env)
	}
	if f.Service != "" {
		q = q.Where("service = ?", f.Service)
	}
	if f.Version != "" {
		q = q.Where("version = ?", f.Version)
	}
	if f.Repo != "" {
		q = q.Where("repo = ?", f.Repo)
	}
	if f.Branch != "" {
		q = q.Where("branch = ?", f.Branch)
	}
	if f.User != "" {
		q = q.Where("users LIKE ? ESCAPE '\\'", "%"+escapeLike(strings.TrimSpace(f.User))+"%")
	}
	if f.Search != "" {
		like := "%" + escapeLike(f.Search) + "%"
		q = q.Where("(summary LIKE ? ESCAPE '\\' OR body LIKE ? ESCAPE '\\')", like, like)
	}
	return q
}

// likeEscaper escapes the characters SQLite's LIKE operator treats as
// wildcards ('%' and '_') plus the escape character itself, so that a
// caller's literal substring (e.g. a search term or username containing a
// literal '%' or '_') can't be misinterpreted as a wildcard pattern.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func escapeLike(s string) string { return likeEscaper.Replace(s) }

// List returns notes matching the filter, newest date first.
func (s *Store) List(f ListFilter) ([]Note, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = 200
	}
	q := s.scope(f).Order("date desc, id desc")
	if f.User == "" {
		var out []Note
		if err := q.Limit(limit).Find(&out).Error; err != nil {
			return nil, err
		}
		return out, nil
	}
	// The LIKE in scope only narrows the rows to those whose users list
	// contains the identity as a substring; keep the ones that list it as a
	// whole entry ("bo" is not "bob"), then apply the limit.
	var rows []Note
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := []Note{}
	for _, n := range rows {
		if hasUser(n.Users, f.User) && len(out) < limit {
			out = append(out, n)
		}
	}
	return out, nil
}

// hasUser reports whether the comma-separated users list holds user as one of
// its entries, ignoring the whitespace around each entry.
func hasUser(users, user string) bool {
	user = strings.TrimSpace(user)
	for _, u := range strings.Split(users, ",") {
		if strings.TrimSpace(u) == user {
			return true
		}
	}
	return false
}

// valueColumns maps the field names accepted by ListValues to their
// underlying column names.
var valueColumns = map[string]string{
	"project": "project",
	"env":     "env",
	"service": "service",
	"version": "version",
	"repo":    "repo",
	"branch":  "branch",
	"users":   "users",
}

// ListValues returns the distinct, sorted values already used for the given
// field across all notes (empty values excluded). field must be one of
// "project", "env", "service", "version", "repo", "branch", "users". Since
// Users stores a comma-separated list, its values are split before deduping.
func (s *Store) ListValues(field string) ([]string, error) {
	col, ok := valueColumns[field]
	if !ok {
		return nil, fmt.Errorf("unknown field %q", field)
	}
	var raw []string
	if err := s.db.Model(&Note{}).
		Distinct(col).
		Where(col+" != ?", "").
		Order(col).
		Pluck(col, &raw).Error; err != nil {
		return nil, err
	}
	if field != "users" {
		return raw, nil
	}
	seen := map[string]bool{}
	var out []string
	for _, csv := range raw {
		for _, u := range strings.Split(csv, ",") {
			if u = strings.TrimSpace(u); u != "" && !seen[u] {
				seen[u] = true
				out = append(out, u)
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

// Bucket is an aggregated total for a date or project.
type Bucket struct {
	Key     string `json:"key" jsonschema:"the date or project this total is for"`
	Notes   int    `json:"notes" jsonschema:"number of notes"`
	Minutes int    `json:"minutes" jsonschema:"total minutes (from notes with both start and stop set)"`
}

// Summary aggregates notes over a date range.
type Summary struct {
	Notes        int      `json:"notes" jsonschema:"total notes"`
	TotalMinutes int      `json:"totalMinutes" jsonschema:"total minutes across notes with both start and stop set"`
	TotalHours   float64  `json:"totalHours" jsonschema:"total hours (minutes / 60)"`
	ByDate       []Bucket `json:"byDate" jsonschema:"per-day totals, newest first"`
	ByProject    []Bucket `json:"byProject" jsonschema:"per-project totals, most minutes first"`
}

// Summarize aggregates notes matching the filter by day and by project.
func (s *Store) Summarize(f ListFilter) (*Summary, error) {
	var entries []Note
	if err := s.scope(f).Order("date desc").Find(&entries).Error; err != nil {
		return nil, err
	}

	sum := &Summary{}
	dates := map[string]*Bucket{}
	var dateOrder []string
	projects := map[string]*Bucket{}

	for _, e := range entries {
		minutes := 0
		if e.Start != nil && e.Stop != nil {
			minutes = int(e.Stop.Sub(*e.Start).Minutes())
		}

		sum.Notes++
		sum.TotalMinutes += minutes

		d := dates[e.Date]
		if d == nil {
			d = &Bucket{Key: e.Date}
			dates[e.Date] = d
			dateOrder = append(dateOrder, e.Date) // entries are date-desc ordered
		}
		d.Notes++
		d.Minutes += minutes

		pkey := e.Project
		if pkey == "" {
			pkey = "(none)"
		}
		p := projects[pkey]
		if p == nil {
			p = &Bucket{Key: pkey}
			projects[pkey] = p
		}
		p.Notes++
		p.Minutes += minutes
	}
	sum.TotalHours = float64(sum.TotalMinutes) / 60

	for _, d := range dateOrder {
		sum.ByDate = append(sum.ByDate, *dates[d])
	}
	for _, p := range projects {
		sum.ByProject = append(sum.ByProject, *p)
	}
	sort.Slice(sum.ByProject, func(i, j int) bool {
		if sum.ByProject[i].Minutes != sum.ByProject[j].Minutes {
			return sum.ByProject[i].Minutes > sum.ByProject[j].Minutes
		}
		return sum.ByProject[i].Key < sum.ByProject[j].Key
	})
	return sum, nil
}

// Update applies non-empty fields from changes to the note with the given ID
// and returns the updated note.
func (s *Store) Update(id uint, changes map[string]any) (*Note, error) {
	if len(changes) > 0 {
		if err := s.db.Model(&Note{}).Where("id = ?", id).Updates(changes).Error; err != nil {
			return nil, err
		}
	}
	return s.Get(id)
}

// Delete removes a note by ID. It returns gorm.ErrRecordNotFound when no note
// has that ID, so callers don't report a successful delete for a row that
// never existed (GORM itself treats a zero-row delete as success).
func (s *Store) Delete(id uint) error {
	res := s.db.Delete(&Note{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// GetConfig returns a config value by key, or "" if unset.
func (s *Store) GetConfig(key string) (string, error) {
	var c Config
	err := s.db.First(&c, "key = ?", key).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return c.Value, nil
}

// SetConfig sets (creating or overwriting) a config value. Uses an explicit
// upsert (not Save, which would only UPDATE since Key is a non-zero primary
// key and would silently affect zero rows for a key that doesn't exist yet).
func (s *Store) SetConfig(key, value string) error {
	return s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value"}),
	}).Create(&Config{Key: key, Value: value}).Error
}

// ListConfig returns every config key/value pair.
func (s *Store) ListConfig() ([]Config, error) {
	var out []Config
	if err := s.db.Order("key").Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// Close closes the underlying database connection.
func (s *Store) Close() error {
	sqlDB, err := s.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}
