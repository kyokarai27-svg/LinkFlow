package geoip

import (
	"context"
	"fmt"
	"strings"
)

// FreeIPAPI — https://freeipapi.com/
// 完全免费无 key
//   GET https://free.freeipapi.com/api/json/{ip}
type FreeIPAPI struct{}

func NewFreeIPAPI() *FreeIPAPI { return &FreeIPAPI{} }

func (p *FreeIPAPI) Name() string { return "freeipapi" }

type freeipapiResp struct {
	IPAddress   string  `json:"ipAddress"`
	Country     string  `json:"countryName"`
	CountryCode string  `json:"countryCode"`
	Region      string  `json:"regionName"`
	City        string  `json:"cityName"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	TimeZone    string  `json:"timeZone"`
	ZipCode     string  `json:"zipCode"`
}

func (p *FreeIPAPI) Lookup(ctx context.Context, ip string) (*IPInfo, error) {
	url := fmt.Sprintf("https://free.freeipapi.com/api/json/%s", ip)
	var r freeipapiResp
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
		Region:      r.Region,
		City:        r.City,
		Latitude:    r.Latitude,
		Longitude:   r.Longitude,
		Timezone:    r.TimeZone,
	}, nil
}
