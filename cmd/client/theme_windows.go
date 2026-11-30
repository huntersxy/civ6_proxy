//go:build windows

package main

import (
	"github.com/go-gui-org/go-gui/gui"
)

const (
	uiFontFamily         = "Microsoft YaHei UI"
	uiFontSize   float32 = 14
)

// shadcn/ui design tokens, taken from the community "shadcn/ui — Design
// System" file: a Slate palette, Inter's type scale and a 6px control
// radius. The kit ships a light theme only; the dark values below follow
// the same semantic mapping shadcn/ui uses (background/panel/muted/
// accent/destructive), so both themes stay one design language.
const (
	// Slate scale (Colors page of the design system).
	slate50  = 0xF8FAFC
	slate100 = 0xF1F5F9
	slate200 = 0xE2E8F0
	slate300 = 0xCBD5E1
	slate400 = 0x94A3B8
	slate500 = 0x64748B
	slate600 = 0x475569
	slate700 = 0x334155
	slate800 = 0x1E293B
	slate900 = 0x0F172A
	slate950 = 0x020817
)

// Type scale from the Typography page: detail 12, body/small 14,
// paragraph/large 18, lead/h4 20. The design uses Inter; the client
// keeps Microsoft YaHei UI for Chinese and adopts the same sizes.
const (
	sizeTextTiny   float32 = 11
	sizeTextXSmall float32 = 12
	sizeTextSmall  float32 = 13
	sizeTextMedium float32 = 14
	sizeTextLarge  float32 = 18
	sizeTextXLarge float32 = 20
)

// shadcnThemeCfg seeds a go-gui theme with the design system's shape,
// spacing, type and control-size tokens. Colors are applied separately
// through WithColors so the light and dark themes differ only in color.
func shadcnThemeCfg(baseName, name string, dark bool) gui.ThemeCfg {
	base, ok := gui.ThemeGet(baseName)
	if !ok {
		base = gui.CurrentTheme()
	}
	cfg := base.Cfg
	cfg.Name = name
	cfg.TitlebarDark = dark

	cfg.TextStyleDef.Family = uiFontFamily
	cfg.TextStyleDef.Size = uiFontSize
	if dark {
		cfg.TextStyleDef.Color = gui.Hex(slate50)
	} else {
		cfg.TextStyleDef.Color = gui.Hex(slate900)
	}

	cfg.SizeTextTiny = sizeTextTiny
	cfg.SizeTextXSmall = sizeTextXSmall
	cfg.SizeTextSmall = sizeTextSmall
	cfg.SizeTextMedium = sizeTextMedium
	cfg.SizeTextLarge = sizeTextLarge
	cfg.SizeTextXLarge = sizeTextXLarge

	// 4px spacing grid.
	cfg.SpacingTight = 4
	cfg.SpacingSmall = 8
	cfg.SpacingMedium = 12
	cfg.SpacingLarge = 20

	// Radius ladder: rounded-md for controls, rounded-lg for cards.
	cfg.Radius = 6
	cfg.RadiusSmall = 4
	cfg.RadiusMedium = 6
	cfg.RadiusLarge = 8

	cfg.Padding = gui.NewPadding(10, 12, 10, 12)
	cfg.PaddingSmall = gui.NewPadding(6, 8, 6, 8)
	cfg.PaddingMedium = gui.NewPadding(8, 12, 8, 12)
	cfg.PaddingLarge = gui.NewPadding(24, 24, 24, 24)
	cfg.PaddingField = gui.NewPadding(8, 12, 8, 12)
	cfg.PaddingButton = gui.NewPadding(9, 16, 9, 16)

	cfg.SizeSwitchWidth = 36
	cfg.SizeSwitchHeight = 20
	cfg.SizeRadio = 16
	cfg.SizeProgressBar = 8
	cfg.SizeSlider = 6
	cfg.SizeSliderThumb = 16
	cfg.SizeScrollbar = 8
	cfg.SizeScrollbarMin = 24
	cfg.SizeSeparator = 1

	// De-emphasized text roles cannot be set through ColorOverrides.
	// These are the kit's slate steps paired with each role.
	if dark {
		cfg.ColorTextSecondary = gui.Hex(slate400)
		cfg.ColorTextLabel = gui.Hex(slate300)
		cfg.ColorTextDisabled = gui.Hex(slate500)
		cfg.ColorTextPlaceholder = gui.Hex(slate500)
	} else {
		cfg.ColorTextSecondary = gui.Hex(slate500)
		cfg.ColorTextLabel = gui.Hex(slate600)
		cfg.ColorTextDisabled = gui.Hex(slate400)
		cfg.ColorTextPlaceholder = gui.Hex(slate500)
	}

	// Elevation: the kit's popover/dialog shadows, scaled to its 4px grid.
	cfg.ShadowPopover = &gui.BoxShadow{
		Color:      gui.Hex(slate950).WithOpacity(0.10),
		OffsetY:    4,
		BlurRadius: 12,
		Spread:     -2,
	}
	cfg.ShadowDialog = &gui.BoxShadow{
		Color:      gui.Hex(slate950).WithOpacity(0.16),
		OffsetY:    10,
		BlurRadius: 24,
		Spread:     -4,
	}

	ring := gui.Hex(slate900)
	if dark {
		ring = gui.Hex(slate300)
	}
	cfg.FocusRing = &gui.BoxShadow{
		Color:      ring.WithOpacity(0.30),
		BlurRadius: 3,
	}
	return cfg
}

// appThemes builds the light and dark themes from the shadcn/ui design
// system tokens.
//
// ColorSelect is the design system's primary rather than its tab-pill
// background: go-gui paints the switch thumb, progress fill, slider and
// radio with that one color. shadcn splits the two (primary for controls,
// background for the selected tab), so the segmented control gets a
// primary pill here — the dark theme lands on shadcn's exact look anyway
// (primary is near-white there), and the functional controls stay right.
func appThemes() (light, dark gui.Theme) {
	lightCfg := shadcnThemeCfg("windows", "shadcn-light", false)
	light = gui.ThemeMaker(lightCfg).WithColors(gui.ColorOverrides{
		ColorBackground:    gui.Hex(0xFFFFFF),
		ColorPanel:         gui.Hex(0xFFFFFF),
		ColorInterior:      gui.Hex(slate100),
		ColorHover:         gui.Hex(slate100),
		ColorFocus:         gui.Hex(0xFFFFFF),
		ColorActive:        gui.Hex(slate200),
		ColorBorder:        gui.Hex(slate200),
		ColorSeparator:     gui.Hex(slate200),
		ColorSelect:        gui.Hex(slate900),
		ColorTextOnSelect:  gui.Hex(slate50),
		ColorBorderFocus:   gui.Hex(slate900),
		ColorAccent:        gui.Hex(slate900),
		ColorAccentHover:   gui.Hex(slate800),
		ColorAccentPressed: gui.Hex(slate950),
		ColorAccentSubtle:  gui.Hex(slate100),
		ColorTextOnAccent:  gui.Hex(slate50),
		// Monochrome status colors: success is the strongest fill,
		// warning and danger step down in weight. Error stays a step
		// lighter than primary so a destructive button never reads as
		// the same control as the primary action.
		ColorSuccess:       gui.Hex(slate900),
		ColorWarning:       gui.Hex(slate500),
		ColorError:         gui.Hex(slate700),
		ColorSuccessSubtle: gui.Hex(slate100),
		ColorWarningSubtle: gui.Hex(slate100),
		ColorErrorSubtle:   gui.Hex(slate200),
	})
	light.Name = "shadcn-light"

	darkCfg := shadcnThemeCfg("windows-dark", "shadcn-dark", true)
	dark = gui.ThemeMaker(darkCfg).WithColors(gui.ColorOverrides{
		ColorBackground:    gui.Hex(slate950),
		ColorPanel:         gui.Hex(slate950),
		ColorInterior:      gui.Hex(slate900),
		ColorHover:         gui.Hex(slate800),
		ColorFocus:         gui.Hex(slate900),
		ColorActive:        gui.Hex(slate700),
		ColorBorder:        gui.Hex(slate800),
		ColorSeparator:     gui.Hex(slate800),
		ColorSelect:        gui.Hex(slate50),
		ColorTextOnSelect:  gui.Hex(slate900),
		ColorBorderFocus:   gui.Hex(slate300),
		ColorAccent:        gui.Hex(slate50),
		ColorAccentHover:   gui.Hex(slate200),
		ColorAccentPressed: gui.Hex(slate300),
		ColorAccentSubtle:  gui.Hex(slate800),
		ColorTextOnAccent:  gui.Hex(slate900),
		// Same monochrome ladder as the light theme: success is the
		// brightest fill, error one step down from primary.
		ColorSuccess:       gui.Hex(slate50),
		ColorWarning:       gui.Hex(slate400),
		ColorError:         gui.Hex(slate300),
		ColorSuccessSubtle: gui.Hex(slate800),
		ColorWarningSubtle: gui.Hex(slate800),
		ColorErrorSubtle:   gui.Hex(slate700),
	})
	dark.Name = "shadcn-dark"

	return light, dark
}

// cardView is the design system's Card: a panel surface with a hairline
// border and rounded-lg corners.
func cardView(id string, sizing gui.Sizing, content ...gui.View) gui.View {
	t := gui.CurrentTheme()
	return gui.Column(gui.ContainerCfg{
		ID:          id,
		Sizing:      sizing,
		Color:       t.ColorPanel,
		ColorBorder: t.ColorBorder,
		SizeBorder:  gui.BorderThin,
		Radius:      gui.RadiusLarge,
		Padding:     gui.NewPadding(16, 16, 16, 16),
		Spacing:     gui.SpacingMedium,
		Content:     content,
	})
}

// subtlePanelView is the design system's muted surface: no border, the
// muted fill, used for secondary information and grouped controls.
func subtlePanelView(id string, sizing gui.Sizing, content ...gui.View) gui.View {
	t := gui.CurrentTheme()
	return gui.Column(gui.ContainerCfg{
		ID:         id,
		Sizing:     sizing,
		Color:      t.ColorInterior,
		SizeBorder: gui.NoBorder,
		Radius:     gui.RadiusLarge,
		Padding:    gui.NewPadding(12, 12, 12, 12),
		Spacing:    gui.SpacingSmall,
		Content:    content,
	})
}

func kpiTileView(label, value string, valueStyle gui.TextStyle) gui.View {
	t := gui.CurrentTheme()
	if valueStyle == (gui.TextStyle{}) {
		valueStyle = t.TextStyleTitleSmall
	}
	return gui.Column(gui.ContainerCfg{
		Sizing:     gui.FillFit,
		Color:      t.ColorInterior,
		SizeBorder: gui.NoBorder,
		Radius:     gui.RadiusLarge,
		Padding:    gui.NewPadding(12, 12, 12, 12),
		Spacing:    gui.SpacingPx(4),
		Content: []gui.View{
			gui.Text(gui.TextCfg{
				Text:      label,
				TextStyle: t.TextStyleSecondary,
			}),
			gui.Text(gui.TextCfg{
				Text:      value,
				TextStyle: valueStyle,
			}),
		},
	})
}

type tableColSpec struct {
	title string
	width float32 // 0 = FillFit
}

// flexTableView renders a full-width responsive data table with a muted
// header bar, hairline dividers and hoverable rows, matching the design
// system's table treatment.
func flexTableView(id string, sizing gui.Sizing, scrollable bool, cols []tableColSpec, rows [][]gui.View) gui.View {
	t := gui.CurrentTheme()

	cellWrap := func(col tableColSpec, child gui.View) gui.View {
		cfg := gui.ContainerCfg{
			Padding:    gui.NoPadding,
			SizeBorder: gui.NoBorder,
			VAlign:     gui.VAlignMiddle,
			Content:    []gui.View{child},
		}
		if col.width > 0 {
			cfg.Width = col.width
			cfg.Sizing = gui.FixedFit
		} else {
			cfg.Sizing = gui.FillFit
		}
		return gui.Row(cfg)
	}

	headerCells := make([]gui.View, len(cols))
	for i, col := range cols {
		headerCells[i] = cellWrap(col, gui.Text(gui.TextCfg{
			Text:      col.title,
			TextStyle: t.TextStyleLabel,
		}))
	}

	headerRow := gui.Row(gui.ContainerCfg{
		Sizing:     gui.FillFit,
		Color:      t.ColorInterior,
		Radius:     gui.RadiusMedium,
		Padding:    gui.NewPadding(8, 12, 8, 12),
		SizeBorder: gui.NoBorder,
		Spacing:    gui.SpacingMedium,
		VAlign:     gui.VAlignMiddle,
		Content:    headerCells,
	})

	bodyRows := make([]gui.View, 0, len(rows)*2)
	for rIdx, cells := range rows {
		if rIdx > 0 {
			bodyRows = append(bodyRows, gui.Separator(gui.SeparatorCfg{}))
		}
		wrapped := make([]gui.View, len(cols))
		for cIdx, col := range cols {
			var cell gui.View
			if cIdx < len(cells) {
				cell = cells[cIdx]
			} else {
				cell = gui.Text(gui.TextCfg{Text: "", TextStyle: t.TextStyleBody})
			}
			wrapped[cIdx] = cellWrap(col, cell)
		}
		bodyRows = append(bodyRows, gui.Row(gui.ContainerCfg{
			Sizing:     gui.FillFit,
			Padding:    gui.NewPadding(8, 12, 8, 12),
			SizeBorder: gui.NoBorder,
			Spacing:    gui.SpacingMedium,
			VAlign:     gui.VAlignMiddle,
			Hover:      gui.HoverStyle{Color: t.ColorHover},
			Radius:     gui.RadiusSmall,
			Content:    wrapped,
		}))
	}

	bodyCfg := gui.ContainerCfg{
		Sizing:     gui.FillFit,
		Padding:    gui.NoPadding,
		SizeBorder: gui.NoBorder,
		Spacing:    gui.SpacingPx(0),
		Content:    bodyRows,
	}
	if scrollable {
		bodyCfg.ID = id + "-scroll"
		bodyCfg.Sizing = gui.FillFill
		bodyCfg.Scrollable = true
		bodyCfg.ScrollMode = gui.ScrollVerticalOnly
	}

	return gui.Column(gui.ContainerCfg{
		ID:         id,
		Sizing:     sizing,
		Padding:    gui.NoPadding,
		SizeBorder: gui.NoBorder,
		Spacing:    gui.SpacingPx(2),
		Content: []gui.View{
			headerRow,
			gui.Column(bodyCfg),
		},
	})
}

func textStyleWithColor(base gui.TextStyle, color gui.Color) gui.TextStyle {
	base.Color = color
	return base
}
