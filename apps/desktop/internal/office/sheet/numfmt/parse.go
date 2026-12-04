package numfmt

import (
	"strconv"
	"strings"
)

// ParseInput interprets text typed into a cell the way a spreadsheet does: a number (with the
// decimal separator of the locale, or a point), a percentage, a date (ISO, or day/month/year in the
// order of the locale), a time. code is the number format the cell gets if it has the General
// format ("" for none). ok is false for text.
func ParseInput(text string, loc *Locale, date1904 bool) (v float64, code string, ok bool) {
	if loc == nil {
		loc = EN
	}
	s := strings.TrimSpace(text)
	if s == "" || len(s) > 64 {
		return 0, "", false
	}
	if n, ok := parseNumber(s, loc); ok {
		return n, "", true
	}
	if strings.HasSuffix(s, "%") {
		if n, ok := parseNumber(strings.TrimSpace(s[:len(s)-1]), loc); ok {
			return n / 100, "0%", true
		}
	}
	if serial, c, ok := parseDateTime(s, loc, date1904); ok {
		return serial, c, true
	}
	return 0, "", false
}

func parseNumber(s string, loc *Locale) (float64, bool) {
	if s == "" {
		return 0, false
	}
	t := s
	if loc.Decimal != "." && strings.Contains(t, loc.Decimal) {
		if strings.Contains(t, ".") && !strings.Contains(t, loc.Thousand) {
			return 0, false
		}
		t = strings.ReplaceAll(t, loc.Thousand, "")
		t = strings.Replace(t, loc.Decimal, ".", 1)
	}
	for _, c := range t {
		if (c < '0' || c > '9') && c != '.' && c != '-' && c != '+' && c != 'e' && c != 'E' {
			return 0, false
		}
	}
	if strings.ContainsAny(t, "eE") && !strings.ContainsAny(t, "0123456789") {
		return 0, false
	}
	v, err := strconv.ParseFloat(t, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func parseDateTime(s string, loc *Locale, date1904 bool) (float64, string, bool) {
	datePart, timePart := s, ""
	if i := strings.IndexAny(s, " T"); i > 0 {
		datePart, timePart = s[:i], strings.TrimSpace(s[i+1:])
	}
	var serial float64
	haveDate := false
	code := ""
	if strings.Contains(datePart, ":") && timePart == "" {
		datePart, timePart = "", s
	}
	if datePart != "" {
		parts := strings.FieldsFunc(datePart, func(r rune) bool { return r == '-' || r == '/' || r == '.' })
		if len(parts) != 3 {
			return 0, "", false
		}
		nums := [3]int{}
		for i, p := range parts {
			n, err := strconv.Atoi(p)
			if err != nil || n < 0 || len(p) > 4 {
				return 0, "", false
			}
			nums[i] = n
		}
		var y, m, d int
		switch {
		case len(parts[0]) == 4:
			y, m, d = nums[0], nums[1], nums[2]
			code = "yyyy-mm-dd"
		case loc.DMY:
			d, m, y = nums[0], nums[1], nums[2]
			code = loc.ShortDate
		default:
			m, d, y = nums[0], nums[1], nums[2]
			code = loc.ShortDate
		}
		if y < 100 && len(parts[2]) <= 2 {
			if y < 30 {
				y += 2000
			} else {
				y += 1900
			}
		}
		if m < 1 || m > 12 || d < 1 || d > 31 || y < 1900 || y > 9999 {
			return 0, "", false
		}
		if mm, dd := daysIn(y, m); d > dd || mm != m {
			return 0, "", false
		}
		serial = ToSerial(y, m, d, date1904)
		haveDate = true
	}
	if timePart != "" {
		pm, am := false, false
		up := strings.ToUpper(timePart)
		if strings.HasSuffix(up, "PM") {
			pm = true
			timePart = strings.TrimSpace(timePart[:len(timePart)-2])
		} else if strings.HasSuffix(up, "AM") {
			am = true
			timePart = strings.TrimSpace(timePart[:len(timePart)-2])
		}
		f := strings.Split(timePart, ":")
		if len(f) < 2 || len(f) > 3 {
			return 0, "", false
		}
		h, err1 := strconv.Atoi(f[0])
		mi, err2 := strconv.Atoi(f[1])
		sec := 0.0
		var err3 error
		if len(f) == 3 {
			sec, err3 = strconv.ParseFloat(f[2], 64)
		}
		if err1 != nil || err2 != nil || err3 != nil || h < 0 || mi < 0 || mi > 59 || sec < 0 || sec >= 60 {
			return 0, "", false
		}
		if (pm || am) && (h < 1 || h > 12) {
			return 0, "", false
		}
		if pm && h < 12 {
			h += 12
		}
		if am && h == 12 {
			h = 0
		}
		if h > 23 && !haveDate {
			if h > 9999 {
				return 0, "", false
			}
		} else if h > 23 {
			return 0, "", false
		}
		serial += (float64(h)*3600 + float64(mi)*60 + sec) / 86400
		switch {
		case haveDate:
			code += " h:mm"
			if len(f) == 3 {
				code += ":ss"
			}
		case len(f) == 3:
			code = "h:mm:ss"
		default:
			code = "h:mm"
		}
	}
	return serial, code, true
}

func daysIn(y, m int) (int, int) {
	switch m {
	case 4, 6, 9, 11:
		return m, 30
	case 2:
		if y%4 == 0 && (y%100 != 0 || y%400 == 0) {
			return m, 29
		}
		return m, 28
	}
	return m, 31
}
