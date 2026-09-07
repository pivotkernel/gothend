package gormquery

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/pivotkernel/gothend/pkg/operator"
	"gorm.io/gorm"
)

// Equal is a query option to filter records where the column value is equal to the given value
func Equal(column string, value any) Option {
	return func(tx *gorm.DB) *gorm.DB {
		return tx.Where(fmt.Sprintf("%s = ?", column), value)
	}
}

// EqualFold is a query option to filter records where the column value is equal to the given value case-insensitive
func EqualFold(column string, value any) Option {
	return func(tx *gorm.DB) *gorm.DB {
		return tx.Where(fmt.Sprintf("LOWER(%s) = LOWER(?)", column), value)
	}
}

// NotEqual is a query option to filter records where the column value is not equal to the given value
func NotEqual(column string, value any) Option {
	return func(tx *gorm.DB) *gorm.DB {
		return tx.Where(fmt.Sprintf("%s != ?", column), value)
	}
}

// In is a query option to filter records where the column value is in the given list
func In[T any](column string, value []T) Option {
	return func(tx *gorm.DB) *gorm.DB {
		return tx.Where(fmt.Sprintf("%s IN (?)", column), value)
	}
}

// NotIn is a query option to filter records where the column value is not in the given list
func NotIn[T any](column string, value []T) Option {
	return func(tx *gorm.DB) *gorm.DB {
		return tx.Where(fmt.Sprintf("%s NOT IN (?)", column), value)
	}
}

// IsNull is a query option to filter records where the column value is null or not null
func IsNull(column string, value bool) Option {
	return func(tx *gorm.DB) *gorm.DB {
		if value {
			return tx.Where(fmt.Sprintf("%s IS NULL", column))
		} else {
			return tx.Where(fmt.Sprintf("%s IS NOT NULL", column))
		}
	}
}

// Contains is a query option to filter records where the column value contains the given value
func Contains(column string, value any) Option {
	return func(tx *gorm.DB) *gorm.DB {
		return tx.Where(fmt.Sprintf("%s LIKE ?", column), "%"+value.(string)+"%")
	}
}

// Where is a query option to filter records with multiple conditions
func Where(opts ...Option) Option {
	return func(tx *gorm.DB) *gorm.DB {
		for _, opt := range opts {
			opt(tx)
		}
		return tx
	}
}

// Gt is a query option to filter records where the column value is greater than the given value
func Gt(column string, value any) Option {
	return func(tx *gorm.DB) *gorm.DB {
		return tx.Where(fmt.Sprintf("%s > ?", column), value)
	}
}

// Gte is a query option to filter records where the column value is greater than or equal to the given value
func Gte(column string, value any) Option {
	return func(tx *gorm.DB) *gorm.DB {
		return tx.Where(fmt.Sprintf("%s >= ?", column), value)
	}
}

// Lt is a query option to filter records where the column value is less than the given value
func Lt(column string, value any) Option {
	return func(tx *gorm.DB) *gorm.DB {
		return tx.Where(fmt.Sprintf("%s < ?", column), value)
	}
}

// Lte is a query option to filter records where the column value is less than or equal to the given value
func Lte(column string, value any) Option {
	return func(tx *gorm.DB) *gorm.DB {
		return tx.Where(fmt.Sprintf("%s <= ?", column), value)
	}
}

// HasPrefix is a query option to filter records where the column value has the given prefix
func HasPrefix(column string, value any) Option {
	return func(tx *gorm.DB) *gorm.DB {
		return tx.Where(fmt.Sprintf("%s LIKE ?", column), value.(string)+"%")
	}
}

// HasSuffix is a query option to filter records where the column value has the given suffix
func HasSuffix(column string, value any) Option {
	return func(tx *gorm.DB) *gorm.DB {
		return tx.Where(fmt.Sprintf("%s LIKE ?", column), "%"+value.(string))
	}
}

func BetweenEq[T any](column string, value []T) Option {
	return func(tx *gorm.DB) *gorm.DB {
		tx = Gte(column, value[0])(tx)
		tx = Lte(column, value[1])(tx)
		return tx
	}
}

func Between[T any](column string, value []T) Option {
	return func(tx *gorm.DB) *gorm.DB {
		tx = Gt(column, value[0])(tx)
		tx = Lt(column, value[1])(tx)
		return tx
	}
}

func WithFilters(where map[string]map[operator.Operation]any, mapFields map[string]string) Option {
	return func(tx *gorm.DB) *gorm.DB {
		for column, filters := range where {
			dbColumn, ok := mapFields[column]
			if !ok {
				continue
			}

			column = dbColumn

			for op, value := range filters {
				switch op {
				case operator.Equal:
					tx = Equal(column, value)(tx)
				case operator.NotEqual:
					tx = NotEqual(column, value)(tx)
				case operator.In:
					if list, err := toList(value); err == nil && len(list) > 0 {
						tx = In(column, list)(tx)
					}
				case operator.NotIn:
					if list, err := toList(value); err == nil && len(list) > 0 {
						tx = NotIn(column, list)(tx)
					}
				case operator.Contains, operator.ContainsS:
					tx = Contains(column, value.(string))(tx)
				case operator.NotContains, operator.NotContainsS:
					tx = NotEqual(column, value)(tx)
				case operator.Gt:
					tx = Gt(column, value)(tx)
				case operator.Gte:
					tx = Gte(column, value)(tx)
				case operator.Lt:
					tx = Lt(column, value)(tx)
				case operator.Lte:
					tx = Lte(column, value)(tx)
				case operator.IsNull:
					if v, ok := value.(bool); ok {
						tx = IsNull(column, v)(tx)
					}
				case operator.Startswith, operator.Startswiths:
					tx = HasPrefix(column, value.(string))(tx)
				case operator.Nstartswith, operator.Nstartswiths:
					tx = NotEqual(column, value)(tx)
				case operator.Endswith, operator.Endswiths:
					tx = HasSuffix(column, value.(string))(tx)
				case operator.Nendswith, operator.Nendswiths:
					tx = NotEqual(column, value)(tx)
				case operator.Between:
					tx = Between(column, value.([]any))(tx)
				case operator.BetweenEq:
					if list, err := toList(value); err == nil && len(list) == 2 {
						tx = BetweenEq(column, list)(tx)
					}
				}
			}
		}

		return tx
	}
}

func WithSorts(sorts []string, mapFields map[string]string) Option {
	return func(tx *gorm.DB) *gorm.DB {
		for _, sort := range sorts {
			isDesc := false
			column := sort

			if strings.HasPrefix(sort, "-") {
				isDesc = true
				column = strings.TrimPrefix(sort, "-")
			}

			dbColumn, ok := mapFields[column]
			if !ok {
				continue
			}

			column = dbColumn
			tx = OrderBy(column, isDesc)(tx)
		}

		return tx
	}
}

// toList normalises a filter value into a slice, so that IN/NOT IN/BETWEEN
// accept both a real slice and its JSON encoding (what a query string carries).
func toList(value any) ([]any, error) {
	if list, ok := value.([]any); ok {
		return list, nil
	}

	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}

	list := make([]any, 0)
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	return list, nil
}
