package geoip

import (
	"context"
	"fmt"
	"strings"
)

// IPWhoIs — https://ipwho.is/
// 免费无 key，https://ipwho.is/{ip}
type IPWhoIs struct{}

func NewIPWhoIs() *IPWhoIs { return &IPWhoIs{} }

func (p *IPWhoIs) Name() string { return "ipwho.is" }

type ipwhoisResp struct {
	Success     bool    `json:"success"`
	Message     string  `json:"message"`
	IP          string  `json:"ip"`
	Type        string  `json:"type"`
	Country     string  `json:"country"`
	CountryCode string  `json:"country_code"`
	Region      string  `json:"region"`
	City        string  `json:"city"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	Timezone    struct {
		ID string `json:"id"`
	} `json:"timezone"`
	Connection struct {
		ASN    int    `json:"asn"`
		Org    string `json:"org"`
		ISP    string `json:"isp"`
		Domain string `json:"domain"`
	} `json:"connection"`
}

func (p *IPWhoIs) Lookup(ctx context.Context, ip string) (*IPInfo, error) {
	url := fmt.Sprintf("https://ipwho.is/%s", ip)
	var r ipwhoisResp
	if err := httpGetJSON(ctx, url, &r); err != nil {
		return nil, err
	}
	if !r.Success {
		return nil, fmt.Errorf("ipwho.is: %s", r.Message)
	}
	if r.CountryCode == "" {
		return nil, ErrProviderEmpty
	}
	asn := ""
	if r.Connection.ASN > 0 {
		asn = fmt.Sprintf("AS%d %s", r.Connection.ASN, r.Connection.Org)
	}
	return &IPInfo{
		IP:          ip,
		Country:     strings.ToUpper(r.CountryCode),
		CountryName: r.Country,
		Region:      r.Region,
		City:        r.City,
		Latitude:    r.Latitude,
		Longitude:   r.Longitude,
		Timezone:    r.Timezone.ID,
		ISP:         r.Connection.ISP,
		Org:         r.Connection.Org,
		ASN:         asn,
	}, nil
}
