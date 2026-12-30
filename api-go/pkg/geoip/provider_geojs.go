package geoip

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// GeoJS — https://www.geojs.io/
// 完全免费无 key,社区驱动,基于 MaxMind GeoLite2,无速率限制
//   GET https://get.geojs.io/v1/ip/geo/{ip}.json
type GeoJS struct{}

func NewGeoJS() *GeoJS { return &GeoJS{} }

func (p *GeoJS) Name() string { return "geojs" }

type geojsResp struct {
	IP           string `json:"ip"`
	CountryCode  string `json:"country_code"`
	Country      string `json:"country"`
	Region       string `json:"region"`
	City         string `json:"city"`
	Latitude     string `json:"latitude"`
	Longitude    string `json:"longitude"`
	Timezone     string `json:"timezone"`
	Organization string `json:"organization"`
	ASN          int    `json:"asn"`
}

func (p *GeoJS) Lookup(ctx context.Context, ip string) (*IPInfo, error) {
	url := fmt.Sprintf("https://get.geojs.io/v1/ip/geo/%s.json", ip)
	var r geojsResp
	if err := httpGetJSON(ctx, url, &r); err != nil {
		return nil, err
	}
	if r.CountryCode == "" {
		return nil, ErrProviderEmpty
	}
	lat, _ := strconv.ParseFloat(r.Latitude, 64)
	lon, _ := strconv.ParseFloat(r.Longitude, 64)
	asn := ""
	if r.ASN > 0 {
		asn = fmt.Sprintf("AS%d", r.ASN)
	}
	return &IPInfo{
		IP:          ip,
		Country:     strings.ToUpper(r.CountryCode),
		CountryName: r.Country,
		Region:      r.Region,
		City:        r.City,
		Latitude:    lat,
		Longitude:   lon,
		Timezone:    r.Timezone,
		Org:         r.Organization,
		ISP:         r.Organization,
		ASN:         asn,
	}, nil
}
