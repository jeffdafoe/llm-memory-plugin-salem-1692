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
