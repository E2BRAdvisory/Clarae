package opc

import (
	"path"
	"strings"
)

// ContentTypesName is the part that lists the content types, a ZIP entry of every package.
const ContentTypesName = "[Content_Types].xml"

// RelsContentType is the content type of every relationships part.
const RelsContentType = "application/vnd.openxmlformats-package.relationships+xml"

// canonical is the key of a part name: without the leading slash, folded to lower case.
func canonical(name string) string {
	return strings.ToLower(strings.TrimPrefix(name, "/"))
}

// checkName refuses a ZIP entry name that is not a safe part name: empty, absolute, with a
// backslash or a control character, or with an empty, "." or ".." segment. A trailing slash (a
// directory entry) is the caller's business.
func checkName(name string) error {
	if name == "" {
		return invalid("empty part name")
	}
	if len(name) > 1024 {
		return invalid("part name is too long")
	}
	if strings.HasPrefix(name, "/") {
		return invalid("absolute part name %q", name)
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f || r == '\\' {
			return invalid("part name %q has a backslash or a control character", name)
		}
	}
	// A Windows drive or volume ("C:") is no part name either.
	if len(name) >= 2 && name[1] == ':' {
		return invalid("part name %q names a volume", name)
	}
	for _, seg := range strings.Split(name, "/") {
		switch seg {
		case "", ".", "..":
			return invalid("part name %q has an empty, \".\" or \"..\" segment", name)
		}
	}
	return nil
}

// RelsName is the name of the relationships part of source ("" for the package itself):
// "_rels/.rels", or "xl/_rels/workbook.xml.rels" for "xl/workbook.xml".
func RelsName(source string) string {
	source = strings.TrimPrefix(source, "/")
	if source == "" {
		return "_rels/.rels"
	}
	dir, base := path.Split(source)
	return dir + "_rels/" + base + ".rels"
}

// SourceOfRels is the inverse of RelsName: the source a relationships part belongs to, and false
// if name is not a relationships part.
func SourceOfRels(name string) (string, bool) {
	name = strings.TrimPrefix(name, "/")
	if strings.EqualFold(name, "_rels/.rels") {
		return "", true
	}
	dir, base := path.Split(name)
	if !strings.HasSuffix(strings.ToLower(base), ".rels") || !strings.HasSuffix(strings.ToLower(dir), "_rels/") {
		return "", false
	}
	return dir[:len(dir)-len("_rels/")] + base[:len(base)-len(".rels")], true
}

// ResolveTarget turns the Target of an internal relationship of source into a part name. It
// returns false for an external target, or one that climbs out of the package.
func ResolveTarget(source string, r Relationship) (string, bool) {
	if strings.EqualFold(r.TargetMode, "External") || r.Target == "" {
		return "", false
	}
	t := strings.ReplaceAll(r.Target, "\\", "/")
	if i := strings.IndexAny(t, "#?"); i >= 0 {
		t = t[:i]
	}
	var full string
	if strings.HasPrefix(t, "/") {
		full = path.Clean(strings.TrimPrefix(t, "/"))
	} else {
		full = path.Join(path.Dir(strings.TrimPrefix(source, "/")), t) // "..": climbs out
	}
	if full == "" || full == "." || full == ".." || strings.HasPrefix(full, "../") {
		return "", false
	}
	return full, true
}
