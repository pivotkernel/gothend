package gormquery

import (
	"fmt"
	"regexp"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

type (
	Option func(db *gorm.DB) *gorm.DB
)

func Empty(db *gorm.DB) *gorm.DB {
	return db
}

// WithDebug is a query option to enable debug mode
func WithDebug() Option {
	return func(db *gorm.DB) *gorm.DB {
		return db.Session(&gorm.Session{
			Logger: logger.Default,
		}).Debug()
	}
}

// WithSelect is a query option to select specific columns
func WithSelect(columns ...string) Option {
	return func(db *gorm.DB) *gorm.DB {
		return db.Select(columns)
	}
}

// WithOmit is a query option to omit specific columns
func WithOmit(columns ...string) Option {
	return func(db *gorm.DB) *gorm.DB {
		return db.Omit(columns...)
	}
}

// WithPreload is a query option to preload associations
func WithPreload(name string, args ...interface{}) Option {
	return func(db *gorm.DB) *gorm.DB {
		return db.Preload(name, args...)
	}
}

// WithLockUpdate is a query option to lock the record for update
func WithLockUpdate() Option {
	return func(db *gorm.DB) *gorm.DB {
		return db.Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate})
	}
}

// WithLockShare is a query option to lock the record for share
func WithLockShare() Option {
	return func(db *gorm.DB) *gorm.DB {
		return db.Clauses(clause.Locking{Strength: clause.LockingStrengthShare})
	}
}

// WhereStruct is a query option to filter records based on the given struct
// It will filter the records where the column value is equal to the struct field value
func WhereStruct[T comparable](model T) Option {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where(model)
	}
}

// WithSearch is a query option to search records based on the given value
// It will search the value in the given columns
func WithSearch(value string, columns ...string) Option {
	texts := strings.Split(value, ",")

	return func(tx *gorm.DB) *gorm.DB {
		andBracket := tx.Session(&gorm.Session{NewDB: true})
		if value == "" || len(texts) == 0 {
			return tx
		}

		for _, text := range texts {
			text = strings.TrimSpace(text)
			safeText := safeTextForSql(text)
			orBracket := andBracket.Session(&gorm.Session{NewDB: true})

			for _, column := range columns {
				safeColumn := safeColumn(column)
				orBracket = orBracket.Or(fmt.Sprintf("%s LIKE ?", safeColumn), safeText)
			}

			andBracket = andBracket.Where(orBracket)
		}

		return tx.Where(andBracket)
	}
}

// safeTextForSql sanitizes the input text by replacing unsafe characters for SQL queries.
func safeTextForSql(text string) string {
	// Replace wildcard asterisk (*) with SQL's LIKE wildcard (%)
	text = strings.ReplaceAll(text, "*", "%")

	// Escape single quotes for SQL queries
	text = strings.ReplaceAll(text, "'", "''")

	// Remove potentially harmful characters (e.g., semicolon, hyphen)
	re := regexp.MustCompile(`[;\-]`)
	text = re.ReplaceAllString(text, "")

	return text
}

// safeColumn sanitizes a column name, ensuring no harmful characters or syntax and wraps it in backticks.
func safeColumn(column string) string {
	var columns []string

	if strings.Contains(column, "JSON_VALUE") {
		return column
	}

	if strings.Contains(column, ".") {
		columns = strings.Split(column, ".")
	} else {
		columns = []string{column}
	}

	for i, t := range columns {
		// Remove harmful characters from each part of the column (e.g., semicolon, hyphen)
		re := regexp.MustCompile(`[;\-]`)
		t = re.ReplaceAllString(t, "")

		// Wrap column parts in backticks to prevent SQL injection
		columns[i] = fmt.Sprintf("`%s`", t)
	}

	return strings.Join(columns, ".")
}

func WithSkipHooks() Option {
	return func(db *gorm.DB) *gorm.DB {
		return db.Session(&gorm.Session{SkipHooks: true})
	}
}

func WithMulti(options ...Option) Option {
	return func(db *gorm.DB) *gorm.DB {
		for _, opt := range options {
			db = opt(db)
		}
		return db
	}
}

func WithPageAndLimit(page, limit int) Option {
	return func(q *gorm.DB) *gorm.DB {
		return q.Offset((page - 1) * limit).Limit(limit)
	}
}

func WithoutLimitAndOffset() Option {
	return func(q *gorm.DB) *gorm.DB {
		return q.Offset(-1).Limit(-1)
	}
}

func WithCount(count *int64, opts ...Option) Option {
	return func(q *gorm.DB) *gorm.DB {
		s := q.Session(&gorm.Session{Initialized: true})
		for _, opt := range opts {
			opt(s)
		}
		WithoutLimitAndOffset()(s).Count(count)
		return q
	}
}

func WithModel(model interface{}) Option {
	return func(q *gorm.DB) *gorm.DB {
		return q.Model(model)
	}
}
