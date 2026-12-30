package deviceclassifier

import (
	"encoding/json"
	"fmt"
	"strings"

	"demosite-api/model"
)

const systemPrompt = `You are an expert in mobile/desktop device identification.
Given a list of device fingerprint strings (extracted from User-Agent headers), classify each one.

For EACH fingerprint, determine:
- category   : phone / desktop / tablet / tv / wearable / bot / unknown
- os         : Android / iOS / iPadOS / Windows / macOS / Linux / ChromeOS / HarmonyOS / Other
- os_version : exact version string (e.g. "13", "17.0", "11", "14.4", "Sequoia 15.0")
- brand      : manufacturer brand (e.g. "vivo", "Apple", "Samsung", "Google", "Xiaomi", "Huawei", "OPPO")
- model      : model name within brand (e.g. "X30", "iPhone 15 Pro", "Galaxy S24", "Pixel 8")
- device_name: friendly full name (e.g. "vivo X30", "iPhone 15 Pro", "Samsung Galaxy S24 Ultra")
- release_year: year the device was released, 0 if unknown
- confidence : 0-100 self-assessed confidence
- reasoning  : ONE short sentence explaining the identification

Be conservative — if you're not sure of the exact model, return what you know
(e.g. brand="Samsung" model="" device_name="Samsung Android device") with lower confidence.

Return STRICT JSON only, no markdown fences. Schema:
{
  "results": [
    {
      "fingerprint": "Linux; Android 13; vivo X30",
      "category": "phone",
      "os": "Android",
      "os_version": "13",
      "brand": "vivo",
      "model": "X30",
      "device_name": "vivo X30",
      "release_year": 2019,
      "confidence": 95,
      "reasoning": "vivo X30 is a 5G smartphone released in late 2019"
    }
  ]
}`

func buildUserPrompt(records []model.DeviceFingerprint) string {
	var b strings.Builder
	b.WriteString("Identify the following ")
	b.WriteString(fmt.Sprintf("%d", len(records)))
	b.WriteString(" device fingerprints:\n\n")
	for _, r := range records {
		b.WriteString(fmt.Sprintf("- %s\n", r.Fingerprint))
	}
	return b.String()
}

type aiResponse struct {
	Results []AIClassification `json:"results"`
}

func parseAIResponse(raw string) ([]AIClassification, error) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	raw = strings.TrimSpace(raw)

	var resp aiResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		return nil, fmt.Errorf("deviceclassifier: parse ai response: %w", err)
	}

	validCat := map[string]bool{
		model.DeviceCategoryPhone:    true,
		model.DeviceCategoryDesktop:  true,
		model.DeviceCategoryTablet:   true,
		model.DeviceCategoryTV:       true,
		model.DeviceCategoryWearable: true,
		model.DeviceCategoryBot:      true,
		model.DeviceCategoryUnknown:  true,
	}
	for i := range resp.Results {
		if !validCat[resp.Results[i].Category] {
			resp.Results[i].Category = model.DeviceCategoryUnknown
		}
		if resp.Results[i].Confidence < 0 {
			resp.Results[i].Confidence = 0
		}
		if resp.Results[i].Confidence > 100 {
			resp.Results[i].Confidence = 100
		}
	}
	return resp.Results, nil
}
