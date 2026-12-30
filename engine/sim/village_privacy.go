package sim

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// village_privacy.go — LLM-1036. The owner's privacy policy is the setting privacy_policy, in
// markdown, as in llm-memory-api. It names him, his hosting and the companies that run his
// villagers' AI models, so it cannot be in the repository. httpapi/privacy.go makes the page.

// PrivacyPolicySettingKey is the row of the setting table.
const PrivacyPolicySettingKey = "privacy_policy"

// MaxPrivacyPolicyBytes is far more than a policy needs.
const MaxPrivacyPolicyBytes = 48 << 10

func setPrivacyPolicy(s *WorldSettings, raw string) error {
	switch {
	case len(raw) > MaxPrivacyPolicyBytes:
		return fmt.Errorf("a privacy policy has at most %d bytes, and this has %d", MaxPrivacyPolicyBytes, len(raw))
	case !utf8.ValidString(raw) || strings.ContainsRune(raw, 0): // PostgreSQL would refuse every save
		return errors.New("this is not a text")
	}
	s.PrivacyPolicy = raw
	return nil
}

// PrivacyPolicy is the policy as of the last published snapshot, or "". Any goroutine may ask.
func (w *World) PrivacyPolicy() string {
	if s := w.Published(); s != nil {
		return s.PrivacyPolicy
	}
	return ""
}
