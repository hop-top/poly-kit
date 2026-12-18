package redact_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"hop.top/kit/go/core/redact"
)

// ipv6Redactor runs the vendored ipv6 rule alone, so a case shows what
// that rule covers without the ipv4 rule filling in a dotted tail.
func ipv6Redactor(t *testing.T) *redact.Redactor {
	t.Helper()
	rules, err := redact.LoadPresidio(redact.DefaultPresidioPath())
	require.NoError(t, err)
	r := redact.New()
	for _, rule := range rules {
		if rule.ID() == "ipv6" {
			r.AddRules(rule)
		}
	}
	require.Equal(t, 1, r.Stats().Rules, "vendored corpus must carry one ipv6 rule")
	_, err = r.SetReplacement(redact.Tag)
	require.NoError(t, err)
	return r
}

func TestIPv6Rule_RedactsWholeAddress(t *testing.T) {
	r := ipv6Redactor(t)
	for _, addr := range []string{
		"fe80::1",
		"2001:db8::8a2e:370:7334",
		"2001:db8:85a3::8a2e:370:7334",
		"::1",
		"::2:3:4:5:6:7:8",
		"1:2:3:4:5:6:7::",
		"1::8",
		"2001:0db8:85a3:0000:0000:8a2e:0370:7334",
		"FE80::ABCD:EF01",
		"::ffff:192.0.2.1",
		"::192.0.2.1",
		"64:ff9b::192.0.2.1",
		"0:0:0:0:0:ffff:192.0.2.1",
		"fe80::1%eth0",
	} {
		for _, frame := range [][2]string{{"", ""}, {"addr ", " up"}, {"[", "]:443"}, {"(", ")."}} {
			in := frame[0] + addr + frame[1]
			assert.Equal(t, frame[0]+"<IP>"+frame[1], r.Apply(in), "input %q", in)
		}
	}
}

func TestIPv6Rule_LeavesNonAddresses(t *testing.T) {
	r := ipv6Redactor(t)
	for _, in := range []string{
		"std::vector",
		"Foo::Bar",
		"Vec::new()",
		"self::config",
		"12:34:56",
		"23:59:59.123",
		"00:1A:2B:3C:4D:5E",
		"00-1A-2B-3C-4D-5E",
		"ratio 3:2",
		"::",
		"bind :: port",
		"f :: Int -> Int",
		"a :: b",
		"(::)",
	} {
		assert.Equal(t, in, r.Apply(in), "input %q", in)
	}
}
