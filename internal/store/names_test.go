package store

import (
	"context"
	"strings"
	"testing"
)

func TestNamesRefuseCharactersThatCannotBeSeen(t *testing.T) {
	st := openTemp(t)
	for _, bad := range []string{"a\x00b", "a\nb", "a\x07b", "a\u202eb", "a\u2066b", "a\u2067b", "a\u2028b"} {
		if _, err := st.CreateTarget(context.Background(), Target{Kind: KindFolder, Name: bad}); err == nil || !strings.Contains(err.Error(), "cannot be seen") {
			t.Errorf("the name %q must be refused with a readable message, got %v", bad, err)
		}
	}
	for _, good := range []string{"Büro 3. Stock", "東京", "👩‍💻 Pult", "نقطة"} {
		if _, err := st.CreateTarget(context.Background(), Target{Kind: KindFolder, Name: good}); err != nil {
			t.Errorf("the name %q is fine: %v", good, err)
		}
	}
}
