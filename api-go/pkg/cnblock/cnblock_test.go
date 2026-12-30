package cnblock

import (
	"encoding/binary"
	"net/netip"
	"testing"
)

func TestIsMainlandChinaIPAndExemptions(t *testing.T) {
	v4n, v6n := Stats()
	if v4n < 4000 || v6n < 1000 {
		t.Fatalf("expected full offline CN CIDR tables loaded, got ipv4=%d ipv6=%d", v4n, v6n)
	}

	// Real Mainland China public IPs (DNS / Telecom / AliCloud / Baidu + IPv4-mapped IPv6 + CN IPv6)
	blocked := []string{
		"114.114.114.114",
		"223.5.5.5",
		"119.29.29.29",
		"180.76.76.76",
		"::ffff:223.5.5.5",
		"2400:3200::1", // AliDNS China IPv6
	}
	for _, ip := range blocked {
		if !IsMainlandChinaIP(ip) {
			t.Fatalf("expected Mainland China IP %s to be BLOCKED", ip)
		}
	}

	// Non-Mainland IPs (US, HK, TW, JP, loopback, private LAN) MUST NOT be blocked
	allowed := []string{
		"8.8.8.8",
		"1.1.1.1",
		"203.198.23.1", // HK
		"168.95.1.1",   // TW
		"210.130.1.1",  // JP
		"127.0.0.1",
		"::1",
		"192.168.1.100",
		"10.0.0.1",
		"172.16.0.1",
	}
	for _, ip := range allowed {
		if IsMainlandChinaIP(ip) {
			t.Fatalf("expected non-Mainland IP %s to be ALLOWED", ip)
		}
	}

	// Edge CF-IPCountry: CN header must block immediately when passed by trusted caller
	if !IsMainlandChinaRequest("192.0.2.1", "CN") {
		t.Fatalf("CF-IPCountry: CN must be blocked")
	}
	if IsMainlandChinaRequest("192.0.2.1", "HK") {
		t.Fatalf("CF-IPCountry: HK should not be blocked")
	}
}

func TestIPv6NestedAndAdjacentPrefixMerging(t *testing.T) {
	// Nested < /64 parent prefix containing a narrower /48 prefix + adjacent /48 prefixes
	raw := []byte("2400:3200::/32\n2400:3200:1000::/48\n2409:8000::/48\n2409:8000:1::/48\n")
	ranges := parseIPv6Zones(raw)
	if len(ranges) != 2 {
		t.Fatalf("expected nested & adjacent IPv6 prefixes merged into 2 disjoint ranges, got %d: %+v", len(ranges), ranges)
	}

	check := func(ip string, want bool) {
		t.Helper()
		addr := netip.MustParseAddr(ip)
		b := addr.As16()
		hi := binary.BigEndian.Uint64(b[0:8])
		lo := binary.BigEndian.Uint64(b[8:16])
		if got := containsIPv6(ranges, hi, lo); got != want {
			t.Fatalf("containsIPv6(%s)=%v, want %v", ip, got, want)
		}
	}

	// Regression: IP inside parent /32 AFTER a narrower /48 sub-prefix must still match!
	check("2400:3200:2000::1", true)
	check("2400:3200:ffff:ffff:ffff:ffff:ffff:ffff", true)
	check("2400:3201::1", false)
	// Adjacent /48s merged cleanly
	check("2409:8000:0::1", true)
	check("2409:8000:1::1", true)
	check("2409:8000:2::1", false)
}
