package geoip

import (
	"context"
	"fmt"
	"strings"
)

// IPBase — https://ipbase.com/
// 免费 10k/月(需 key)
//   GET https://api.ipbase.com/v2/info?apikey=KEY&ip=X
type IPBase struct {
	apiKey string
}

func NewIPBase(apiKey string) *IPBase { return &IPBase{apiKey: apiKey} }

func (p *IPBase) Name() string { return "ipbase" }

type ipbaseResp struct {
	Data struct {
		IP       string `json:"ip"`
		Type     string `json:"type"`
		Location struct {
			City struct {
				Name string `json:"name"`
			} `json:"city"`
			Region struct {
				Name string `json:"name"`
			} `json:"region"`
			Country struct {
				AlphaCode2 string `json:"alpha2"`
				Name       string `json:"name"`
			} `json:"country"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
			Zip       string  `json:"zip"`
		} `json:"location"`
		Timezone struct {
			ID string `json:"id"`
		} `json:"timezone"`
		Connection struct {
			ASN          int    `json:"asn"`
			Organization string `json:"organization"`
			ISP          string `json:"isp"`
		} `json:"connection"`
		Security struct {
			IsProxy bool `json:"is_proxy"`
			IsVPN   bool `json:"is_vpn"`
			IsTor   bool `json:"is_tor"`
		} `json:"security"`
	} `json:"data"`
	Message string `json:"message"`
}

func (p *IPBase) Lookup(ctx context.Context, ip string) (*IPInfo, error) {
	if p.apiKey == "" {
		return nil, fmt.Errorf("ipbase: api key required")
	}
	url := fmt.Sprintf("https://api.ipbase.com/v2/info?apikey=%s&ip=%s", p.apiKey, ip)
	var r ipbaseResp
	if err := httpGetJSON(ctx, url, &r); err != nil {
		return nil, err
	}
	if r.Data.Location.Country.AlphaCode2 == "" {
		if r.Message != "" {
			return nil, fmt.Errorf("ipbase: %s", r.Message)
		}
		return nil, ErrProviderEmpty
	}
	asn := ""
	if r.Data.Connection.ASN > 0 {
		asn = fmt.Sprintf("AS%d", r.Data.Connection.ASN)
	}
	return &IPInfo{
		IP:          ip,
		Country:     strings.ToUpper(r.Data.Location.Country.AlphaCode2),
		CountryName: r.Data.Location.Country.Name,
		Region:      r.Data.Location.Region.Name,
		City:        r.Data.Location.City.Name,
		Latitude:    r.Data.Location.Latitude,
		Longitude:   r.Data.Location.Longitude,
		Timezone:    r.Data.Timezone.ID,
		Org:         r.Data.Connection.Organization,
		ISP:         r.Data.Connection.ISP,
		ASN:         asn,
		IsProxy:     r.Data.Security.IsProxy,
		IsVPN:       r.Data.Security.IsVPN,
		IsTor:       r.Data.Security.IsTor,
	}, nil
}
