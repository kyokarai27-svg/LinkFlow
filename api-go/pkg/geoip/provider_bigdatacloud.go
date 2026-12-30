package geoip

import (
	"context"
	"fmt"
	"strings"
)

// BigDataCloud — https://www.bigdatacloud.com/
//   - 无 key: GET https://api.bigdatacloud.net/data/reverse-geocode-client?localityLanguage=en （仅当前 IP，无法指定 IP）
//   - 有 key: GET https://api.bigdatacloud.net/data/ip-geolocation-full?ip=X&localityLanguage=en&key=KEY
//
// 注：免费套餐每月 50k 次（ip-geolocation-full）。我们优先使用带 IP 参数版本（需要 key）。
type BigDataCloud struct {
	apiKey string
}

func NewBigDataCloud(apiKey string) *BigDataCloud {
	return &BigDataCloud{apiKey: apiKey}
}

func (p *BigDataCloud) Name() string { return "bigdatacloud" }

type bdcResp struct {
	IP      string `json:"ip"`
	Country struct {
		ISOAlpha2 string `json:"isoAlpha2"`
		Name      string `json:"name"`
	} `json:"country"`
	Location struct {
		PrincipalSubdivision string  `json:"principalSubdivision"`
		City                 string  `json:"city"`
		Latitude             float64 `json:"latitude"`
		Longitude            float64 `json:"longitude"`
		TimeZone             struct {
			IanaTimeID string `json:"ianaTimeId"`
		} `json:"timeZone"`
	} `json:"location"`
	Network struct {
		Organisation string `json:"organisation"`
		CarriersMobileNetworkCodes []struct {
			MobileCountryCode string `json:"mobileCountryCode"`
		} `json:"carriersMobileNetworkCodes"`
	} `json:"network"`
	Hazard struct {
		IsKnownAsTorServer      bool `json:"isKnownAsTorServer"`
		IsKnownAsProxy          bool `json:"isKnownAsProxy"`
		IsKnownAsVpn            bool `json:"isKnownAsVpn"`
		IsKnownAsPublicRouter   bool `json:"isKnownAsPublicRouter"`
		IsKnownAsMailServer     bool `json:"isKnownAsMailServer"`
		IsSpamhausDrop          bool `json:"isSpamhausDrop"`
	} `json:"hazardReport"`
	Confidence string `json:"confidence"`
}

func (p *BigDataCloud) Lookup(ctx context.Context, ip string) (*IPInfo, error) {
	if p.apiKey == "" {
		// 无 key 不支持按 IP 查询，跳过
		return nil, fmt.Errorf("bigdatacloud: api key required for arbitrary ip lookup")
	}

	url := fmt.Sprintf(
		"https://api.bigdatacloud.net/data/ip-geolocation-full?ip=%s&localityLanguage=en&key=%s",
		ip, p.apiKey,
	)

	var r bdcResp
	if err := httpGetJSON(ctx, url, &r); err != nil {
		return nil, err
	}
	if r.Country.ISOAlpha2 == "" {
		return nil, ErrProviderEmpty
	}

	info := &IPInfo{
		IP:          ip,
		Country:     strings.ToUpper(r.Country.ISOAlpha2),
		CountryName: r.Country.Name,
		Region:      r.Location.PrincipalSubdivision,
		City:        r.Location.City,
		Latitude:    r.Location.Latitude,
		Longitude:   r.Location.Longitude,
		Timezone:    r.Location.TimeZone.IanaTimeID,
		Org:         r.Network.Organisation,
		ISP:         r.Network.Organisation,
		IsProxy:     r.Hazard.IsKnownAsProxy,
		IsVPN:       r.Hazard.IsKnownAsVpn,
		IsTor:       r.Hazard.IsKnownAsTorServer,
		IsHosting:   r.Hazard.IsKnownAsPublicRouter,
		IsMobile:    len(r.Network.CarriersMobileNetworkCodes) > 0,
	}
	return info, nil
}
