package geoip

import (
	"context"
	"fmt"
	"strings"
)

// IPAPI — http://ip-api.com/
//   - 免费无 key: http://ip-api.com/json/{ip}?fields=...  45 req/min
//   - 付费 pro   : https://pro.ip-api.com/json/{ip}?key=KEY
type IPAPI struct {
	apiKey string
}

func NewIPAPI() *IPAPI           { return &IPAPI{} }
func NewIPAPIPro(key string) *IPAPI { return &IPAPI{apiKey: key} }

func (p *IPAPI) Name() string { return "ip-api" }

type ipapiResp struct {
	Status     string  `json:"status"`
	Message    string  `json:"message"`
	Country    string  `json:"country"`
	CountryCode string `json:"countryCode"`
	Region     string  `json:"regionName"`
	City       string  `json:"city"`
	Lat        float64 `json:"lat"`
	Lon        float64 `json:"lon"`
	Timezone   string  `json:"timezone"`
	ISP        string  `json:"isp"`
	Org        string  `json:"org"`
	As         string  `json:"as"`
	Mobile     bool    `json:"mobile"`
	Proxy      bool    `json:"proxy"`
	Hosting    bool    `json:"hosting"`
}

func (p *IPAPI) Lookup(ctx context.Context, ip string) (*IPInfo, error) {
	host := "http://ip-api.com"
	key := ""
	if p.apiKey != "" {
		host = "https://pro.ip-api.com"
		key = "&key=" + p.apiKey
	}
	url := fmt.Sprintf(
		"%s/json/%s?fields=status,message,country,countryCode,regionName,city,lat,lon,timezone,isp,org,as,mobile,proxy,hosting%s",
		host, ip, key,
	)

	var r ipapiResp
	if err := httpGetJSON(ctx, url, &r); err != nil {
		return nil, err
	}
	if r.Status != "success" {
		return nil, fmt.Errorf("ip-api: %s", r.Message)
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
		Latitude:    r.Lat,
		Longitude:   r.Lon,
		Timezone:    r.Timezone,
		ISP:         r.ISP,
		Org:         r.Org,
		ASN:         r.As,
		IsProxy:     r.Proxy,
		IsHosting:   r.Hosting,
		IsMobile:    r.Mobile,
	}, nil
}
