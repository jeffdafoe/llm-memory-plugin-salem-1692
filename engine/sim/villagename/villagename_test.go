package villagename

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// The installer asks for the name before Go is there, so it has the rules a second time.
func TestInstallerHasTheSameRulesForAVillageName(t *testing.T) {
	data, err := os.ReadFile("../../../infrastructure/tasks/load-secrets.yml")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{
		`match("` + strings.ReplaceAll(shape.String(), "(?:", "(") + `")`,
		fmt.Sprintf("new_village_name | length <= %d", MaxLen),
		`not search('` + strings.ReplaceAll(wordOf.String(), `\`, `\\`) + `')`,
		"not in ['" + strings.ToLower(Boston) + "', '" + strings.ToLower(SalemTown) + "']",
	} {
		if !strings.Contains(string(data), rule) {
			t.Errorf("load-secrets.yml does not have %s", rule)
		}
	}
}

// The same names as in TestVillageSlug of llm-memory-api, which makes the folders.
func TestSlugIsTheFolderOfLLMMemory(t *testing.T) {
	for in, want := range map[string]string{"Beverly": "beverly", "St Johns": "st-johns", "St-Johns": "st-johns", "Martha's Vineyard": "marthas-vineyard"} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}
