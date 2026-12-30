package geoip

import (
	"context"
	"fmt"
	"strings"
)

// IPAPICo — https://ipapi.co/
// 免费 30k/month 无 key，可选 apiKey 提升额度
//   GET https://ipapi.co/{ip}/json/ [?key=KEY]
type IPAPICo struct {
	apiKey string
}

func NewIPAPICo(apiKey string) *IPAPICo { return &IPAPICo{apiKey: apiKey} }

func (p *IPAPICo) Name() string { return "ipapi.co" }

type ipapicoResp struct {
	IP          string  `json:"ip"`
	Error       bool    `json:"error"`
	Reason      string  `json:"reason"`
	CountryCode string  `json:"country_code"`
	CountryName string  `json:"country_name"`
	Region      string  `json:"region"`
	City        string  `json:"city"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	Timezone    string  `json:"timezone"`
	Org         string  `json:"org"`
	ASN         string  `json:"asn"`
}

func (p *IPAPICo) Lookup(ctx context.Context, ip string) (*IPInfo, error) {
	url := fmt.Sprintf("https://ipapi.co/%s/json/", ip)
	if p.apiKey != "" {
		url += "?key=" + p.apiKey
	}
	var r ipapicoResp
	if err := httpGetJSON(ctx, url, &r); err != nil {
		return nil, err
	}
	if r.Error {
		return nil, fmt.Errorf("ipapi.co: %s", r.Reason)
	}
	if r.CountryCode == "" {
		return nil, ErrProviderEmpty
	}
	return &IPInfo{
		IP:          ip,
		Country:     strings.ToUpper(r.CountryCode),
		CountryName: r.CountryName,
		Region:      r.Region,
		City:        r.City,
		Latitude:    r.Latitude,
		Longitude:   r.Longitude,
		Timezone:    r.Timezone,
		Org:         r.Org,
		ISP:         r.Org,
		ASN:         r.ASN,
	}, nil
}
