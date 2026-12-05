package model

import (
	"testing"
)

func TestDefaultLabelTemplate(t *testing.T) {
	tpl := DefaultLabelTemplate()

	if tpl.Grid.Rows != 6 || tpl.Grid.Cols != 4 {
		t.Errorf("Expected grid 6x4, got %dx%d", tpl.Grid.Rows, tpl.Grid.Cols)
	}

	titleCell := tpl.Grid.Cells[0][0]
	if titleCell.Type != "text" || titleCell.Label != "固定资产标签" || titleCell.ColSpan != 3 {
		t.Errorf("Unexpected title cell: %+v", titleCell)
	}

	qrCell := tpl.Grid.Cells[0][3]
	if qrCell.Type != "qr" || qrCell.RowSpan != 6 || qrCell.ColSpan != 1 || qrCell.Align != "right" {
		t.Errorf("Unexpected QR cell: %+v", qrCell)
	}

	requiredKeys := []string{"asset_no", "name", "model", "sn", "category"}
	found := map[string]bool{}
	for r := 0; r < tpl.Grid.Rows; r++ {
		for c := 0; c < tpl.Grid.Cols; c++ {
			cell := tpl.Grid.Cells[r][c]
			for _, k := range requiredKeys {
				if cell.Type == "field" && cell.Key == k {
					found[k] = true
				}
			}
		}
	}
	for _, k := range requiredKeys {
		if !found[k] {
			t.Errorf("Label template missing required field: %s", k)
		}
	}

	if tpl.Page.Width != 60 || tpl.Page.Height != 40 {
		t.Errorf("Expected page size 60x40mm, got %fx%f", tpl.Page.Width, tpl.Page.Height)
	}

	if tpl.Border != "outer" {
		t.Errorf("Expected border 'outer', got '%s'", tpl.Border)
	}
}

func TestDefaultAcceptanceCapitalizationTemplate(t *testing.T) {
	tpl := DefaultAcceptanceCapitalizationTemplate()

	if tpl.Grid.Rows != 27 || tpl.Grid.Cols != 4 {
		t.Errorf("Expected grid 27x4, got %dx%d", tpl.Grid.Rows, tpl.Grid.Cols)
	}

	titleCell := tpl.Grid.Cells[0][0]
	if titleCell.Type != "text" || titleCell.Label != "验收转固单" {
		t.Errorf("Expected acceptance-capitalization title, got type='%s', label='%s'", titleCell.Type, titleCell.Label)
	}

	requiredKeys := []string{
		"purchase_request_no",
		"contract_no",
		"accept_workflow_no",
		"invoice_no",
		"finance_asset_no",
		"supplier",
		"supplier_address",
		"supplier_contact",
		"supplier_phone",
		"check_appearance",
		"check_attachment",
		"check_config",
		"check_safety",
		"check_aftersale",
		"check_function",
		"check_performance",
		"check_compatibility",
		"check_other",
		"accept_handler",
		"accept_handled_at",
		"purchase_handler",
		"purchase_handled_at",
		"asset_admin_handler",
		"asset_admin_handled_at",
		"it_handler",
		"it_handled_at",
		"finance_handler",
		"finance_handled_at",
		"asset_info_line",
	}
	found := map[string]bool{}
	for r := 0; r < tpl.Grid.Rows; r++ {
		for c := 0; c < tpl.Grid.Cols; c++ {
			cell := tpl.Grid.Cells[r][c]
			for _, k := range requiredKeys {
				if cell.Type == "field" && cell.Key == k {
					found[k] = true
				}
			}
		}
	}
	for _, k := range requiredKeys {
		if !found[k] {
			t.Errorf("Acceptance-capitalization template missing required field: %s", k)
		}
	}
}

func TestDefaultAssetOutboundTemplate(t *testing.T) {
	tpl := DefaultAssetOutboundTemplate()

	if tpl.Grid.Rows != 11 || tpl.Grid.Cols != 4 {
		t.Errorf("Expected grid 11x4, got %dx%d", tpl.Grid.Rows, tpl.Grid.Cols)
	}

	titleCell := tpl.Grid.Cells[0][0]
	if titleCell.Type != "text" || titleCell.Label != "固定资产出库单" {
		t.Errorf("Expected outbound title, got type='%s', label='%s'", titleCell.Type, titleCell.Label)
	}

	requiredKeys := []string{
		"outbound_time",
		"name",
		"asset_no",
		"responsible_user",
		"responsible_department",
		"location",
		"receive_workflow_no",
		"initiator_handler",
		"initiator_handled_at",
		"asset_admin_handler",
		"asset_admin_handled_at",
		"it_handler",
		"it_handled_at",
		"receive_handler",
		"receive_handled_at",
	}
	found := map[string]bool{}
	for r := 0; r < tpl.Grid.Rows; r++ {
		for c := 0; c < tpl.Grid.Cols; c++ {
			cell := tpl.Grid.Cells[r][c]
			for _, k := range requiredKeys {
				if cell.Type == "field" && cell.Key == k {
					found[k] = true
				}
			}
		}
	}
	for _, k := range requiredKeys {
		if !found[k] {
			t.Errorf("Outbound template missing required field: %s", k)
		}
	}
}

func TestMultiAssetLayoutSupport(t *testing.T) {
	tpl := DefaultLabelTemplate()

	qrCount := 0
	qrColumn := tpl.Grid.Cols - 1
	for r := 0; r < tpl.Grid.Rows; r++ {
		for c := 0; c < tpl.Grid.Cols; c++ {
			cell := tpl.Grid.Cells[r][c]
			if cell.Type == "qr" {
				qrCount++
				if c != qrColumn {
					t.Errorf("QR should be in rightmost column, got col=%d", c)
				}
				continue
			}
			if (cell.Type == "field" || cell.Type == "text") && !cell.Hidden {
				span := cell.ColSpan
				if span <= 0 {
					span = 1
				}
				if c+span > qrColumn {
					t.Errorf("Cell should not overlap QR column: row=%d col=%d span=%d", r, c, span)
				}
			}
		}
	}
	if qrCount != 1 {
		t.Errorf("Expected exactly 1 QR cell, got %d", qrCount)
	}
}

func TestHandlerInformationFields(t *testing.T) {
	// Test that all templates have proper handler information fields

	// Test acceptance-capitalization template
	acceptanceCapTpl := DefaultAcceptanceCapitalizationTemplate()
	acceptanceCapHandlers := []string{"accept_handler", "accept_handled_at", "purchase_handler", "purchase_handled_at", "asset_admin_handler", "asset_admin_handled_at", "it_handler", "it_handled_at", "finance_handler", "finance_handled_at"}
	for _, handler := range acceptanceCapHandlers {
		found := false
		for r := 0; r < acceptanceCapTpl.Grid.Rows; r++ {
			for c := 0; c < acceptanceCapTpl.Grid.Cols; c++ {
				if acceptanceCapTpl.Grid.Cells[r][c].Key == handler {
					found = true
					break
				}
			}
		}
		if !found {
			t.Errorf("Acceptance-capitalization template missing handler field: %s", handler)
		}
	}

	// Test outbound template
	outboundTpl := DefaultAssetOutboundTemplate()
	outboundHandlers := []string{"initiator_handler", "initiator_handled_at", "receive_handler", "receive_handled_at"}
	for _, handler := range outboundHandlers {
		found := false
		for r := 0; r < outboundTpl.Grid.Rows; r++ {
			for c := 0; c < outboundTpl.Grid.Cols; c++ {
				if outboundTpl.Grid.Cells[r][c].Key == handler {
					found = true
					break
				}
			}
		}
		if !found {
			t.Errorf("Outbound template missing handler field: %s", handler)
		}
	}
}

func TestTemplateNormalization(t *testing.T) {
	// Test template normalization with edge cases
	invalidTpl := LabelTemplateSetting{
		Grid: LabelGrid{
			Rows: 0,
			Cols: 0,
		},
		Page: LabelPageSetting{
			Width:  0,
			Height: 0,
		},
		Border: "invalid",
	}

	normalized := NormalizeLabelTemplate(invalidTpl)

	// Should fallback to default values
	if normalized.Grid.Rows <= 0 || normalized.Grid.Cols <= 0 {
		t.Error("Normalization should provide valid grid dimensions")
	}

	if normalized.Page.Width <= 0 || normalized.Page.Height <= 0 {
		t.Error("Normalization should provide valid page dimensions")
	}

	if normalized.Border != "all" {
		t.Errorf("Expected border to default to 'all', got '%s'", normalized.Border)
	}
}
