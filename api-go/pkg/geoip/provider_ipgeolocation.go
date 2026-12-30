package geoip

import (
	"context"
	"fmt"
	"strings"
)

// IPGeolocation — https://ipgeolocation.io/
// 免费 1k/day 需 API key
//   GET https://api.ipgeolocation.io/ipgeo?apiKey=KEY&ip=X&fields=geo,time_zone,connection
type IPGeolocation struct {
	apiKey string
}

func NewIPGeolocation(apiKey string) *IPGeolocation { return &IPGeolocation{apiKey: apiKey} }

func (p *IPGeolocation) Name() string { return "ipgeolocation.io" }

type ipgeolocationResp struct {
	IP            string `json:"ip"`
	CountryCode2  string `json:"country_code2"`
	CountryName   string `json:"country_name"`
	StateProv     string `json:"state_prov"`
	City          string `json:"city"`
	Latitude      string `json:"latitude"`
	Longitude     string `json:"longitude"`
	ISP           string `json:"isp"`
	Organization  string `json:"organization"`
	TimeZone      struct {
		Name string `json:"name"`
	} `json:"time_zone"`
	Message string `json:"message"`
}

func (p *IPGeolocation) Lookup(ctx context.Context, ip string) (*IPInfo, error) {
	if p.apiKey == "" {
		return nil, fmt.Errorf("ipgeolocation: api key required")
	}
	url := fmt.Sprintf("https://api.ipgeolocation.io/ipgeo?apiKey=%s&ip=%s", p.apiKey, ip)
	var r ipgeolocationResp
	if err := httpGetJSON(ctx, url, &r); err != nil {
		return nil, err
	}
	if r.CountryCode2 == "" {
		if r.Message != "" {
			return nil, fmt.Errorf("ipgeolocation: %s", r.Message)
		}
		return nil, ErrProviderEmpty
	}
	var lat, lon float64
	fmt.Sscanf(r.Latitude, "%f", &lat)
	fmt.Sscanf(r.Longitude, "%f", &lon)
	return &IPInfo{
		IP:          ip,
		Country:     strings.ToUpper(r.CountryCode2),
		CountryName: r.CountryName,
		Region:      r.StateProv,
		City:        r.City,
		Latitude:    lat,
		Longitude:   lon,
		Timezone:    r.TimeZone.Name,
		ISP:         r.ISP,
		Org:         r.Organization,
	}, nil
}
