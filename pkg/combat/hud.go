package combat

// ═══════════════════════════════════════════════════════════════════════════
//  BATTLE HUD — medieval bottom-left plate (2026-10-26, owner round 2)
//
//  Round 1 shipped a dark-glass "neo" left rail. Owner verdict: it covered
//  the player and the theme was wrong. Round 2 replaces EVERYTHING here with
//  what the game always meant by a HUD:
//
//    Hud="v2" / "v3" → ONE simple medieval plate flush to the bottom-left
//                 corner: the fighter's name, a heart-icon HP bar and a
//                 mana-icon energy bar with numeric readouts. Same footprint
//                 the legacy player_state.png panel owned (top edge Y=469;
//                 sprite feet never pass Y=455 on any stage, so the plate
//                 cannot cover a fighter). PvP draws a second plate on the
//                 bottom-right for player 2, exactly like the legacy panels.
//    Hud="none" / "none-v2" → clean battlefield (the ultimate-video base;
//                 the Node video paints its own medieval plate last).
//
//  The formation shift is gone: a corner plate needs no sprite dodging, so
//  every battle renders the natural formation again.
//
//  Theme: dark walnut panel, gold trim with corner accents, the game's own
//  heart.png / mana.png icons, deep red HP and mana-blue energy - no glass,
//  no neon, no medallions, no chips.
//
//  ⚠️ gg v1.3.0 NOTE: Context.Push/Clip/Pop is BROKEN for repeated cycles on
//  one context (the popped mask/state poisons every later Fill). Every
//  painter here avoids Push/Clip/Pop entirely.
// ═══════════════════════════════════════════════════════════════════════════

import (
        "fmt"
        "image/color"
        "math"
        "path/filepath"
        "strings"

        "image-service/pkg/utils"

        "github.com/disintegration/imaging"
        "github.com/fogleman/gg"
        "golang.org/x/image/font"
)

// fontFace resolves the HUD typeface at any size (built over utils.LoadFont
// with the renderer's Inter-Bold path).
type fontFace func(size float64) font.Face

// buildHudFace resolves the HUD typeface once and returns a size-resolving
// closure. Returns nil when Inter-Bold is unavailable so the caller skips the
// HUD instead of drawing fontless panels.
func buildHudFace(assetsPath string) fontFace {
        path := filepath.Join(assetsPath, "rpgasset", "ui", "Inter-Bold.ttf")
        base, err := utils.LoadFont(path, 14)
        if err != nil || base == nil {
                return nil
        }
        return func(size float64) font.Face {
                f, ferr := utils.LoadFont(path, size)
                if ferr != nil || f == nil {
                        return base
                }
                return f
        }
}

// Plate geometry (canvas coordinates, CANVAS_W=1024 / CANVAS_H=687).
// Matches the legacy player_state.png panel: left plate bleeds 22px off the
// left edge and 26px off the bottom, top edge at Y=469 - below every sprite
// (front-row feet cap at Y=455 across all groundmap stages).
const (
        hudPlateW = 453.0
        hudPlateH = 244.0
        hudPlateY = 469.0
        // left plate left edge (off-canvas bleed, legacy behavior)
        hudPlateLeftX = -22.0
        // right plate left edge (PvP player 2): right edge at 1002, 22px margin
        hudPlateRightX = 549.0
        // Legacy rail-era clamp, still honored by groundmap's shift-aware zone
        // packing (hudShiftZone). The shift is always 0 since round 2, so this
        // only matters if a future mode reintroduces shifting.
        hudPartyX1Max = 540.0
)

// hudSkipLegacyPanels reports whether the legacy player_state panels, segment
// bars and in-panel name labels must be skipped (any new HUD mode or none).
func hudSkipLegacyPanels(req CombatRequest) bool {
        return req.Hud == "v2" || req.Hud == "v3" || req.Hud == "none" || req.Hud == "none-v2"
}

func hudHex(hex string, a uint8) color.NRGBA {
        h := strings.TrimPrefix(hex, "#")
        if len(h) == 3 {
                h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
        }
        var n uint32
        fmt.Sscanf(h, "%06x", &n)
        return color.NRGBA{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: a}
}

func max0(v int) int {
        if v < 0 {
                return 0
        }
        return v
}

// ═══════════════════════════════════════════════════════════════════════════
//  medieval plate painters
// ═══════════════════════════════════════════════════════════════════════════

// hudPlatePanel paints the walnut backing with gold trim and corner accents.
// NO Push/Clip/Pop (see file header).
func hudPlatePanel(dc *gg.Context, x0, y0, w, h float64) {
        // walnut backing
        grad := gg.NewLinearGradient(x0, y0, x0, y0+h)
        grad.AddColorStop(0, hudHex("#2b1f11", 246))
        grad.AddColorStop(0.55, hudHex("#1d1409", 250))
        grad.AddColorStop(1, hudHex("#120b04", 252))
        dc.DrawRectangle(x0, y0, w, h)
        dc.SetFillStyle(grad)
        dc.Fill()

        // faint top sheen so the strip under the name reads slightly lit
        sheen := gg.NewLinearGradient(x0, y0, x0, y0+84)
        sheen.AddColorStop(0, hudHex("#ffdf9e", 26))
        sheen.AddColorStop(1, hudHex("#ffdf9e", 0))
        dc.DrawRectangle(x0, y0, w, 84)
        dc.SetFillStyle(sheen)
        dc.Fill()

        // near-black outer frame
        dc.SetColor(hudHex("#060302", 255))
        dc.SetLineWidth(3)
        dc.DrawRectangle(x0+1.5, y0+1.5, w-3, h-3)
        dc.Stroke()

        // gold trim, inset
        tx0, ty0 := x0+8, y0+8
        tx1, ty1 := x0+w-8, y0+h-8
        dc.SetColor(hudHex("#c9a13b", 225))
        dc.SetLineWidth(2)
        dc.DrawRectangle(tx0, ty0, tx1-tx0, ty1-ty0)
        dc.Stroke()

        // corner accents: short thicker gold L-strokes over the trim
        dc.SetColor(hudHex("#e7c766", 255))
        const cl = 20.0
        const ct = 4.0
        // top-left
        dc.DrawRectangle(tx0-1, ty0-1, cl, ct)
        dc.Fill()
        dc.DrawRectangle(tx0-1, ty0-1, ct, cl)
        dc.Fill()
        // top-right
        dc.DrawRectangle(tx1+1-cl, ty0-1, cl, ct)
        dc.Fill()
        dc.DrawRectangle(tx1+1-ct, ty0-1, ct, cl)
        dc.Fill()
        // bottom-left / bottom-right sit off-canvas on the left plate but stay
        // correct for the mirrored right plate
        dc.DrawRectangle(tx0-1, ty1+1-ct, cl, ct)
        dc.Fill()
        dc.DrawRectangle(tx0-1, ty1+1-cl, ct, cl)
        dc.Fill()
        dc.DrawRectangle(tx1+1-cl, ty1+1-ct, cl, ct)
        dc.Fill()
        dc.DrawRectangle(tx1+1-ct, ty1+1-cl, ct, cl)
        dc.Fill()
}

// hudDivider paints the gold name-strip divider with a center diamond.
func hudDivider(dc *gg.Context, cx, y, halfW float64) {
        dc.SetColor(hudHex("#c9a13b", 210))
        dc.SetLineWidth(2)
        dc.DrawRectangle(cx-halfW, y-1, halfW*2, 2)
        dc.Fill()
        // center diamond - drawn as an explicit 4-point polygon (NO Push/Pop,
        // see file header: popped state poisons later Fills)
        const dr = 7.0
        dc.MoveTo(cx, y-dr)
        dc.LineTo(cx+dr, y)
        dc.LineTo(cx, y+dr)
        dc.LineTo(cx-dr, y)
        dc.ClosePath()
        dc.SetColor(hudHex("#e7c766", 255))
        dc.Fill()
}

// hudBar paints a medieval HP/energy bar: dark leather track, gold border,
// beveled red/blue fill, soft gloss, numeric readout to the right.
func hudBar(dc *gg.Context, x, y, w, h, pct float64, kind string, face fontFace, label string) {
        if pct > 1 {
                pct = 1
        }
        if pct < 0 {
                pct = 0
        }
        // track
        dc.DrawRoundedRectangle(x, y, w, h, 8)
        dc.SetColor(hudHex("#100b06", 240))
        dc.Fill()
        // fill: vertical bevel gradient
        if pct > 0 {
                var top, mid, bot string
                switch {
                case kind == "hp" && pct < 0.25:
                        top, mid, bot = "#c0392b", "#8f1a10", "#5c0f08"
                case kind == "hp":
                        top, mid, bot = "#d2552e", "#a52a18", "#6e150c"
                default:
                        top, mid, bot = "#4b7fc4", "#2c549b", "#16315e"
                }
                grad := gg.NewLinearGradient(x, y, x, y+h)
                grad.AddColorStop(0, hudHex(top, 255))
                grad.AddColorStop(0.5, hudHex(mid, 255))
                grad.AddColorStop(1, hudHex(bot, 255))
                dc.DrawRoundedRectangle(x, y, math.Max(w*pct, h*0.8), h, 8)
                dc.SetFillStyle(grad)
                dc.Fill()
                // gloss
                gl := gg.NewLinearGradient(x, y, x, y+h*0.5)
                gl.AddColorStop(0, hudHex("#ffffff", 42))
                gl.AddColorStop(1, hudHex("#ffffff", 0))
                dc.DrawRoundedRectangle(x+2, y+2, math.Max(w*pct-4, h*0.4), h*0.5, 6)
                dc.SetFillStyle(gl)
                dc.Fill()
        }
        // gold border
        dc.SetColor(hudHex("#c9a13b", 200))
        dc.SetLineWidth(2)
        dc.DrawRoundedRectangle(x+1, y+1, w-2, h-2, 8)
        dc.Stroke()
        // numeric readout (right of the bar)
        if face != nil {
                dc.SetFontFace(face(15))
                dc.SetColor(hudHex("#000000", 180))
                dc.DrawStringAnchored(label, x+w+10+1, y+h/2+1.5, 0, 0.5)
                dc.SetColor(hudHex("#f3ecd8", 255))
                dc.DrawStringAnchored(label, x+w+10, y+h/2, 0, 0.5)
        }
}

// hudIcon loads one of the game's medieval UI icons, falling back to a small
// code-drawn shape when the file is missing.
func hudIcon(dc *gg.Context, assetsPath, file string, x, y, w, h float64, kind string) {
        if assetsPath != "" {
                img, err := utils.LoadImage(filepath.Join(assetsPath, "rpgasset", "ui", file))
                if err == nil && img != nil {
                        // icons are pixel art - keep nearest-neighbor crispness
                        dc.DrawImage(imaging.Resize(img, int(w), int(h), imaging.NearestNeighbor), int(x), int(y))
                        return
                }
        }
        // fallback heart
        if kind == "heart" {
                cx, cy := x+w/2, y+h*0.42
                r := w * 0.26
                dc.SetColor(hudHex("#b3202a", 255))
                dc.DrawCircle(cx-r*0.55, cy, r)
                dc.Fill()
                dc.DrawCircle(cx+r*0.55, cy, r)
                dc.Fill()
                dc.MoveTo(cx-r*1.5, cy+r*0.25)
                dc.LineTo(cx, y+h*0.95)
                dc.LineTo(cx+r*1.5, cy+r*0.25)
                dc.ClosePath()
                dc.Fill()
                return
        }
        // fallback mana drop
        cx := x + w/2
        dc.SetColor(hudHex("#2f6bbf", 255))
        dc.DrawCircle(cx, y+h*0.62, w*0.34)
        dc.Fill()
        dc.MoveTo(cx-w*0.30, y+h*0.58)
        dc.LineTo(cx, y+h*0.06)
        dc.LineTo(cx+w*0.30, y+h*0.58)
        dc.ClosePath()
        dc.Fill()
}

// drawBattleHUDV2 paints the medieval bottom-left plate for player 1 (and the
// mirrored bottom-right plate for player 2 in PvP).
func drawBattleHUDV2(dc *gg.Context, req CombatRequest, assetsPath string, face fontFace, p1Turn, p2Turn bool) {
        if len(req.Players) == 0 {
                return
        }
        drawHudPlate(dc, req.Players[0], assetsPath, face, hudPlateLeftX)
        if req.CombatType == "PVP" && len(req.Players) > 1 {
                drawHudPlate(dc, req.Players[1], assetsPath, face, hudPlateRightX)
        }
}

// drawBattleHUDV3 is the same plate - v2 and v3 converged in round 2.
func drawBattleHUDV3(dc *gg.Context, req CombatRequest, assetsPath string, face fontFace, p1Turn, p2Turn bool) {
        drawBattleHUDV2(dc, req, assetsPath, face, p1Turn, p2Turn)
}

// drawHudPlate paints one medieval plate at the given left edge.
func drawHudPlate(dc *gg.Context, p Player, assetsPath string, face fontFace, px float64) {
        hudPlatePanel(dc, px, hudPlateY, hudPlateW, hudPlateH)

        // visible center of the plate (legacy panels centered text this way)
        cx := px + hudPlateW/2
        if px < 0 {
                cx = px + hudPlateW/2 + 11 // compensate the 22px left bleed
        }

        // name
        name := p.Name
        if name == "" {
                name = p.Species
        }
        if name == "" {
                name = "Champion"
        }
        if face != nil {
                drawFitText(dc, face, name, cx, hudPlateY+50, hudPlateW-120, 26, "#f3ecd8")
        }

        // gold divider under the name strip
        hudDivider(dc, cx, hudPlateY+80, (hudPlateW-90)/2)

        // HP row: heart icon + red bar + numerics
        hpPct := 0.0
        if p.MaxHP > 0 {
                hpPct = float64(p.CurrentHP) / float64(p.MaxHP)
        }
        hudIcon(dc, assetsPath, "heart.png", px+38, hudPlateY+96, 38, 47, "heart")
        hudBar(dc, px+88, hudPlateY+103, 242, 30, hpPct, "hp", face,
                fmt.Sprintf("%d / %d", max0(p.CurrentHP), max0(p.MaxHP)))

        // Energy row: mana icon + blue bar + numerics
        enPct := 0.0
        if p.MaxEnergy > 0 {
                enPct = float64(p.Energy) / float64(p.MaxEnergy)
        }
        hudIcon(dc, assetsPath, "mana.png", px+40, hudPlateY+145, 29, 44, "mana")
        hudBar(dc, px+88, hudPlateY+153, 242, 28, enPct, "en", face,
                fmt.Sprintf("%d / %d", max0(p.Energy), max0(p.MaxEnergy)))
}

// drawFitText draws a string centered, shrinking until it fits maxW.
func drawFitText(dc *gg.Context, face fontFace, text string, cx, y, maxW float64, fontPx float64, hexCol string) {
        size := fontPx
        for size >= 12 {
                dc.SetFontFace(face(size))
                w, _ := dc.MeasureString(text)
                if w <= maxW || size <= 12 {
                        dc.SetColor(hudHex("#000000", 200))
                        dc.DrawStringAnchored(text, cx+1.5, y+1.5, 0.5, 0.5)
                        dc.SetColor(hudHex(hexCol, 255))
                        dc.DrawStringAnchored(text, cx, y, 0.5, 0.5)
                        return
                }
                size -= 2
        }
}
