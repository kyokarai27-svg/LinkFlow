package geoip

import (
	"context"
	"fmt"
	"strings"
)

// IP2Location — https://www.ip2location.io/
// 免费 500/天(无 key),含 key 30k/月
//   GET https://api.ip2location.io/?ip={ip}[&key=KEY]
type IP2Location struct {
	apiKey string
}

func NewIP2Location(apiKey string) *IP2Location { return &IP2Location{apiKey: apiKey} }

func (p *IP2Location) Name() string { return "ip2location" }

type ip2locationResp struct {
	IP          string  `json:"ip"`
	CountryCode string  `json:"country_code"`
	CountryName string  `json:"country_name"`
	RegionName  string  `json:"region_name"`
	CityName    string  `json:"city_name"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	ZipCode     string  `json:"zip_code"`
	TimeZone    string  `json:"time_zone"`
	ASN         string  `json:"asn"`
	AS          string  `json:"as"`
	IsProxy     bool    `json:"is_proxy"`
	Error       struct {
		ErrorCode    int    `json:"error_code"`
		ErrorMessage string `json:"error_message"`
	} `json:"error"`
}

func (p *IP2Location) Lookup(ctx context.Context, ip string) (*IPInfo, error) {
	url := fmt.Sprintf("https://api.ip2location.io/?ip=%s", ip)
	if p.apiKey != "" {
		url += "&key=" + p.apiKey
	}
	var r ip2locationResp
	if err := httpGetJSON(ctx, url, &r); err != nil {
		return nil, err
	}
	if r.Error.ErrorCode != 0 {
		return nil, fmt.Errorf("ip2location: %s", r.Error.ErrorMessage)
	}
	if r.CountryCode == "" {
		return nil, ErrProviderEmpty
	}
	asn := ""
	if r.ASN != "" {
		asn = "AS" + r.ASN + " " + r.AS
	}
	return &IPInfo{
		IP:          ip,
		Country:     strings.ToUpper(r.CountryCode),
		CountryName: r.CountryName,
		Region:      r.RegionName,
		City:        r.CityName,
		Latitude:    r.Latitude,
		Longitude:   r.Longitude,
		Timezone:    r.TimeZone,
		ASN:         asn,
		Org:         r.AS,
		ISP:         r.AS,
		IsProxy:     r.IsProxy,
	}, nil
}
