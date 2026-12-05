package handler

import (
	"strings"
	"testing"

	"ITAssetPro/web"
)

func readFinanceCardAssetNoSources(t *testing.T) (string, string) {
	t.Helper()

	templateSource, err := web.FS.ReadFile("templates/workflow/finance_card.html")
	if err != nil {
		t.Fatalf("read finance card template: %v", err)
	}
	javascriptSource, err := web.FS.ReadFile("static/js/app-workflow-entry.js")
	if err != nil {
		t.Fatalf("read finance card javascript: %v", err)
	}
	return string(templateSource), string(javascriptSource)
}

func TestFinanceCardDisplaysAssetNumberBelowAssetName(t *testing.T) {
	templateSource, javascriptSource := readFinanceCardAssetNoSources(t)

	tests := []struct {
		name  string
		check func(t *testing.T)
	}{
		{
			name: "normal template exposes an asset number target",
			check: func(t *testing.T) {
				if !strings.Contains(templateSource, "js-finance-asset-no") {
					t.Fatal("finance card template is missing the asset number target")
				}
			},
		},
		{
			name: "normal renderer fills the asset number target",
			check: func(t *testing.T) {
				if !strings.Contains(javascriptSource, `setText(".js-finance-asset-no"`) {
					t.Fatal("finance card renderer does not fill the asset number target")
				}
			},
		},
		{
			name: "boundary asset number appears below the asset name",
			check: func(t *testing.T) {
				nameIndex := strings.Index(templateSource, "js-finance-name")
				assetNoIndex := strings.Index(templateSource, "js-finance-asset-no")
				categoryIndex := strings.Index(templateSource, "js-finance-category")
				if nameIndex < 0 || assetNoIndex <= nameIndex || categoryIndex <= assetNoIndex {
					t.Fatalf("asset number target must be between asset name and category: name=%d asset_no=%d category=%d", nameIndex, assetNoIndex, categoryIndex)
				}
			},
		},
		{
			name: "boundary current receive detail uses snake case asset number",
			check: func(t *testing.T) {
				if !strings.Contains(javascriptSource, "receiveDetail.asset_no") {
					t.Fatal("finance card does not read asset_no from the current receive detail")
				}
			},
		},
		{
			name: "boundary legacy receive detail uses camel case asset number",
			check: func(t *testing.T) {
				if !strings.Contains(javascriptSource, "receiveDetail.assetNo") {
					t.Fatal("finance card does not support the legacy assetNo field")
				}
			},
		},
		{
			name: "error missing receive row falls back to an empty object",
			check: func(t *testing.T) {
				if !strings.Contains(javascriptSource, "receiveDetails[asset.index] || {}") {
					t.Fatal("finance card does not guard a missing receive detail row")
				}
			},
		},
		{
			name: "error missing asset number renders a dash",
			check: func(t *testing.T) {
				if !strings.Contains(javascriptSource, `setText(".js-finance-asset-no", asset.assetNo || "-")`) {
					t.Fatal("finance card does not render a dash for a missing asset number")
				}
			},
		},
		{
			name: "error untrusted asset number is assigned through text content",
			check: func(t *testing.T) {
				if !strings.Contains(javascriptSource, "if (el) el.textContent = text;") {
					t.Fatal("finance card text setter must use textContent")
				}
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, test.check)
	}
}
