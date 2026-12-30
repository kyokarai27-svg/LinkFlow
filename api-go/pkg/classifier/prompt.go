package classifier

import (
	"encoding/json"
	"fmt"
	"strings"

	"demosite-api/model"
)

const systemPrompt = `You are an expert in IP intelligence and ASN classification.
Given a list of ASN/ISP/Organization records, classify each one into ONE of these categories:

- "hosting"     : Cloud providers, datacenters, VPS hosts (AWS, GCP, DigitalOcean, OVH, Hetzner, Alibaba Cloud, etc.)
- "mobile"      : Mobile carriers / cellular networks (Verizon Wireless, T-Mobile, China Mobile, Vodafone, etc.)
- "residential" : Home / consumer broadband ISPs (Comcast, Charter, AT&T fiber, China Telecom 中国电信, etc.)
- "business"    : Corporate / enterprise networks, universities, research orgs
- "vpn"         : Known commercial VPN services (NordVPN, ExpressVPN, Mullvad, etc.)
- "proxy"       : Known proxy services or bulletproof hosters
- "unknown"     : Cannot determine confidently

Return STRICT JSON only, no markdown fences, no explanation. Schema:
{
  "results": [
    {"asn": "AS15169", "category": "hosting", "confidence": 95, "reasoning": "Google LLC is a major cloud provider"},
    {"asn": "AS9808",  "category": "mobile",  "confidence": 90, "reasoning": "China Mobile is the largest cellular carrier in China"}
  ]
}

confidence is 0-100. Be conservative — return "unknown" with low confidence rather than guessing.
Reasoning must be one short sentence.`

// buildUserPrompt 把待分类记录拼成 user message
func buildUserPrompt(records []model.IspClassification) string {
	var b strings.Builder
	b.WriteString("Classify the following ")
	b.WriteString(fmt.Sprintf("%d", len(records)))
	b.WriteString(" ASN records:\n\n")
	for _, r := range records {
		b.WriteString(fmt.Sprintf("- ASN: %s | ISP: %s | Org: %s | Country: %s\n",
			r.ASN, r.ISP, r.Org, r.Country))
	}
	return b.String()
}

// parseAIResponse 解析 AI 返回的 JSON
type aiResponse struct {
	Results []AIClassification `json:"results"`
}

func parseAIResponse(raw string) ([]AIClassification, error) {
	raw = strings.TrimSpace(raw)
	// 容错:有些模型会包 markdown 代码块
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	raw = strings.TrimSpace(raw)

	var resp aiResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		return nil, fmt.Errorf("classifier: parse ai response: %w", err)
	}

	// 校验每条结果的 category 合法
	valid := map[string]bool{
		model.IspCategoryHosting:     true,
		model.IspCategoryMobile:      true,
		model.IspCategoryResidential: true,
		model.IspCategoryBusiness:    true,
		model.IspCategoryVPN:         true,
		model.IspCategoryProxy:       true,
		model.IspCategoryUnknown:     true,
	}
	for i := range resp.Results {
		if !valid[resp.Results[i].Category] {
			resp.Results[i].Category = model.IspCategoryUnknown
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
