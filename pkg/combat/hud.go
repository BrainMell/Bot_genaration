package combat

// ═══════════════════════════════════════════════════════════════════════════
//  BATTLE HUD V2/V3 — 2026-10-26 redesign (owner: "redesign the hud, maybe
//  attach it to the left, use different assets, explore layouts").
//
//  The legacy HUD was the ornate player_state.png parchment plate + the
//  pixel hp1-5/mana1-5 segment textures. This file replaces it with
//  code-drawn panels:
//
//    Hud="v2"   → LEFT RAIL: a vertical HUD attached to the left edge of the
//                 card (portrait medallion, name, class/level/rank chips,
//                 code-drawn HP + Energy bars with numeric readouts, derived
//                 status chips, rank crest). The party formation and PvP duel
//                 positions shift right by hudRailShiftW so sprites never
//                 slide under the rail. PvP puts a mirrored rail on the right
//                 edge for player 2.
//    Hud="v3"   → BOTTOM-LEFT PLATE: same components in a compact horizontal
//                 plate flush to the bottom-left corner (no formation shift;
//                 same footprint the legacy panel owned).
//    Hud="none" → NO HUD at all (clean battlefield still with sprites,
//                 overhead bars, name pills and turn crystal). Used as the
//                 base frame for the Node-side ultimate VFX videos so the
//                 effects never bake over the HUD - the video draws its own
//                 HUD as the final crisp pass.
//
//  ⚠️ gg v1.3.0 NOTE: Context.Push/Clip/Pop is BROKEN for repeated cycles on
//  one context (the popped mask/state poisons every later Fill - verified by
//  repro: content after the 2nd cycle silently never draws). EVERY painter
//  here therefore avoids Push/Clip/Pop entirely: rounded paths are filled
//  DIRECTLY with the gradient, and the medallion sprite is pre-rendered on
//  its own throwaway context.
// ═══════════════════════════════════════════════════════════════════════════

import (
        "fmt"
        "image"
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
// new HUD instead of drawing fontless panels.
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

// Rail geometry (canvas coordinates, CANVAS_W=1024 / CANVAS_H=687).
const (
        hudRailW      = 208.0 // rail panel width
        hudRailInset  = 10.0  // gap between rail and canvas edges
        hudRailY0     = 158.0 // rail top (below the rank banner)
        hudRailY1     = 662.0 // rail bottom
        // How far the player/summon formations and PvP P1 shift right when the
        // left rail is active (v2). Keeps sprites clear of the rail.
        hudRailShiftW = 190.0
        // Upper clamp for the shifted party zone right edge: enemy zones start
        // at x0=610 on the tightest stage, so 540 keeps >=70px of no-man's land.
        hudPartyX1Max = 540.0
)

// hudClassAccent gives each class a signature accent color for the rail edge,
// medallion ring and chip text. Mirrors the JS skillVfx PALETTE hues for the
// popular classes; unknown classes fall back to champion gold.
var hudClassAccent = map[string]string{
        "FIGHTER": "#ffcb45", "WARRIOR": "#ed7c35", "SAMURAI": "#ffb35c", "SHOGUN": "#ffd17e",
        "BERSERKER": "#ff3e3e", "SCOUT": "#6edcff", "ROGUE": "#aaa6ff", "NINJA": "#a8a0ff",
        "KAGE": "#999cff", "NIGHTBLADE": "#a0a9ff", "APPRENTICE": "#ff763b", "MAGE": "#6de9ff",
        "ACOLYTE": "#ffe479", "PALADIN": "#ffdb63", "CLERIC": "#ffd978", "SAINT": "#ffeb89",
        "TEMPLAR": "#ffd65c", "NECROMANCER": "#4bf09d", "WARLOCK": "#b363ff", "LICH": "#8f95ff",
        "DEATH_LORD": "#62e8c3", "REAPER": "#a2b7d8", "CHRONOMANCER": "#96bfff", "TIMELORD": "#79e4ff",
        "ARTIFICER": "#52d8da", "GRAND_INVENTOR": "#7deaff", "BARD": "#ff91d3", "DRUID": "#78df68",
        "ARCHDRUID": "#a7e96e", "MERCHANT": "#ffcf35", "TYCOON": "#ffd32c", "ELEMENTALIST": "#70e8ff",
        "AVATAR": "#91f1ff", "VOIDWALKER": "#a56aff", "ARCHMAGE": "#a181ff", "MONK": "#ffba58",
        "ZENMASTER": "#8de3ff", "DIVINE_FIST": "#ffa95c", "GOD_HAND": "#f7d37a", "DRAGONSLAYER": "#ff7d35",
        "DRAGON_GOD": "#ff8c3c", "DRAGON_LORD": "#ffae48", "DOOMSLAYER": "#ff5d32", "WARLORD": "#e4a043",
}

func hudAccentFor(class string) string {
        if c, ok := hudClassAccent[strings.ToUpper(strings.TrimSpace(class))]; ok {
                return c
        }
        return "#f5b942"
}

// hudRailActive reports whether the request uses the left-rail HUD (v2).
func hudRailActive(req CombatRequest) bool { return req.Hud == "v2" }

// hudSkipLegacyPanels reports whether the legacy player_state panels, segment
// bars and in-panel name labels must be skipped (any new HUD mode or none).
func hudSkipLegacyPanels(req CombatRequest) bool {
        return req.Hud == "v2" || req.Hud == "v3" || req.Hud == "none"
}

// hudShiftForPvP1 / hudShiftForPvP2 return the duel X positions with the rail
// shift applied (P2 shifts LEFT for the mirrored right rail).
func hudShiftForPvP1(x float64) float64 { return x + hudRailShiftW }
func hudShiftForPvP2(x float64) float64 { return x - hudRailShiftW }

func hudHex(hex string, a uint8) color.NRGBA {
        h := strings.TrimPrefix(hex, "#")
        if len(h) == 3 {
                h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
        }
        var n uint32
        fmt.Sscanf(h, "%06x", &n)
        return color.NRGBA{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: a}
}

// hudPanel paints the dark glass backing with a class accent edge.
// NO Push/Clip/Pop: the rounded path is filled directly with the gradient.
func hudPanel(dc *gg.Context, x0, y0, x1, y1, rad float64, accent string, accentLeft bool) {
        w, h := x1-x0, y1-y0
        // vertical gradient backing
        grad := gg.NewLinearGradient(x0, y0, x0, y1)
        grad.AddColorStop(0, hudHex("#141828", 232))
        grad.AddColorStop(1, hudHex("#05070d", 244))
        dc.DrawRoundedRectangle(x0, y0, w, h, rad)
        dc.SetFillStyle(grad)
        dc.Fill()

        // faint top sheen (shorter rounded rect, same radius - no clip needed)
        sheen := gg.NewLinearGradient(x0, y0, x0, y0+64)
        sheen.AddColorStop(0, hudHex("#ffffff", 22))
        sheen.AddColorStop(1, hudHex("#ffffff", 0))
        dc.DrawRoundedRectangle(x0, y0, w, 64, rad)
        dc.SetFillStyle(sheen)
        dc.Fill()

        // accent edge: thin rounded bar inset so its rounded ends read clean
        var ax float64
        if accentLeft {
                ax = x0 + 3
        } else {
                ax = x1 - 8
        }
        dc.DrawRoundedRectangle(ax, y0+10, 5, h-20, 2.5)
        dc.SetColor(hudHex(accent, 255))
        dc.Fill()
        // inward-fading glow next to the edge
        var ggx float64
        if accentLeft {
                ggx = x0 + 8
        } else {
                ggx = x1 - 8 - 26
        }
        glow := gg.NewLinearGradient(ggx, y0, ggx+26, y0)
        if accentLeft {
                glow.AddColorStop(0, hudHex(accent, 60))
                glow.AddColorStop(1, hudHex(accent, 0))
        } else {
                glow.AddColorStop(0, hudHex(accent, 0))
                glow.AddColorStop(1, hudHex(accent, 60))
        }
        dc.DrawRoundedRectangle(ggx, y0+10, 26, h-20, 4)
        dc.SetFillStyle(glow)
        dc.Fill()

        // border
        dc.SetColor(hudHex("#ffffff", 44))
        dc.SetLineWidth(1.5)
        dc.DrawRoundedRectangle(x0+0.75, y0+0.75, w-1.5, h-1.5, rad)
        dc.Stroke()
}

// hudMedallion paints the class sprite inside a rounded plate with a
// class-colored ring. The sprite is pre-rendered bottom-anchored on its own
// throwaway context (NO Push/Clip/Pop on the main canvas - see file header).
// Falls back to an empty plate when the sprite file is missing.
func hudMedallion(dc *gg.Context, class string, spriteIndex int, species, assetsPath string, cx, top, size float64, ring string) {
        rad := 14.0
        // plate backing
        dc.DrawRoundedRectangle(cx-size/2, top, size, size, rad)
        dc.SetColor(hudHex("#060910", 225))
        dc.Fill()
        // subtle inner floor glow so the sprite never floats on pure black
        glow := gg.NewRadialGradient(cx, top+size*0.9, 4, cx, top+size*0.9, size*0.75)
        glow.AddColorStop(0, hudHex(ring, 60))
        glow.AddColorStop(1, hudHex(ring, 0))
        dc.DrawRoundedRectangle(cx-size/2, top, size, size, rad)
        dc.SetFillStyle(glow)
        dc.Fill()

        var sprite image.Image
        var err error
        if strings.TrimSpace(species) == "" {
                sprite, err = utils.LoadImage(GetCharacterSpritePath(class, spriteIndex, assetsPath))
        } else {
                sprite, err = utils.LoadImage(GetSummonSpritePath(species, assetsPath))
        }
        if err == nil {
                vis := cropToVisibleBounds(sprite)
                sw, sh := vis.Bounds().Dx(), vis.Bounds().Dy()
                if sw > 0 && sh > 0 {
                        // fit the FULL visible body (bottom-anchored) inside the plate
                        scale := math.Min((size-16)/float64(sw), (size-12)/float64(sh))
                        tw, th := int(float64(sw)*scale), int(float64(sh)*scale)
                        if tw > 0 && th > 0 {
                                fitted := imaging.Resize(vis, tw, th, imaging.NearestNeighbor)
                                ox := int(cx) - tw/2
                                oy := int(top) + int(size) - th - 6
                                dc.DrawImage(fitted, ox, oy)
                        }
                }
        }

        // ring
        dc.SetColor(hudHex(ring, 225))
        dc.SetLineWidth(2)
        dc.DrawRoundedRectangle(cx-size/2+1, top+1, size-2, size-2, rad)
        dc.Stroke()
        // soft outer glow
        dc.SetColor(hudHex(ring, 40))
        dc.SetLineWidth(4)
        dc.DrawRoundedRectangle(cx-size/2-2, top-2, size+4, size+4, rad+2)
        dc.Stroke()
}

// hudChip paints one small chip and returns its total width.
func hudChip(dc *gg.Context, face fontFace, cx, cy float64, text, fg, bg, stroke string, fontPx float64) float64 {
        dc.SetFontFace(face(fontPx))
        mw, _ := dc.MeasureString(text)
        w := mw + 18
        h := fontPx + 12
        dc.DrawRoundedRectangle(cx-w/2, cy-h/2, w, h, h/2)
        dc.SetColor(hudHex(bg, 165))
        dc.Fill()
        dc.SetColor(hudHex(stroke, 120))
        dc.SetLineWidth(1)
        dc.DrawRoundedRectangle(cx-w/2+0.5, cy-h/2+0.5, w-1, h-1, h/2)
        dc.Stroke()
        dc.SetColor(hudHex(fg, 255))
        dc.DrawStringAnchored(text, cx, cy+0.5, 0.5, 0.5)
        return w
}

// hudBar paints a code-drawn HP or Energy bar: dark rounded track, gradient
// fill clipped to pct, gloss line, quarter ticks and a border.
// NO Push/Clip/Pop - the fill is its own rounded path.
func hudBar(dc *gg.Context, x, y, w, h, pct float64, kind string) {
        if pct > 1 {
                pct = 1
        }
        if pct < 0 {
                pct = 0
        }
        // track
        dc.DrawRoundedRectangle(x, y, w, h, h/2)
        dc.SetColor(hudHex("#04050a", 225))
        dc.Fill()
        // fill
        if pct > 0 {
                fillW := math.Max(w*pct, h*0.6)
                lo, hi := "#ff5a3d", "#ffb03d" // hp
                if kind == "en" {
                        lo, hi = "#2f8fff", "#66e0ff"
                }
                if kind == "hp" && pct < 0.25 {
                        lo, hi = "#c62828", "#ff6b45"
                }
                grad := gg.NewLinearGradient(x, y, x+w, y)
                grad.AddColorStop(0, hudHex(lo, 255))
                grad.AddColorStop(1, hudHex(hi, 255))
                dc.DrawRoundedRectangle(x, y, fillW, h, h/2)
                dc.SetFillStyle(grad)
                dc.Fill()
                // gloss
                gl := gg.NewLinearGradient(x, y, x, y+h)
                gl.AddColorStop(0, hudHex("#ffffff", 120))
                gl.AddColorStop(0.5, hudHex("#ffffff", 20))
                gl.AddColorStop(1, hudHex("#ffffff", 0))
                dc.DrawRoundedRectangle(x+1, y+1, math.Max(fillW-2, 1), h*0.48, h*0.24)
                dc.SetFillStyle(gl)
                dc.Fill()
        }
        // quarter ticks (subtle, over track+fill)
        dc.SetColor(hudHex("#000000", 80))
        for i := 1; i < 4; i++ {
                tx := x + w*float64(i)/4
                dc.DrawRectangle(tx, y+2, 1, h-4)
                dc.Fill()
        }
        // borders: dark outer + light inner
        dc.SetColor(hudHex("#000000", 170))
        dc.SetLineWidth(1)
        dc.DrawRoundedRectangle(x+0.5, y+0.5, w-1, h-1, h/2)
        dc.Stroke()
        dc.SetColor(hudHex("#ffffff", 40))
        dc.DrawRoundedRectangle(x+1.5, y+1.5, w-3, h-3, h/2-1)
        dc.Stroke()
}

// hudLabelRow paints "HP ..... 80 / 100" style label rows.
func hudLabelRow(dc *gg.Context, face fontFace, x, y, w float64, label, value, accent string) {
        dc.SetFontFace(face(10))
        dc.SetColor(hudHex("#9aa3b8", 255))
        dc.DrawStringAnchored(label, x, y, 0, 0.5)
        dc.SetFontFace(face(11))
        dc.SetColor(hudHex("#e8ecf6", 255))
        dc.DrawStringAnchored(value, x+w, y, 1, 0.5)
        _ = accent
}

// hudStatusChip resolves the derived status line for a combatant.
func hudStatusFor(curHP, maxHP int) (string, string) {
        if maxHP <= 0 || curHP <= 0 {
                return "DOWN", "#ff5a4a"
        }
        p := float64(curHP) / float64(maxHP)
        switch {
        case p > 0.5:
                return "HEALTHY", "#69d86f"
        case p > 0.25:
                return "HURT", "#ffb03d"
        default:
                return "CRITICAL", "#ff5a4a"
        }
}

// ═══════════════════════════════════════════════════════════════════════════
//  V2 — LEFT RAIL (and mirrored right rail for PvP P2)
// ═══════════════════════════════════════════════════════════════════════════

func drawBattleHUDV2(dc *gg.Context, req CombatRequest, assetsPath string, face fontFace, p1Turn, p2Turn bool) {
        if len(req.Players) == 0 {
                return
        }
        drawRail(dc, req.Players[0], assetsPath, face, true, p1Turn)
        if req.CombatType == "PVP" && len(req.Players) > 1 {
                drawRail(dc, req.Players[1], assetsPath, face, false, p2Turn)
        }
}

func drawRail(dc *gg.Context, p Player, assetsPath string, face fontFace, left bool, isTurn bool) {
        var x0, x1 float64
        if left {
                x0, x1 = hudRailInset, hudRailInset+hudRailW
        } else {
                x0, x1 = float64(CANVAS_W)-hudRailInset-hudRailW, float64(CANVAS_W)-hudRailInset
        }
        cx := (x0 + x1) / 2
        contentX := x0 + 16.0
        contentW := x1 - x0 - 32.0
        accent := hudAccentFor(p.Class)
        if !left {
                accent = "#ff5a4a" // the opposing duelist reads hostile
        }

        hudPanel(dc, x0, hudRailY0, x1, hudRailY1, 16, accent, left)

        // medallion
        mTop := hudRailY0 + 16
        hudMedallion(dc, p.Class, p.SpriteIndex, summonSpecies(p), assetsPath, cx, mTop, 100, accent)

        // name
        name := p.Name
        if name == "" {
                name = p.Species
        }
        nameY := mTop + 100 + 24
        drawFitText(dc, face, name, cx, nameY, contentW, 21, "#ffffff")

        // chips: CLASS · LV · RANK
        chipY := nameY + 22
        classLabel := strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(p.Class)), "_", " ")
        if p.Mode == "summon" && p.Species != "" {
                classLabel = strings.ToUpper(p.Species)
        }
        lvLabel := fmt.Sprintf("LV %d", p.Level)
        rankLabel := fmt.Sprintf("RANK %s", rankOf(p))
        cw1 := hudChipWidth(dc, face, classLabel, 10)
        cw2 := hudChipWidth(dc, face, lvLabel, 10)
        cw3 := hudChipWidth(dc, face, rankLabel, 10)
        gap := 6.0
        total := cw1 + cw2 + cw3 + gap*2
        // if the three chips overflow the rail, drop to two rows
        if total > contentW+8 {
                hudChip(dc, face, cx, chipY, classLabel, accent, "#151a2b", "#3a4358", 10)
                chipY += 20
                total = cw2 + cw3 + gap
                sx := cx - total/2
                hudChip(dc, face, sx+cw2/2, chipY, lvLabel, "#dfe5f2", "#151a2b", "#3a4358", 10)
                hudChip(dc, face, sx+cw2+gap+cw3/2, chipY, rankLabel, "#ffd66e", "#1c1a10", "#4a4224", 10)
        } else {
                sx := cx - total/2
                hudChip(dc, face, sx+cw1/2, chipY, classLabel, accent, "#151a2b", "#3a4358", 10)
                hudChip(dc, face, sx+cw1+gap+cw2/2, chipY, lvLabel, "#dfe5f2", "#151a2b", "#3a4358", 10)
                hudChip(dc, face, sx+cw1+gap+cw2+gap+cw3/2, chipY, rankLabel, "#ffd66e", "#1c1a10", "#4a4224", 10)
        }

        // HP
        hpLabelY := chipY + 24
        hudLabelRow(dc, face, contentX, hpLabelY, contentW, "HP", fmt.Sprintf("%d / %d", max0(p.CurrentHP), max0(p.MaxHP)), accent)
        hpPct := 0.0
        if p.MaxHP > 0 {
                hpPct = float64(p.CurrentHP) / float64(p.MaxHP)
        }
        hudBar(dc, contentX, hpLabelY+10, contentW, 20, hpPct, "hp")

        // Energy
        enLabelY := hpLabelY + 10 + 20 + 16
        hudLabelRow(dc, face, contentX, enLabelY, contentW, "ENERGY", fmt.Sprintf("%d / %d", max0(p.Energy), max0(p.MaxEnergy)), accent)
        enPct := 0.0
        if p.MaxEnergy > 0 {
                enPct = float64(p.Energy) / float64(p.MaxEnergy)
        }
        hudBar(dc, contentX, enLabelY+10, contentW, 14, enPct, "en")

        // status
        divY := enLabelY + 10 + 14 + 14
        dc.SetColor(hudHex("#ffffff", 26))
        dc.DrawRectangle(contentX, divY, contentW, 1)
        dc.Fill()

        statusLabelY := divY + 16
        dc.SetFontFace(face(10))
        dc.SetColor(hudHex("#9aa3b8", 255))
        dc.DrawStringAnchored("STATUS", contentX, statusLabelY, 0, 0.5)

        stText, stColor := hudStatusFor(p.CurrentHP, p.MaxHP)
        chipCy := statusLabelY + 22
        stW := hudChipWidth(dc, face, stText, 10)
        hudChip(dc, face, contentX+stW/2, chipCy, stText, stColor, "#101522", "#2c3550", 10)
        if isTurn {
                turnText := "ACTING"
                tw := hudChipWidth(dc, face, turnText, 10)
                hudChip(dc, face, x1-16-tw/2, chipCy, turnText, "#1c1408", "#ffd66e", "#8a6d20", 10)
        }

        // rank crest
        crestCy := chipCy + 14 + (hudRailY1-26-chipCy-14)/2
        if crestCy > hudRailY1-52 {
                crestCy = hudRailY1 - 52
        }
        crestR := 30.0
        dc.DrawCircle(cx, crestCy, crestR+6)
        dc.SetColor(hudHex(accent, 36))
        dc.Fill()
        dc.DrawCircle(cx, crestCy, crestR)
        dc.SetColor(hudHex("#11141f", 225))
        dc.Fill()
        dc.SetColor(hudHex(accent, 205))
        dc.SetLineWidth(2)
        dc.DrawCircle(cx, crestCy, crestR)
        dc.Stroke()
        rank := rankOf(p)
        dc.SetFontFace(face(28))
        dc.SetColor(hudHex("#f2f5fc", 255))
        dc.DrawStringAnchored(rank, cx, crestCy+1, 0.5, 0.5)
        dc.SetFontFace(face(8))
        dc.SetColor(hudHex("#8b93a8", 255))
        dc.DrawStringAnchored("ADVENTURER RANK", cx, crestCy+crestR+13, 0.5, 0.5)
}

// ═══════════════════════════════════════════════════════════════════════════
//  V3 — BOTTOM-LEFT PLATE (compact, flush corner, no formation shift)
// ═══════════════════════════════════════════════════════════════════════════

func drawBattleHUDV3(dc *gg.Context, req CombatRequest, assetsPath string, face fontFace, p1Turn, p2Turn bool) {
        if len(req.Players) == 0 {
                return
        }
        drawPlate(dc, req.Players[0], assetsPath, face, true, p1Turn)
        if req.CombatType == "PVP" && len(req.Players) > 1 {
                drawPlate(dc, req.Players[1], assetsPath, face, false, p2Turn)
        }
}

func drawPlate(dc *gg.Context, p Player, assetsPath string, face fontFace, left bool, isTurn bool) {
        const pw = 452.0
        const ph = 232.0
        var x0 float64
        if left {
                x0 = -20 // bleed off-canvas: only the right corners read rounded
        } else {
                x0 = float64(CANVAS_W) - pw + 20
        }
        y0 := float64(CANVAS_H) - ph + 20 // bleed off bottom
        x1 := x0 + pw
        accent := hudAccentFor(p.Class)
        if !left {
                accent = "#ff5a4a"
        }
        hudPanel(dc, x0, y0, x1, y0+ph, 18, accent, left)

        medCx := x0 + 22 + 58
        if !left {
                medCx = x1 - 22 - 58
        }
        hudMedallion(dc, p.Class, p.SpriteIndex, summonSpecies(p), assetsPath, medCx, y0+22, 116, accent)

        tx := x0 + 168
        tw := x1 - tx - 20
        if !left {
                tx = x0 + 20
        }
        name := p.Name
        if name == "" {
                name = p.Species
        }
        drawFitText(dc, face, name, tx+tw/2, y0+46, tw-8, 23, "#ffffff")

        // chips
        chipY := y0 + 74
        classLabel := strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(p.Class)), "_", " ")
        if p.Mode == "summon" && p.Species != "" {
                classLabel = strings.ToUpper(p.Species)
        }
        lvLabel := fmt.Sprintf("LV %d", p.Level)
        rankLabel := "RANK " + rankOf(p)
        cw1 := hudChipWidth(dc, face, classLabel, 10)
        cw2 := hudChipWidth(dc, face, lvLabel, 10)
        cw3 := hudChipWidth(dc, face, rankLabel, 10)
        gap := 6.0
        total := cw1 + cw2 + cw3 + gap*2
        sx := tx + tw/2 - total/2
        if total > tw {
                sx = tx
        }
        hudChip(dc, face, sx+cw1/2, chipY, classLabel, accent, "#151a2b", "#3a4358", 10)
        hudChip(dc, face, sx+cw1+gap+cw2/2, chipY, lvLabel, "#dfe5f2", "#151a2b", "#3a4358", 10)
        hudChip(dc, face, sx+cw1+gap+cw2+gap+cw3/2, chipY, rankLabel, "#ffd66e", "#1c1a10", "#4a4224", 10)

        // bars
        hpLabelY := chipY + 26
        hudLabelRow(dc, face, tx, hpLabelY, tw, "HP", fmt.Sprintf("%d / %d", max0(p.CurrentHP), max0(p.MaxHP)), accent)
        hpPct := 0.0
        if p.MaxHP > 0 {
                hpPct = float64(p.CurrentHP) / float64(p.MaxHP)
        }
        hudBar(dc, tx, hpLabelY+10, tw, 20, hpPct, "hp")

        enLabelY := hpLabelY + 10 + 20 + 16
        hudLabelRow(dc, face, tx, enLabelY, tw, "ENERGY", fmt.Sprintf("%d / %d", max0(p.Energy), max0(p.MaxEnergy)), accent)
        enPct := 0.0
        if p.MaxEnergy > 0 {
                enPct = float64(p.Energy) / float64(p.MaxEnergy)
        }
        hudBar(dc, tx, enLabelY+10, tw, 14, enPct, "en")

        // status row
        stY := enLabelY + 10 + 14 + 18
        stText, stColor := hudStatusFor(p.CurrentHP, p.MaxHP)
        stW := hudChipWidth(dc, face, stText, 10)
        hudChip(dc, face, tx+stW/2, stY, stText, stColor, "#101522", "#2c3550", 10)
        if isTurn {
                turnText := "ACTING"
                tw2 := hudChipWidth(dc, face, turnText, 10)
                hudChip(dc, face, tx+tw-tw2/2, stY, turnText, "#1c1408", "#ffd66e", "#8a6d20", 10)
        }
}

// ═══════════════════════════════════════════════════════════════════════════
//  shared little helpers
// ═══════════════════════════════════════════════════════════════════════════

func max0(v int) int {
        if v < 0 {
                return 0
        }
        return v
}

func rankOf(p Player) string {
        r := strings.ToUpper(strings.TrimSpace(p.AdventurerRank))
        if r == "" {
                return "F"
        }
        return r
}

func summonSpecies(p Player) string {
        if strings.EqualFold(p.Mode, "summon") {
                return p.Species
        }
        return ""
}

// drawFitText draws a string centered, shrinking until it fits maxW.
func drawFitText(dc *gg.Context, face fontFace, text string, cx, y, maxW float64, fontPx float64, hexCol string) {
        size := fontPx
        for size >= 11 {
                dc.SetFontFace(face(size))
                w, _ := dc.MeasureString(text)
                if w <= maxW || size <= 11 {
                        dc.SetColor(hudHex("#000000", 190))
                        dc.DrawStringAnchored(text, cx+1.5, y+1.5, 0.5, 0.5)
                        dc.SetColor(hudHex(hexCol, 255))
                        dc.DrawStringAnchored(text, cx, y, 0.5, 0.5)
                        return
                }
                size -= 2
        }
}

// hudChipWidth measures a chip's total width without drawing it.
func hudChipWidth(dc *gg.Context, face fontFace, text string, fontPx float64) float64 {
        dc.SetFontFace(face(fontPx))
        w, _ := dc.MeasureString(text)
        return w + 18
}
