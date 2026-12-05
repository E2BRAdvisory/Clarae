package calc

import (
	"sort"
	"strings"
)

// FuncInfo describes a function of the engine for the "insert function" dialog and the help on the
// arguments. The names of the arguments are neutral (the interface localizes the description).
type FuncInfo struct {
	Name string `json:"name"`
	// Category is one of math, financial, statistical, text, dateTime, lookup, logical, information.
	Category  string `json:"category"`
	Signature string `json:"signature"` // "VLOOKUP(lookup_value, table_array, col_index_num, [range_lookup])"
	// MinArgs and MaxArgs are the arguments the signature documents; MaxArgs is -1 for a list ("...").
	// The engine accepts at least this range.
	MinArgs int `json:"minArgs"`
	MaxArgs int `json:"maxArgs"`
}

type funcDoc struct{ name, category, args string }

// funcDocs documents every function that can be evaluated (the registry in funcs_*.go). A test keeps
// the two in step: a function without an entry, or an entry without a function, fails it.
var funcDocs = []funcDoc{
	// financial
	{"DB", "financial", "cost, salvage, life, period, [month]"},
	{"DDB", "financial", "cost, salvage, life, period, [factor]"},
	{"EFFECT", "financial", "nominal_rate, npery"},
	{"FV", "financial", "rate, nper, pmt, [pv], [type]"},
	{"IPMT", "financial", "rate, per, nper, pv, [fv], [type]"},
	{"IRR", "financial", "values, [guess]"},
	{"MIRR", "financial", "values, finance_rate, reinvest_rate"},
	{"NOMINAL", "financial", "effect_rate, npery"},
	{"NPER", "financial", "rate, pmt, pv, [fv], [type]"},
	{"NPV", "financial", "rate, value1, [value2], ..."},
	{"PMT", "financial", "rate, nper, pv, [fv], [type]"},
	{"PPMT", "financial", "rate, per, nper, pv, [fv], [type]"},
	{"PV", "financial", "rate, nper, pmt, [fv], [type]"},
	{"RATE", "financial", "nper, pmt, pv, [fv], [type], [guess]"},
	{"SLN", "financial", "cost, salvage, life"},
	{"SYD", "financial", "cost, salvage, life, per"},
	{"XIRR", "financial", "values, dates, [guess]"},
	{"XNPV", "financial", "rate, values, dates"},
	// math
	{"AGGREGATE", "math", "function_num, options, ref1, [ref2], ..."},
	{"ABS", "math", "number"},
	{"ACOS", "math", "number"},
	{"ASIN", "math", "number"},
	{"ATAN", "math", "number"},
	{"ATAN2", "math", "x_num, y_num"},
	{"CEILING", "math", "number, significance"},
	{"CEILING.MATH", "math", "number, [significance], [mode]"},
	{"COMBIN", "math", "number, number_chosen"},
	{"COS", "math", "number"},
	{"DEGREES", "math", "angle"},
	{"EVEN", "math", "number"},
	{"EXP", "math", "number"},
	{"FACT", "math", "number"},
	{"FLOOR", "math", "number, significance"},
	{"FLOOR.MATH", "math", "number, [significance], [mode]"},
	{"GCD", "math", "number1, [number2], ..."},
	{"INT", "math", "number"},
	{"LCM", "math", "number1, [number2], ..."},
	{"LN", "math", "number"},
	{"LOG", "math", "number, [base]"},
	{"LOG10", "math", "number"},
	{"MOD", "math", "number, divisor"},
	{"MROUND", "math", "number, multiple"},
	{"ODD", "math", "number"},
	{"PI", "math", ""},
	{"POWER", "math", "number, power"},
	{"PRODUCT", "math", "number1, [number2], ..."},
	{"QUOTIENT", "math", "numerator, denominator"},
	{"RADIANS", "math", "angle"},
	{"RAND", "math", ""},
	{"RANDBETWEEN", "math", "bottom, top"},
	{"ROUND", "math", "number, num_digits"},
	{"ROUNDDOWN", "math", "number, num_digits"},
	{"ROUNDUP", "math", "number, num_digits"},
	{"SEQUENCE", "math", "rows, [columns], [start], [step]"},
	{"SIGN", "math", "number"},
	{"SIN", "math", "number"},
	{"SQRT", "math", "number"},
	{"SUBTOTAL", "math", "function_num, ref1, [ref2], ..."},
	{"SUM", "math", "number1, [number2], ..."},
	{"SUMIF", "math", "range, criteria, [sum_range]"},
	{"SUMIFS", "math", "sum_range, criteria_range1, criteria1, [criteria_range2, criteria2], ..."},
	{"SUMPRODUCT", "math", "array1, [array2], ..."},
	{"SUMSQ", "math", "number1, [number2], ..."},
	{"TAN", "math", "number"},
	{"TRUNC", "math", "number, [num_digits]"},
	// statistical
	{"AVERAGE", "statistical", "number1, [number2], ..."},
	{"AVERAGEA", "statistical", "value1, [value2], ..."},
	{"AVERAGEIF", "statistical", "range, criteria, [average_range]"},
	{"AVERAGEIFS", "statistical", "average_range, criteria_range1, criteria1, [criteria_range2, criteria2], ..."},
	{"CORREL", "statistical", "array1, array2"},
	{"COUNT", "statistical", "value1, [value2], ..."},
	{"COUNTA", "statistical", "value1, [value2], ..."},
	{"COUNTBLANK", "statistical", "range"},
	{"COUNTIF", "statistical", "range, criteria"},
	{"COUNTIFS", "statistical", "criteria_range1, criteria1, [criteria_range2, criteria2], ..."},
	{"FORECAST", "statistical", "x, known_y's, known_x's"},
	{"FORECAST.LINEAR", "statistical", "x, known_y's, known_x's"},
	{"INTERCEPT", "statistical", "known_y's, known_x's"},
	{"LARGE", "statistical", "array, k"},
	{"MAX", "statistical", "number1, [number2], ..."},
	{"MAXA", "statistical", "value1, [value2], ..."},
	{"MAXIFS", "statistical", "max_range, criteria_range1, criteria1, [criteria_range2, criteria2], ..."},
	{"MEDIAN", "statistical", "number1, [number2], ..."},
	{"MIN", "statistical", "number1, [number2], ..."},
	{"MINA", "statistical", "value1, [value2], ..."},
	{"MINIFS", "statistical", "min_range, criteria_range1, criteria1, [criteria_range2, criteria2], ..."},
	{"MODE", "statistical", "number1, [number2], ..."},
	{"MODE.SNGL", "statistical", "number1, [number2], ..."},
	{"PERCENTILE", "statistical", "array, k"},
	{"PERCENTILE.EXC", "statistical", "array, k"},
	{"PERCENTILE.INC", "statistical", "array, k"},
	{"QUARTILE", "statistical", "array, quart"},
	{"QUARTILE.EXC", "statistical", "array, quart"},
	{"QUARTILE.INC", "statistical", "array, quart"},
	{"RANK", "statistical", "number, ref, [order]"},
	{"RANK.AVG", "statistical", "number, ref, [order]"},
	{"RANK.EQ", "statistical", "number, ref, [order]"},
	{"SLOPE", "statistical", "known_y's, known_x's"},
	{"SMALL", "statistical", "array, k"},
	{"STDEV", "statistical", "number1, [number2], ..."},
	{"STDEV.P", "statistical", "number1, [number2], ..."},
	{"STDEV.S", "statistical", "number1, [number2], ..."},
	{"STDEVP", "statistical", "number1, [number2], ..."},
	{"VAR", "statistical", "number1, [number2], ..."},
	{"VAR.P", "statistical", "number1, [number2], ..."},
	{"VAR.S", "statistical", "number1, [number2], ..."},
	{"VARP", "statistical", "number1, [number2], ..."},
	// text
	{"TEXTAFTER", "text", "text, delimiter, [instance_num], [match_mode], [match_end], [if_not_found]"},
	{"TEXTBEFORE", "text", "text, delimiter, [instance_num], [match_mode], [match_end], [if_not_found]"},
	{"TEXTSPLIT", "text", "text, col_delimiter, [row_delimiter], [ignore_empty], [match_mode], [pad_with]"},
	{"CHAR", "text", "number"},
	{"CLEAN", "text", "text"},
	{"CODE", "text", "text"},
	{"CONCAT", "text", "text1, [text2], ..."},
	{"CONCATENATE", "text", "text1, [text2], ..."},
	{"EXACT", "text", "text1, text2"},
	{"FIND", "text", "find_text, within_text, [start_num]"},
	{"LEFT", "text", "text, [num_chars]"},
	{"LEN", "text", "text"},
	{"LOWER", "text", "text"},
	{"MID", "text", "text, start_num, num_chars"},
	{"NUMBERVALUE", "text", "text, [decimal_separator], [group_separator]"},
	{"PROPER", "text", "text"},
	{"REPLACE", "text", "old_text, start_num, num_chars, new_text"},
	{"REPT", "text", "text, number_times"},
	{"RIGHT", "text", "text, [num_chars]"},
	{"SEARCH", "text", "find_text, within_text, [start_num]"},
	{"SUBSTITUTE", "text", "text, old_text, new_text, [instance_num]"},
	{"T", "text", "value"},
	{"TEXT", "text", "value, format_text"},
	{"TEXTJOIN", "text", "delimiter, ignore_empty, text1, [text2], ..."},
	{"TRIM", "text", "text"},
	{"UPPER", "text", "text"},
	{"VALUE", "text", "text"},
	// dateTime
	{"DATE", "dateTime", "year, month, day"},
	{"DATEDIF", "dateTime", "start_date, end_date, unit"},
	{"DATEVALUE", "dateTime", "date_text"},
	{"DAY", "dateTime", "serial_number"},
	{"DAYS", "dateTime", "end_date, start_date"},
	{"EDATE", "dateTime", "start_date, months"},
	{"EOMONTH", "dateTime", "start_date, months"},
	{"HOUR", "dateTime", "serial_number"},
	{"ISOWEEKNUM", "dateTime", "date"},
	{"MINUTE", "dateTime", "serial_number"},
	{"MONTH", "dateTime", "serial_number"},
	{"NETWORKDAYS", "dateTime", "start_date, end_date, [holidays]"},
	{"NOW", "dateTime", ""},
	{"SECOND", "dateTime", "serial_number"},
	{"TIME", "dateTime", "hour, minute, second"},
	{"TIMEVALUE", "dateTime", "time_text"},
	{"TODAY", "dateTime", ""},
	{"WEEKDAY", "dateTime", "serial_number, [return_type]"},
	{"WEEKNUM", "dateTime", "serial_number, [return_type]"},
	{"WORKDAY", "dateTime", "start_date, days, [holidays]"},
	{"YEAR", "dateTime", "serial_number"},
	// lookup
	{"CHOOSECOLS", "lookup", "array, col_num1, [col_num2], ..."},
	{"CHOOSEROWS", "lookup", "array, row_num1, [row_num2], ..."},
	{"DROP", "lookup", "array, rows, [columns]"},
	{"EXPAND", "lookup", "array, rows, [columns], [pad_with]"},
	{"HSTACK", "lookup", "array1, [array2], ..."},
	{"SORTBY", "lookup", "array, by_array1, [sort_order1], [by_array2, sort_order2], ..."},
	{"TAKE", "lookup", "array, rows, [columns]"},
	{"TOCOL", "lookup", "array, [ignore], [scan_by_column]"},
	{"TOROW", "lookup", "array, [ignore], [scan_by_column]"},
	{"VSTACK", "lookup", "array1, [array2], ..."},
	{"WRAPCOLS", "lookup", "vector, wrap_count, [pad_with]"},
	{"WRAPROWS", "lookup", "vector, wrap_count, [pad_with]"},
	{"ADDRESS", "lookup", "row_num, column_num, [abs_num], [a1], [sheet_text]"},
	{"CHOOSE", "lookup", "index_num, value1, [value2], ..."},
	{"COLUMN", "lookup", "[reference]"},
	{"COLUMNS", "lookup", "array"},
	{"FILTER", "lookup", "array, include, [if_empty]"},
	{"HLOOKUP", "lookup", "lookup_value, table_array, row_index_num, [range_lookup]"},
	{"INDEX", "lookup", "array, row_num, [column_num], [area_num]"},
	{"INDIRECT", "lookup", "ref_text, [a1]"},
	{"LOOKUP", "lookup", "lookup_value, lookup_vector, [result_vector]"},
	{"MATCH", "lookup", "lookup_value, lookup_array, [match_type]"},
	{"OFFSET", "lookup", "reference, rows, cols, [height], [width]"},
	{"ROW", "lookup", "[reference]"},
	{"ROWS", "lookup", "array"},
	{"SORT", "lookup", "array, [sort_index], [sort_order], [by_col]"},
	{"TRANSPOSE", "lookup", "array"},
	{"UNIQUE", "lookup", "array, [by_col], [exactly_once]"},
	{"VLOOKUP", "lookup", "lookup_value, table_array, col_index_num, [range_lookup]"},
	{"XLOOKUP", "lookup", "lookup_value, lookup_array, return_array, [if_not_found], [match_mode], [search_mode]"},
	{"XMATCH", "lookup", "lookup_value, lookup_array, [match_mode], [search_mode]"},
	// logical
	{"BYCOL", "logical", "array, lambda"},
	{"BYROW", "logical", "array, lambda"},
	{"ISOMITTED", "logical", "argument"},
	{"LAMBDA", "logical", "[parameter1, parameter2, ...], calculation"},
	{"LET", "logical", "name1, name_value1, [name2, name_value2], ..., calculation"},
	{"MAKEARRAY", "logical", "rows, columns, lambda"},
	{"MAP", "logical", "array1, [array2], ..., lambda"},
	{"REDUCE", "logical", "initial_value, array, lambda"},
	{"SCAN", "logical", "initial_value, array, lambda"},
	{"AND", "logical", "logical1, [logical2], ..."},
	{"FALSE", "logical", ""},
	{"IF", "logical", "logical_test, value_if_true, [value_if_false]"},
	{"IFERROR", "logical", "value, value_if_error"},
	{"IFNA", "logical", "value, value_if_na"},
	{"IFS", "logical", "logical_test1, value_if_true1, [logical_test2, value_if_true2], ..."},
	{"NOT", "logical", "logical"},
	{"OR", "logical", "logical1, [logical2], ..."},
	{"SWITCH", "logical", "expression, value1, result1, [default_or_value2, result2], ..."},
	{"TRUE", "logical", ""},
	{"XOR", "logical", "logical1, [logical2], ..."},
	// information
	{"ISBLANK", "information", "value"},
	{"ISERR", "information", "value"},
	{"ISERROR", "information", "value"},
	{"ISEVEN", "information", "number"},
	{"ISLOGICAL", "information", "value"},
	{"ISNA", "information", "value"},
	{"ISNONTEXT", "information", "value"},
	{"ISNUMBER", "information", "value"},
	{"ISODD", "information", "number"},
	{"ISREF", "information", "value"},
	{"ISTEXT", "information", "value"},
	{"N", "information", "value"},
	{"NA", "information", ""},
}

// splitArgs splits the text of a signature at the commas outside of brackets.
func splitArgs(args string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case '[':
			depth++
		case ']':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(args[start:i]))
				start = i + 1
			}
		}
	}
	if tail := strings.TrimSpace(args[start:]); tail != "" {
		out = append(out, tail)
	}
	return out
}

// arity counts the required arguments and the most the signature allows (-1: a list).
func arity(args string) (min, max int) {
	for _, a := range splitArgs(args) {
		switch {
		case a == "...":
			max = -1
		case strings.HasPrefix(a, "["):
			if max >= 0 {
				max += strings.Count(a, ",") + 1
			}
		default:
			min++
			if max >= 0 {
				max++
			}
		}
	}
	return min, max
}

// Catalog lists the functions the engine evaluates, sorted by name. WEBSERVICE and FILTERXML, which
// are registered only so that they are recognized and never evaluated, are not in it.
func Catalog() []FuncInfo {
	out := make([]FuncInfo, 0, len(funcDocs))
	for _, d := range funcDocs {
		lo, hi := arity(d.args)
		out = append(out, FuncInfo{Name: d.name, Category: d.category, Signature: d.name + "(" + d.args + ")", MinArgs: lo, MaxArgs: hi})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
