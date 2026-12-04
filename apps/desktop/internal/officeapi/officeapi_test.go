package officeapi

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/rs/zerolog"

	"clarae/apps/desktop/internal/app"
	"clarae/apps/desktop/internal/office/opc"
	"clarae/apps/desktop/internal/rpc"
)

func dispatcherOf(t *testing.T, services []any) *rpc.Dispatcher {
	t.Helper()
	d := rpc.New()
	for _, s := range services {
		if err := d.Register(s); err != nil {
			t.Fatalf("the dispatcher cannot expose %T: %v", s, err)
		}
	}
	return d
}

func coreServices() []any {
	return app.New(app.Options{Logger: zerolog.Nop(), Version: "test"}).Services()
}

func TestBlankThroughTheDispatcher(t *testing.T) {
	d := dispatcherOf(t, Services(NewOffice()))
	out, err := d.Call("OfficeAPI", "Blank", `["sheet"]`)
	if err != nil {
		t.Fatal(err)
	}
	var doc BlankDocument
	if err := json.Unmarshal([]byte(out), &doc); err != nil || doc.Ext != ".xlsx" {
		t.Fatalf("%s %v", out, err)
	}
	data, err := base64.StdEncoding.DecodeString(doc.Data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := opc.Open(data, opc.Limits{}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Call("OfficeAPI", "Blank", `["nope"]`); err == nil || !strings.HasPrefix(err.Error(), "invalid:") {
		t.Fatalf("unknown kind: %v", err)
	}
	kinds, err := d.Call("OfficeAPI", "Kinds", "[]")
	if err != nil || kinds != `["cad","deck","sheet","textdoc"]` {
		t.Fatalf("Kinds = %s %v", kinds, err)
	}
}

func TestServiceNamesMatchServices(t *testing.T) {
	var got []string
	for _, s := range Services(NewOffice()) {
		got = append(got, reflect.TypeOf(s).Elem().Name())
	}
	if !reflect.DeepEqual(got, ServiceNames()) {
		t.Fatalf("Services %v, ServiceNames %v", got, ServiceNames())
	}
}

// The two WebAssembly modules answer disjoint sets of services (ADR-0074 §6): a service is in the
// core or in the office module, never in both and never in neither.
func TestCoreAndOfficeServicesAreDisjoint(t *testing.T) {
	core := dispatcherOf(t, coreServices()).Methods()
	office := dispatcherOf(t, Services(NewOffice())).Methods()
	if len(office) == 0 {
		t.Fatal("the office module has no service")
	}
	for name := range office {
		if _, both := core[name]; both {
			t.Errorf("%s is in both modules", name)
		}
	}
}

// Core dispatcher plus office dispatcher is exactly what the generated bindings declare: the UI
// can call every binding, and every service of either module has a binding.
func TestModulesTogetherMatchTheGeneratedBindings(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "..", "packages", "workbench", "wailsjs", "go", "app")
	files, _ := filepath.Glob(filepath.Join(dir, "*.d.ts"))
	if len(files) == 0 {
		if os.Getenv("CLARAE_REQUIRE_BINDINGS") != "" {
			t.Fatal("packages/workbench/wailsjs is not generated (task wailsjs)")
		}
		t.Skip("packages/workbench/wailsjs is not generated (task wailsjs)")
	}
	exposed := dispatcherOf(t, coreServices()).Methods()
	for name, methods := range dispatcherOf(t, Services(NewOffice())).Methods() {
		exposed[name] = methods
	}
	fn := regexp.MustCompile(`(?m)^export function (\w+)\(`)
	declared := map[string][]string{}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		service := strings.TrimSuffix(filepath.Base(f), ".d.ts")
		for _, m := range fn.FindAllSubmatch(data, -1) {
			declared[service] = append(declared[service], string(m[1]))
		}
		sort.Strings(declared[service])
	}
	if !reflect.DeepEqual(declared, exposed) {
		for service, want := range declared {
			if !reflect.DeepEqual(exposed[service], want) {
				t.Errorf("%s: bindings declare %v, the modules expose %v (run task gen)", service, want, exposed[service])
			}
		}
		for service := range exposed {
			if _, ok := declared[service]; !ok {
				t.Errorf("%s: exposed by a module but missing from the generated bindings (run task gen)", service)
			}
		}
	}
	// The list the web host routes by (generated next to the bindings) names exactly the office services.
	raw, err := os.ReadFile(filepath.Join(dir, "..", "office-services.json"))
	if err != nil {
		t.Fatalf("the office services list is not generated: %v", err)
	}
	var listed []string
	if err := json.Unmarshal(raw, &listed); err != nil || !reflect.DeepEqual(listed, ServiceNames()) {
		t.Fatalf("office-services.json = %s (%v), want %v", raw, err, ServiceNames())
	}
}
