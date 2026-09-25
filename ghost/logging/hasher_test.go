package logging

import "testing"

func TestHashLogMessage(t *testing.T) {
	t.Parallel()

	t.Run("console format", func(t *testing.T) {
		s1 := `✕ Connect to Azazel="[/ip4/12.1.1.1/tcp/41231 /ip4/192.168.3.21/tcp/41231]"`
		s2 := `✕ Connect to Azazel="[/ip4/192.168.3.21/tcp/41231 /ip4/12.1.1.1/tcp/41231]"`
		s3 := `✕ Connect to zAazel="[/ip4/12.1.1.1/tcp/41231 /ip4/192.168.3.21/tcp/41231]"`

		if hashLogMessage(s1) != hashLogMessage(s2) {
			t.Errorf("❌ hash(s1) != hash(s2), s1: %q, s2: %q", s1, s2)
		}

		if hashLogMessage(s1) == hashLogMessage(s3) {
			t.Errorf("❌ hash(s1) == hash(s3), s1: %q, s3: %q", s1, s3)
		}

		if hashLogMessage(s2) == hashLogMessage(s3) {
			t.Errorf("❌ hash(s2) == hash(s3), s2: %q, s3: %q", s2, s3)
		}
	})

	t.Run("web client format", func(t *testing.T) {
		s1 := `✕ Connect to Azazel: [/ip4/12.1.1.1/tcp/41231 /ip4/192.168.3.21/tcp/41231]`
		s2 := `✕ Connect to Azazel: [/ip4/192.168.3.21/tcp/41231 /ip4/12.1.1.1/tcp/41231]`
		s3 := `✕ Connect to zAazel: [/ip4/12.1.1.1/tcp/41231 /ip4/192.168.3.21/tcp/41231]`

		if hashLogMessage(s1) != hashLogMessage(s2) {
			t.Errorf("❌ hash(s1) != hash(s2), s1: %q, s2: %q", s1, s2)
		}

		if hashLogMessage(s1) == hashLogMessage(s3) {
			t.Errorf("❌ hash(s1) == hash(s3), s1: %q, s3: %q", s1, s3)
		}

		if hashLogMessage(s2) == hashLogMessage(s3) {
			t.Errorf("❌ hash(s2) == hash(s3), s2: %q, s3: %q", s2, s3)
		}
	})
}
