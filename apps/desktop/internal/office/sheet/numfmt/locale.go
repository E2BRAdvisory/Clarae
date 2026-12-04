// Package numfmt applies spreadsheet number formats (ECMA-376 Part 1 §18.8.31) to numbers, dates and
// text, with the names and separators of a small locale, and converts between serial dates and
// calendar dates (the 1900 system with its leap-year error, and the 1904 system).
package numfmt

import (
	"math"
	"time"
)

// Locale holds what a format code leaves to the language of the interface.
type Locale struct {
	Tag         string
	Decimal     string
	Thousand    string
	Months      [12]string
	MonthsShort [12]string
	Days        [7]string // Sunday first
	DaysShort   [7]string
	AM, PM      string
	ShortDate   string // the format code of built-in format 14
	DMY         bool   // day before month in a typed date
	True, False string
	ListSep     string
}

// EN is the English (US) locale.
var EN = &Locale{
	Tag: "en", Decimal: ".", Thousand: ",",
	Months:      [12]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
	MonthsShort: [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
	Days:        [7]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"},
	DaysShort:   [7]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"},
	AM:          "AM", PM: "PM", ShortDate: "m/d/yyyy", True: "TRUE", False: "FALSE", ListSep: ",",
}

// IT is the Italian locale.
var IT = &Locale{
	Tag: "it", Decimal: ",", Thousand: ".",
	Months:      [12]string{"gennaio", "febbraio", "marzo", "aprile", "maggio", "giugno", "luglio", "agosto", "settembre", "ottobre", "novembre", "dicembre"},
	MonthsShort: [12]string{"gen", "feb", "mar", "apr", "mag", "giu", "lug", "ago", "set", "ott", "nov", "dic"},
	Days:        [7]string{"domenica", "lunedì", "martedì", "mercoledì", "giovedì", "venerdì", "sabato"},
	DaysShort:   [7]string{"dom", "lun", "mar", "mer", "gio", "ven", "sab"},
	AM:          "AM", PM: "PM", ShortDate: "dd/mm/yyyy", DMY: true, True: "VERO", False: "FALSO", ListSep: ";",
}

// ForLang returns the locale of a language tag ("it", "it-IT", "en"...); English for any other.
func ForLang(tag string) *Locale {
	if len(tag) >= 2 && (tag[:2] == "it" || tag[:2] == "IT") {
		return IT
	}
	return EN
}

var base1900 = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
var base1904 = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)

// FromSerial converts the integer part of a serial date. weekday is 0 for Sunday. In the 1900 system
// serial 60 is the non-existent 29 February 1900 and serial 0 is "January 0": both are reported as
// Excel shows them. ok is false for a serial that is negative (1900) or out of the supported years.
func FromSerial(serial float64, date1904 bool) (y, m, d, weekday int, ok bool) {
	if math.IsNaN(serial) || math.IsInf(serial, 0) || serial >= 2958466 || serial < -657000 {
		return 0, 0, 0, 0, false
	}
	days := int(math.Floor(serial))
	if date1904 {
		t := base1904.AddDate(0, 0, days)
		return t.Year(), int(t.Month()), t.Day(), int(t.Weekday()), true
	}
	if days < 0 {
		return 0, 0, 0, 0, false
	}
	weekday = ((days-1)%7 + 7 + 1 - 1) % 7 // serial 1 is a Sunday for Excel
	switch {
	case days == 0:
		return 1900, 1, 0, weekday, true
	case days == 60:
		return 1900, 2, 29, weekday, true
	case days < 60:
		t := time.Date(1899, 12, 31, 0, 0, 0, 0, time.UTC).AddDate(0, 0, days)
		return t.Year(), int(t.Month()), t.Day(), weekday, true
	}
	t := base1900.AddDate(0, 0, days)
	return t.Year(), int(t.Month()), t.Day(), weekday, true
}

// ToSerial converts a calendar date, normalising out-of-range months and days as DATE does.
func ToSerial(y, m, d int, date1904 bool) float64 {
	if date1904 {
		t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
		return math.Floor(t.Sub(base1904).Hours() / 24)
	}
	if y == 1900 && m == 2 && d == 29 {
		return 60
	}
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	days := math.Floor(t.Sub(base1900).Hours() / 24)
	if t.Before(time.Date(1900, 3, 1, 0, 0, 0, 0, time.UTC)) {
		days--
	}
	return days
}
