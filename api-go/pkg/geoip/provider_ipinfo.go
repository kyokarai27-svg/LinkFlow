package geoip

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// IPInfoIO — https://ipinfo.io/
// 50k/month 免费（需 token），无 token 访问仍可用但额度很低
//   GET https://ipinfo.io/{ip}/json?token=TOKEN
type IPInfoIO struct {
	token string
}

func NewIPInfoIO(token string) *IPInfoIO { return &IPInfoIO{token: token} }

func (p *IPInfoIO) Name() string { return "ipinfo.io" }

type ipinfoResp struct {
	IP       string `json:"ip"`
	Hostname string `json:"hostname"`
	City     string `json:"city"`
	Region   string `json:"region"`
	Country  string `json:"country"` // ISO-2
	Loc      string `json:"loc"`     // "lat,lon"
	Org      string `json:"org"`     // "AS1234 Company"
	Timezone string `json:"timezone"`
}

func (p *IPInfoIO) Lookup(ctx context.Context, ip string) (*IPInfo, error) {
	url := fmt.Sprintf("https://ipinfo.io/%s/json", ip)
	if p.token != "" {
		url += "?token=" + p.token
	}
	var r ipinfoResp
	if err := httpGetJSON(ctx, url, &r); err != nil {
		return nil, err
	}
	if r.Country == "" {
		return nil, ErrProviderEmpty
	}

	var lat, lon float64
	if r.Loc != "" {
		parts := strings.SplitN(r.Loc, ",", 2)
		if len(parts) == 2 {
			lat, _ = strconv.ParseFloat(parts[0], 64)
			lon, _ = strconv.ParseFloat(parts[1], 64)
		}
	}

	asn := ""
	org := r.Org
	if strings.HasPrefix(org, "AS") {
		if idx := strings.Index(org, " "); idx > 0 {
			asn = org[:idx]
			org = org[idx+1:]
		}
	}

	return &IPInfo{
		IP:          ip,
		Country:     strings.ToUpper(r.Country),
		CountryName: "",
		Region:      r.Region,
		City:        r.City,
		Latitude:    lat,
		Longitude:   lon,
		Timezone:    r.Timezone,
		Org:         org,
		ISP:         org,
		ASN:         asn,
	}, nil
}
