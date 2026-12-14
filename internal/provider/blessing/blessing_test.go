package blessing

import "testing"

func TestParseCSL(t *testing.T) {
	cases := []struct {
		in   string
		hash string
		slim bool
	}{
		{`{"username":"a","skins":{"default":"abc123"},"cape":null}`, "abc123", false},
		{`{"skins":{"slim":"def456","default":null}}`, "def456", true},
		{`{"skins":{"default":null,"slim":"def456"}}`, "def456", true},
		{`{"skins":{"slim":"aa","default":"bb"}}`, "aa", true}, // first model wins, as in CustomSkinLoader
		{`{"skin":"cafe01"}`, "cafe01", false},
		{`{"skins":{"default":"../etc"}}`, "", false},
		{`{}`, "", false},
		{`not json`, "", false},
	}
	for _, c := range cases {
		h, s := parseCSL([]byte(c.in))
		if h != c.hash || s != c.slim {
			t.Errorf("parseCSL(%s) = %q, %v; want %q, %v", c.in, h, s, c.hash, c.slim)
		}
	}
}
