package geoip

import (
	"context"
	"fmt"
	"strings"
)

// IPLocate — https://www.iplocate.io/
// 免费 1k/天(无 key),含 key 50 req/min
//   GET https://www.iplocate.io/api/lookup/{ip}
type IPLocate struct {
	apiKey string
}

func NewIPLocate(apiKey string) *IPLocate { return &IPLocate{apiKey: apiKey} }

func (p *IPLocate) Name() string { return "iplocate" }

type iplocateResp struct {
	IP           string  `json:"ip"`
	Country      string  `json:"country"`
	CountryCode  string  `json:"country_code"`
	Continent    string  `json:"continent"`
	City         string  `json:"city"`
	Latitude     float64 `json:"latitude"`
	Longitude    float64 `json:"longitude"`
	TimeZone     string  `json:"time_zone"`
	PostalCode   string  `json:"postal_code"`
	Org          string  `json:"org"`
	ASN          string  `json:"asn"`
	Subdivision  string  `json:"subdivision"`
}

func (p *IPLocate) Lookup(ctx context.Context, ip string) (*IPInfo, error) {
	url := fmt.Sprintf("https://www.iplocate.io/api/lookup/%s", ip)
	if p.apiKey != "" {
		url += "?apikey=" + p.apiKey
	}
	var r iplocateResp
	if err := httpGetJSON(ctx, url, &r); err != nil {
		return nil, err
	}
	if r.CountryCode == "" {
		return nil, ErrProviderEmpty
	}
	return &IPInfo{
		IP:          ip,
		Country:     strings.ToUpper(r.CountryCode),
		CountryName: r.Country,
		Region:      r.Subdivision,
		City:        r.City,
		Latitude:    r.Latitude,
		Longitude:   r.Longitude,
		Timezone:    r.TimeZone,
		Org:         r.Org,
		ISP:         r.Org,
		ASN:         r.ASN,
	}, nil
}
