package pg

import (
	"bytes"
	"log"
	"strings"
	"testing"
)

// A bad name or no id does not stop the village (LLM-1541): the engine says so in its
// log, uses "Salem", and makes no id of its own.
func TestBuildSettings_VillageNameAndID(t *testing.T) {
	const id = "0b5c1f0e-6f0a-4a83-9d63-0b7f3f1c2d4e"
	for _, tc := range []struct {
		values           map[string]string
		name, id, inLogs string
	}{
		{map[string]string{"village_id": id}, "Salem", id, ""},
		{map[string]string{"village_name": "Beverly", "village_id": id}, "Beverly", id, ""},
		{map[string]string{"village_name": "Isle of Wight", "village_id": id}, "Salem", id, "village_name"},
		{map[string]string{}, "Salem", "", "no id"},
		{map[string]string{"village_id": "beverly"}, "Salem", "", "no id"},
	} {
		var said bytes.Buffer
		old := log.Writer()
		log.SetOutput(&said)
		s := buildSettings(tc.values)
		log.SetOutput(old)
		if s.VillageName != tc.name || s.VillageID != tc.id {
			t.Errorf("%v: %q %q", tc.values, s.VillageName, s.VillageID)
		}
		if got := said.String(); !strings.Contains(got, tc.inLogs) || tc.inLogs == "" && got != "" {
			t.Errorf("%v: the log says %q", tc.values, got)
		}
	}
}
