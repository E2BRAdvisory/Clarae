package calc

import "testing"

// Every function the engine evaluates is documented, and the documented arity fits what the engine
// accepts.
func TestCatalogCoversTheRegistry(t *testing.T) {
	doc := map[string]FuncInfo{}
	for _, f := range Catalog() {
		if _, dup := doc[f.Name]; dup {
			t.Errorf("%s is documented twice", f.Name)
		}
		doc[f.Name] = f
		if f.Signature == "" || f.Category == "" {
			t.Errorf("%s: empty signature or category", f.Name)
		}
	}
	for name, def := range funcs {
		if def.never {
			if _, ok := doc[name]; ok {
				t.Errorf("%s is never evaluated and must not be offered", name)
			}
			continue
		}
		f, ok := doc[name]
		if !ok {
			t.Errorf("%s is registered but has no entry in funcDocs", name)
			continue
		}
		if def.min > f.MinArgs {
			t.Errorf("%s: the engine requires %d arguments, the signature only %d", name, def.min, f.MinArgs)
		}
		if def.max >= 0 && (f.MaxArgs < 0 || f.MaxArgs > def.max) {
			t.Errorf("%s: the signature allows %d arguments, the engine %d", name, f.MaxArgs, def.max)
		}
	}
	for name := range doc {
		if _, ok := funcs[name]; !ok {
			t.Errorf("%s is documented but not registered", name)
		}
	}
}

func TestCatalogSignatures(t *testing.T) {
	var v FuncInfo
	for _, f := range Catalog() {
		if f.Name == "VLOOKUP" {
			v = f
		}
	}
	if v.Signature != "VLOOKUP(lookup_value, table_array, col_index_num, [range_lookup])" || v.MinArgs != 3 || v.MaxArgs != 4 || v.Category != "lookup" {
		t.Fatalf("%+v", v)
	}
	for name, want := range map[string][2]int{"SUM": {1, -1}, "PI": {0, 0}, "SUMIFS": {3, -1}, "IF": {2, 3}, "TEXTJOIN": {3, -1}} {
		for _, f := range Catalog() {
			if f.Name == name && (f.MinArgs != want[0] || f.MaxArgs != want[1]) {
				t.Errorf("%s: %d..%d", name, f.MinArgs, f.MaxArgs)
			}
		}
	}
}
