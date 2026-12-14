package provider

import "testing"

func TestParseUUID(t *testing.T) {
	ok := map[string]string{
		"069a79f4-44e9-4726-a5be-fca90e38aaf5": "069a79f444e94726a5befca90e38aaf5",
		"069A79F444E94726A5BEFCA90E38AAF5":     "069a79f444e94726a5befca90e38aaf5",
	}
	for in, want := range ok {
		if got, good := ParseUUID(in); !good || got != want {
			t.Errorf("ParseUUID(%q) = %q, %v", in, got, good)
		}
	}
	for _, in := range []string{"", "Notch", "069a79f4-44e9-4726-a5be-fca90e38aaf", "069a79f444e94726a5befca90e38aaz5", "069a79f4_44e9-4726-a5be-fca90e38aaf5", "069a79f444e94726a5befca90e38aaf55"} {
		if _, good := ParseUUID(in); good {
			t.Errorf("ParseUUID(%q) accepted", in)
		}
	}
}

func TestParseTextureID(t *testing.T) {
	for in, want := range map[string]string{"tid:123": "123", "TID:0042": "42", "tid:0": "0"} {
		if got, ok := ParseTextureID(in); !ok || got != want {
			t.Errorf("ParseTextureID(%q) = %q, %v", in, got, ok)
		}
	}
	for _, in := range []string{"tid:", "tid:12a", "tid:12345678901", "uid:1", "Notch"} {
		if _, ok := ParseTextureID(in); ok {
			t.Errorf("ParseTextureID(%q) accepted", in)
		}
	}
}
