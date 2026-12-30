package geoip

import (
	"context"
	"fmt"
	"strings"
)

// DBIP — https://db-ip.com/
// 完全免费无 key,1k/天/IP
//   GET https://api.db-ip.com/v2/free/{ip}
type DBIP struct{}

func NewDBIP() *DBIP { return &DBIP{} }

func (p *DBIP) Name() string { return "db-ip" }

type dbipResp struct {
	IPAddress   string `json:"ipAddress"`
	ContinentCode string `json:"continentCode"`
	Continent   string `json:"continentName"`
	CountryCode string `json:"countryCode"`
	CountryName string `json:"countryName"`
	StateProv   string `json:"stateProv"`
	City        string `json:"city"`
	Error       string `json:"error"`
}

func (p *DBIP) Lookup(ctx context.Context, ip string) (*IPInfo, error) {
	url := fmt.Sprintf("https://api.db-ip.com/v2/free/%s", ip)
	var r dbipResp
	if err := httpGetJSON(ctx, url, &r); err != nil {
		return nil, err
	}
	if r.Error != "" {
		return nil, fmt.Errorf("db-ip: %s", r.Error)
	}
	if r.CountryCode == "" {
		return nil, ErrProviderEmpty
	}
	return &IPInfo{
		IP:          ip,
		Country:     strings.ToUpper(r.CountryCode),
		CountryName: r.CountryName,
		Region:      r.StateProv,
		City:        r.City,
	}, nil
}
