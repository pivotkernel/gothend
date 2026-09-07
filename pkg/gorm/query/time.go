package gormquery

import (
	"time"

	"github.com/pivotkernel/gothend/pkg/datetime"
	"gorm.io/gorm"
)

type (
	TimeBetweenValue struct {
		Start time.Time
		End   time.Time

		/* Bracket
		[] => gte,ltef
		() => gt  lt
		(] => gt,lte
		[) => gte,lt
		*/
		Bracket string
	}

	TimeBetweenStr struct {
		Start string
		End   string
	}
)

func WhereTimeBetween(field string, between ...TimeBetweenValue) Option {
	return func(q *gorm.DB) *gorm.DB {
		var (
			session      = q
			isUseBracket = len(between) > 1
		)

		if isUseBracket {
			session = q.Session(&gorm.Session{NewDB: true})
		}

		if len(between) == 0 {
			between = []TimeBetweenValue{
				{
					Start: datetime.Must().StartOf("day").ToTime(),
					End:   datetime.Must().EndOf("day").ToTime(),
				},
			}
		}

		for _, bet := range between {
			brackets := []rune(bet.Bracket)
			if len(brackets) != 2 {
				brackets = []rune("[]")
			}

			switch brackets[0] {
			case '(':
				session = Gt(field, bet.Start)(session)
			case '[':
				session = Gte(field, bet.Start)(session)
			}

			switch brackets[1] {
			case ')':
				session = Lt(field, bet.End)(session)
			case ']':
				session = Lte(field, bet.End)(session)
			}
		}

		if isUseBracket {
			return q.Where(session)
		}

		return session
	}
}
