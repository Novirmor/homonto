package catalog

import (
	"io/fs"
	"reflect"
	"sort"
	"testing"

	embedded "github.com/Novirmor/homonto/catalog"
)

// TestNew_CatalogShipsOnlyNativeFrameworks pins the shipped-framework
// surface: the embedded catalog carries exactly the homonto-native
// packages — engines, the h GitHub workflow and four domain experts — (plus loose
// skills/commands indexed
// separately). comet, openspec, and superpowers were removed deliberately —
// a third-party framework reappearing here is a packaging regression, not a
// feature. (Ranged-dep and capability mechanics keep their fstest coverage
// in version_test.go and capabilities_test.go; no shipped framework
// exercises them anymore.)
func TestNew_CatalogShipsOnlyNativeFrameworks(t *testing.T) {
	if _, err := New(); err != nil {
		t.Fatalf("embedded catalog failed to load: %v", err)
	}
	var names []string
	for _, group := range []string{"engines", "workflows", "experts"} {
		entries, err := fs.ReadDir(embedded.FS, group)
		if err != nil {
			t.Fatalf("reading embedded %s dir: %v", group, err)
		}
		for _, e := range entries {
			if e.IsDir() {
				names = append(names, e.Name())
			}
		}
	}
	sort.Strings(names)
	if want := []string{"architecture", "database", "h", "no", "onto", "security", "to", "ui-ux"}; !reflect.DeepEqual(names, want) {
		t.Errorf("shipped frameworks = %v, want exactly %v", names, want)
	}
}
