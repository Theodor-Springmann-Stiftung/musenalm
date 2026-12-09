package dbmodels

import (
	"strings"
	"unicode/utf8"

	"github.com/Theodor-Springmann-Stiftung/musenalm/helpers/datatypes"
)

type FTS5QueryRequest struct {
	Fields []string
	Query  []string
	OP     Operator
}

type FTS5IDQueryResult struct {
	ID string `db:"id"`
}
type Operator int

const (
	NONE Operator = iota
	OP_AND
	OP_OR
	OP_NOT
)

type FTS5QueryPhrase struct {
	Fields []string
	Op     Operator
	Value  string
}

type FTS5Query struct {
	FROM   string
	SELECT []string
	MATCH  []FTS5QueryPhrase
}

func NewFTS5Query() *FTS5Query {
	return &FTS5Query{}
}

func (q *FTS5Query) From(tn string) *FTS5Query {
	q.FROM = FTS5TableName(datatypes.NormalizeString(tn))
	return q
}

func (q *FTS5Query) SelectID() *FTS5Query {
	q.SELECT = append(q.SELECT, ID_FIELD)
	return q
}

func (q *FTS5Query) AndMatch(fields []string, value string) *FTS5Query {
	if len(fields) == 0 || utf8.RuneCountInString(value) < 3 {
		return q
	}

	q.MATCH = append(q.MATCH, FTS5QueryPhrase{
		Fields: fields,
		Op:     OP_AND,
		Value:  value,
	})

	return q
}

func (q *FTS5Query) OrMatch(fields []string, value string) *FTS5Query {
	if len(fields) == 0 || utf8.RuneCountInString(value) < 3 {
		return q
	}

	q.MATCH = append(q.MATCH, FTS5QueryPhrase{
		Fields: fields,
		Op:     OP_OR,
		Value:  value,
	})

	return q
}

func (q *FTS5Query) NotMatch(fields []string, value string) *FTS5Query {
	if len(fields) == 0 || utf8.RuneCountInString(value) < 3 {
		return q
	}

	q.MATCH = append(q.MATCH, FTS5QueryPhrase{
		Fields: fields,
		Op:     OP_NOT,
		Value:  value,
	})

	return q
}

func (q *FTS5Query) formatMatchClause(m FTS5QueryPhrase) string {
	return "{ " + strings.Join(m.Fields, " ") + " } : \"" + q.Escape(m.Value) + "\""
}

func (q *FTS5Query) Query() string {
	if len(q.MATCH) == 0 || q.FROM == "" {
		return ""
	}

	positives := make([]FTS5QueryPhrase, 0, len(q.MATCH))
	negatives := make([]FTS5QueryPhrase, 0, len(q.MATCH))
	for _, m := range q.MATCH {
		if len(m.Fields) == 0 || utf8.RuneCountInString(m.Value) < 3 {
			continue
		}
		if m.Op == OP_NOT {
			negatives = append(negatives, m)
		} else {
			positives = append(positives, m)
		}
	}

	if len(positives) == 0 && len(negatives) == 0 {
		return ""
	}

	// Exclude-only query: FTS5 NOT is binary (A NOT B), so subtract matched rowids from all rows.
	if len(positives) == 0 {
		var excluded strings.Builder
		for i, m := range negatives {
			if i > 0 {
				excluded.WriteString(" OR ")
			}
			excluded.WriteString(q.formatMatchClause(m))
		}
		selectCols := "*"
		if len(q.SELECT) > 0 {
			selectCols = strings.Join(q.SELECT, ", ")
		}
		return "SELECT " + selectCols + " FROM " + q.FROM +
			" WHERE rowid NOT IN (SELECT rowid FROM " + q.FROM +
			" WHERE " + q.FROM + " MATCH '" + excluded.String() + "')"
	}

	var expr strings.Builder
	expr.WriteString("(")
	for i, m := range positives {
		if i > 0 {
			switch m.Op {
			case OP_OR:
				expr.WriteString(" OR ")
			default:
				expr.WriteString(" AND ")
			}
		}
		expr.WriteString(q.formatMatchClause(m))
	}
	expr.WriteString(")")

	for _, m := range negatives {
		expr.WriteString(" NOT (")
		expr.WriteString(q.formatMatchClause(m))
		expr.WriteString(")")
	}

	return q.buildQueryHead() + " '" + expr.String() + "'"
}

func (q FTS5Query) Escape(s string) string {
	s = strings.ReplaceAll(s, "'", "''")
	s = strings.ReplaceAll(s, "\"", "\"\"")
	return s
}

func (q FTS5Query) buildQueryHead() string {
	if len(q.SELECT) == 0 {
		return "SELECT * FROM " + q.FROM + " WHERE " + q.FROM + " MATCH"
	}

	return "SELECT " + strings.Join(q.SELECT, ", ") + " FROM " + q.FROM + " WHERE " + q.FROM + " MATCH"
}
