package classifier

import (
	"testing"

	"demosite-api/model"
)

func TestResolveOfflineISPRules(t *testing.T) {
	cases := []struct {
		asn, isp, org string
		wantCat       string
	}{
		{"AS55836", "Reliance Jio Infocomm Limited", "Reliance Jio", model.IspCategoryMobile},
		{"AS45609", "Bharti Airtel Limited", "Bharti Airtel", model.IspCategoryMobile},
		{"AS24560", "Bharti Airtel Ltd., Telemedia Services", "", model.IspCategoryResidential},
		{"AS39832", "Opera Software AS", "Opera Software", model.IspCategoryProxy},
		{"AS13335", "Cloudflare, Inc.", "Cloudflare", model.IspCategoryHosting},
		{"AS132203", "Tencent Cloud Computing", "Tencent", model.IspCategoryHosting},
		{"AS14593", "Space Exploration Technologies Corporation", "Starlink Chile SpA", model.IspCategoryResidential},
		{"AS52341", "WOM SpA", "WOM SpA", model.IspCategoryMobile},
		{"AS999999", "Random Cloud Hosting LLC", "VPS Hosting", model.IspCategoryHosting},
		{"AS999998", "NordVPN Services", "NordVPN", model.IspCategoryVPN},
		{"AS999997", "Directv Chile Television Limitada", "Broadband Cable", model.IspCategoryResidential},
	}

	for _, tc := range cases {
		r := ResolveOffline(tc.asn, tc.isp, tc.org)
		if !r.Found || r.Category != tc.wantCat {
			t.Errorf("ResolveOffline(%q, %q) = (%v, %q), want %q", tc.asn, tc.isp, r.Found, r.Category, tc.wantCat)
		}
	}
}
