package gormquery

import (
	"github.com/iancoleman/strcase"
)

type MapOption func(column string) string

// ToSnakeCase returns a MapOption that converts the column name to snake_case
func ToSnakeCase() MapOption {
	return strcase.ToSnake
}

// ToTableColumn returns a MapOption that converts the column name to the table column name
func ToTableColumn(column string) MapOption {
	return func(_ string) string {
		return column
	}
}

// Ignore returns a MapOption that ignores the column name
func Ignore() MapOption {
	return func(column string) string {
		return column
	}
}

// MapTableColumns maps the column names to the table column names
// based on the given mapper
func MapTableColumns(mapper map[string]MapOption) ColumnMap {
	result := make(ColumnMap)
	for column, option := range mapper {
		if option == nil {
			result[column] = column
			continue
		}
		result[column] = option(column)
	}

	return result
}

func WithPrefix(table string, otps ...MapOption) MapOption {
	return func(column string) string {
		for _, opt := range otps {
			if opt == nil {
				continue
			}
			column = opt(column)
		}
		return table + "." + column
	}
}

func ToColumn(column string) MapOption {
	return func(_ string) string {
		return column
	}
}

func ToSnake() MapOption {
	return strcase.ToSnake
}

type ColumnMap map[string]string

// Returns all column names in the map.
func (kv ColumnMap) Keys() []string {
	var keys []string
	for k := range kv {
		keys = append(keys, k)
	}
	return keys
}

// Returns all values in the map.
func (kv ColumnMap) Values() []string {
	var values []string
	for _, v := range kv {
		values = append(values, v)
	}
	return values
}

// Returns a new ColumnMap containing only the columns specified in the keys parameter,
// including only those columns that have a non-empty value in the original map.
func (kv ColumnMap) Pick(keys ...string) ColumnMap {
	pickMap := make(ColumnMap)
	for _, key := range keys {
		if val, exists := kv[key]; exists && val != "" {
			pickMap[key] = val
		}
	}
	return pickMap
}

// Returns a new ColumnMap without the columns specified in the keys parameter
func (kv ColumnMap) Omit(keys ...string) ColumnMap {
	omitMap := make(ColumnMap, 0)
	for _, key := range keys {
		if val, exists := kv[key]; !exists && val != "" {
			omitMap[key] = val
		}
	}
	return omitMap
}
