package handler

import (
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
)

func EscapeLikePattern(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

func NumericToFloat64(num pgtype.Numeric) float64 {
	val, err := num.Float64Value()
	if err != nil || !val.Valid {
		return 0
	}
	return val.Float64
}

func Float64ToNumeric(val float64) (pgtype.Numeric, error) {
	var num pgtype.Numeric
	strVal := strconv.FormatFloat(val, 'f', 2, 64)
	err := num.Scan(strVal)
	return num, err
}
