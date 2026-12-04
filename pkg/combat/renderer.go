package combat

import (
        "bytes"
        "encoding/base64"
        "fmt"
        "image"
        "image/color"
        "image/draw"
        "image/png"
        "log"
        "math"
        "os"
        "path/filepath"
        "sort"
        "strings"

        "image-service/pkg/utils"

        "github.com/disintegration/imaging"
        "github.com/fogleman/gg"
        "github.com/gin-gonic/gin"
)

// 💡 FIX 2026-08-07 (#2): cropToVisibleBounds crops transparent padding from
// a sprite image so the visible content's bottom edge aligns with the ground.
// Without this, sprites with bottom transparent padding "float" above the
// ground line because their bounding-box bottom isn't their visible bottom.
func cropToVisibleBounds(img image.Image) image.Image {
        bounds := img.Bounds()
        minX := bounds.Max.X
        minY := bounds.Max.Y
        maxX := bounds.Min.X
        maxY := bounds.Min.Y

        for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
                for x := bounds.Min.X; x < bounds.Max.X; x++ {
                        _, _, _, a := img.At(x, y).RGBA()
                        if a > 10 {
                                if x < minX {
                                        minX = x
                                }
                                if x > maxX {
                                        maxX = x
                                }
                                if y < minY {
                                        minY = y
                                }
                                if y > maxY {
                                        maxY = y
                                }
                        }
                }
        }
        if maxX < 0 || maxY < 0 {
                return img // fully transparent - return as-is
        }
        // 💡 FIX: Always use NewRGBA (0,0 origin), NOT SubImage.
        // SubImage returns offset bounds which cause DrawImage to draw at
        // wrong position (position drift = ghosting/floating artifact).
        cropW := maxX - minX + 1
        cropH := maxY - minY + 1
        dst := image.NewRGBA(image.Rect(0, 0, cropW, cropH))
        draw.Draw(dst, dst.Bounds(), img, image.Pt(minX, minY), draw.Src)
        return dst
}

const (
        CANVAS_W = 1024
        CANVAS_H = 687
        OFF_X    = 694
        OFF_Y    = 356
        // 💡 FIX 2026-08-07: Horizon line + ground zone (Spec 1A).
        // Sky zone: Y=0 to HORIZON_Y. No sprite feet may be placed here.
        // Ground zone: HORIZON_Y to GROUND_BOTTOM_Y. All sprite feet go here.
        HORIZON_Y       = 309 // 45% of CANVAS_H - sky/ground boundary
        GROUND_BOTTOM_Y = 515 // 75% of CANVAS_H - top of UI panel
        MAIN_FEET_Y     = 505 // main player/enemy feet (above UI panel top at 469... wait)
        BACK_FEET_Y     = 410 // summon/background entity feet (higher = further away)
)

// drawHitGlow paints a soft red radial halo behind a hit entity's body —
// the same "red hit halo" read as abyssScene.js's HIT_GLOW, so the flash
// stays unmistakable even on dark backgrounds and dark-bodied sprites.
// Drawn BEFORE the (tinted) sprite so it sits behind it.
// 💡 Stamped per-pixel as an NRGBA overlay: gg's gradient Pattern pipeline
// converts stop colors through premultiplied space, which shifted {255,64,32}
// toward green — a plain NRGBA stamp keeps the hue exact.
func drawHitGlow(dc *gg.Context, cx, cy, r float64) {
        ri := int(math.Ceil(r))
        if ri <= 0 {
                return
        }
        size := ri * 2
        img := image.NewNRGBA(image.Rect(0, 0, size, size))
        for y := 0; y < size; y++ {
                for x := 0; x < size; x++ {
                        dx := float64(x-ri) + 0.5
                        dy := float64(y-ri) + 0.5
                        d := math.Sqrt(dx*dx+dy*dy) / float64(ri)
                        if d >= 1 {
                                continue
                        }
                        a := uint8(110 * (1 - d))
                        if a == 0 {
                                continue
                        }
                        img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 64, B: 32, A: a})
                }
        }
        dc.DrawImage(img, int(cx)-ri, int(cy)-ri)
}

func GenerateCombatImage(c *gin.Context) {
        var req CombatRequest
        if err := c.ShouldBindJSON(&req); err != nil {
                c.JSON(400, gin.H{"error": err.Error()})
                return
        }

        // 💡 HUD 2026-11-06 (owner card audit: "you see the old hp bar onto the enemies
        // and player? It's there along side the new one... remove it"): "none-clean" =
        // the Node HUD v4 battle card's layer request. Identical to "none" (clean
        // battlefield, no HUD chrome) PLUS no legacy overhead HP bars / nameplate
        // pills — the Node compositor owns ALL unit UI on that card (compact plate
        // bottom-left; unit bars are deliberately gone for a clean cinematic field).
        // Normalized to "none" immediately so every existing none-path keeps working;
        // cleanUnits gates the five pill/bar painter sites below.
        cleanUnits := req.Hud == "none-clean"
        if cleanUnits {
                req.Hud = "none"
        }

        // Debug log for req.Action. If nil, turn crystal falls back to player[0].
        if req.Action != nil {
                log.Printf("[combat-render] Action present: attackerSide=%s attackerIndex=%d targetSide=%s targetIndex=%d combatType=%s",
                        req.Action.AttackerSide, req.Action.AttackerIndex,
                        req.Action.TargetSide, req.Action.TargetIndex,
                        req.CombatType)
        } else {
                log.Printf("[combat-render] Action is nil - turn crystal falls back to player[0]. combatType=%s players=%d enemies=%d summons=%d",
                        req.CombatType, len(req.Players), len(req.Enemies), len(req.Summons))
        }

        // Create Canvas
        dc := gg.NewContext(CANVAS_W, CANVAS_H)

        // 💡 VFX LAYERS MODE (2026-10-26): when the ultimate-video pipeline asks
        // for layers, combatant sprites (players / summons / enemies + their
        // ground shadows) are diverted onto a TRANSPARENT overlay context
        // instead of the scene, and the focus combatant (the ultimate's target,
        // or the dashing caster) is additionally isolated onto its own layer.
        // The response then carries: image = scene without combatants (bg),
        // sprites = every non-focus combatant (RGBA), focus = the isolated
        // combatant (RGBA), anchors = exact feet positions per combatant. Node
        // composites bg -> ground fx -> sprites -> air fx, which finally gives
        // under/over sprite layering for the summon circle + army-of-dead pit,
        // and kills the old rectangular hideRegion patch artifacts.
        vfxLayers := req.Vfx == "layers"
        var sdc, fdc *gg.Context
        type vfxAnchor struct {
                Side  string  `json:"side"`
                Index int     `json:"index"`
                X     float64 `json:"x"`     // sprite center x
                FeetY float64 `json:"feetY"` // ground line the sprite stands on
                W     float64 `json:"w"`
                H     float64 `json:"h"`
        }
        var vfxAnchors []vfxAnchor
        if vfxLayers {
                sdc = gg.NewContext(CANVAS_W, CANVAS_H)
                if req.FocusSide != "" {
                        fdc = gg.NewContext(CANVAS_W, CANVAS_H)
                }
                log.Printf("[combat-render] vfx layers mode: focus=%s/%d", req.FocusSide, req.FocusIndex)
        }
        layerCtx := func(side string, idx int) *gg.Context {
                if fdc != nil && req.FocusSide == side && req.FocusIndex == idx {
                        return fdc
                }
                return sdc
        }
        // shadowCtx: in classic mode shadows draw onto the scene (as always);
        // in layers mode they follow their sprite onto the overlay so a sinking
        // combatant takes its shadow with it.
        shadowCtx := func(side string, idx int) *gg.Context {
                if !vfxLayers {
                        return dc
                }
                return layerCtx(side, idx)
        }
        // drawCombatant: single choke point for every combatant sprite draw.
        // 💡 MULTI-TARGET CUTOUTS (2026-10-26, owner: "fix up the vfx for
        // individual and multiple opponents - instead of pulling down a cut out
        // of the sprite and the background just grab the individual or multiple
        // enemy sprites and affect them"): every combatant is ALSO drawn onto
        // its own transparent context; the response carries each cutout (cropped
        // to the sprite box, base64 PNG) alongside its anchor. The Node
        // compositor tints/flashes these REAL per-fighter sprites for single
        // targets and whole enemy rosters - no more rectangle patches sampled
        // from the flattened frame (sprite+background together).
        cutMap := map[string]*gg.Context{}
        drawCombatant := func(img image.Image, x, y int, side string, idx int, cx, feetY, w, h float64) {
                if !vfxLayers {
                        dc.DrawImage(img, x, y)
                        return
                }
                if c := layerCtx(side, idx); c != nil {
                        c.DrawImage(img, x, y)
                }
                key := fmt.Sprintf("%s|%d", side, idx)
                cc := cutMap[key]
                if cc == nil {
                        cc = gg.NewContext(CANVAS_W, CANVAS_H)
                        cutMap[key] = cc
                }
                cc.DrawImage(img, x, y)
                vfxAnchors = append(vfxAnchors, vfxAnchor{Side: side, Index: idx, X: cx, FeetY: feetY, W: w, H: h})
        }

        // 1. Background - FIXED
        assetsPath := "assets"

        // Try to load background
        var bgPath string
        if req.Background != "" {
                // Check if it's a full path or just filename
                if filepath.IsAbs(req.Background) || fileExists(req.Background) {
                        bgPath = req.Background
                } else {
                        bgPath = filepath.Join(assetsPath, "rpgasset", "environment", req.Background)
                }
        }

        // FIX 2026-09-17 (owner directive): the DEFAULT duel arena is now
        // spark_15.png - the arena with the stone-tiled floor. (spark_5, the
        // bright beach arena, was the 2026-09-11 pick; the owner picked the
        // tiled arena on 2026-09-17.) The Node client sends spark_15 for PvP
        // too; this guard covers direct API callers.
        if req.CombatType == "PVP" && (bgPath == "" || !fileExists(bgPath)) {
                bgPath = filepath.Join(assetsPath, "rpgasset", "environment", "spark_15.png")
        }
        // If no background specified or doesn't exist, use a deterministic default.
        // 💡 FIX: was getRandomEnvironment (random every render). Now uses
        // rank-based selection so the same dungeon always gets the same background.
        if bgPath == "" || !fileExists(bgPath) {
                bgPath = getRankBackground(req.Rank, assetsPath)
        }

        // 💀 CAPACITY SWAP (2026-09-20): owner ruling — the background must react
        // to the number and mass of the combatants. Small stages (env1/2/3 cave
        // platforms) cannot host a large party: probe the counted formation with
        // unit widths and swap to the stage's declared overflow arena when a side
        // cannot stand everyone. PvE only (PvP arenas are fixed wide stages).
        // 💀 FIX 2026-10-11 (owner fight-card audit): probe the FULL ROSTER
        // counts, not the visible ones. The old per-render visible count made
        // the arena swap TOGGLE mid-fight as enemies died ("the background
        // changes between turns and then returns to normal"). Roster counts are
        // constant for the whole fight, so the arena is chosen ONCE.
        // 💡 HUD round 2 (2026-10-26): the corner plate needs no sprite dodging,
        // so the formation shift is GONE - every battle renders the natural
        // formation again. The shift-aware probes stay; they now always see 0.
        hudShift := 0.0
        if req.CombatType != "PVP" {
                visP, _, visS, hasBoss := countVisibleCombatants(req)
                if suggest := groundOverflowIfNeededShifted(filepath.Base(bgPath), visP, len(req.Enemies), visS, hasBoss, hudShift); suggest != "" {
                        cand := filepath.Join(assetsPath, "rpgasset", "environment", suggest)
                        if fileExists(cand) {
                                log.Printf("[groundmap] capacity: %s cannot hold %dv%d (+%d summons, boss=%v) -> overflow to %s",
                                        filepath.Base(bgPath), visP, len(req.Enemies), visS, hasBoss, suggest)
                                bgPath = cand
                        }
                }
        }

        // 💡 GROUND MAP (2026-09-20): background filename key for the
        // per-background standable-ground map (see groundmap.go).
        bgName := filepath.Base(bgPath)

        // Load and composite background
        if bgPath != "" && fileExists(bgPath) {
                bgImg, err := utils.LoadImage(bgPath)
                if err == nil {
                        bgImg = imaging.Fill(bgImg, CANVAS_W, CANVAS_H, imaging.Center, imaging.NearestNeighbor)
                        dc.DrawImage(bgImg, 0, 0)
                } else {
                        // Fallback color
                        dc.SetHexColor("#1a1a1a")
                        dc.Clear()
                }
        } else {
                // Fallback color if no background found
                dc.SetHexColor("#1a1a1a")
                dc.Clear()
        }

        // Dark Overlay (40% black)
        // 💡 FIX 2026-08-07: Reduced from 102 (40%) to 80 (31%) to prevent
        // dark sprite areas (wolf legs, bat wings) from blending into the
        // background and appearing "floating" to viewers.
        dc.SetColor(color.RGBA{0, 0, 0, 80})
        dc.DrawRectangle(0, 0, CANVAS_W, CANVAS_H)
        dc.Fill()

        // 💡 2026-09-11 (owner directive): REMOVE the ground-ellipse turn
        // indicator - it read as a big colored blob under the sprite.
        // Replacement: a floating crystal drawn ABOVE the active unit's head.
        // Crystals are QUEUED here and painted in a dedicated pass AFTER the
        // nameplate pills so they hover on top of HP bars / name tags.
        // Asset: assets/rpgasset/ui/crystal.png (owner-supplied pixel art).
        var crystalQueue []struct {
                cx, headTopY, spriteH float64
                hasWorldNameplate bool
        }
        crystalSrc, crystalLoadErr := utils.LoadImage(filepath.Join(assetsPath, "rpgasset", "ui", "crystal.png"))
        if crystalLoadErr != nil {
                log.Printf("[combat-render] turn crystal asset missing (%v) - turn indicator disabled", crystalLoadErr)
        }
        queueTurnCrystal := func(cx, headTopY, spriteH float64, worldNameplate ...bool) {
                hasWorldNameplate := true
                if len(worldNameplate) > 0 {
                        hasWorldNameplate = worldNameplate[0]
                }
                crystalQueue = append(crystalQueue, struct {
                        cx, headTopY, spriteH float64
                        hasWorldNameplate bool
                }{cx, headTopY, spriteH, hasWorldNameplate})
        }
        // isAttacker checks if the entity at (side, index) is the active attacker.
        // When req.Action is nil (static PvE renders), falls back to highlighting
        // player[0] so the turn indicator always renders.
        isAttacker := func(side string, index int) bool {
                if req.Action == nil {
                        return side == "player" && index == 0
                }
                return req.Action.AttackerSide == side && req.Action.AttackerIndex == index
        }

        // 🔴 HIT FLASH (owner 2026-10-20: "that red overlay when a creature in
        // the abyss takes damage — do the same for pvp, regular dungeons and
        // even ruins"): when the CURRENT action dealt damage, the TARGET entity
        // flashes red on this static card — the same makeRedFlash treatment the
        // animator gives its impact frames, mirroring abyssScene.js's HIT_TINT.
        // Read per-render from req.Action — never baked into cached sprites.
        const hitFlashStrength = 0.5
        isHitTarget := func(side string, index int) bool {
                if req.Action == nil {
                        return false
                }
                return req.Action.Damage > 0 && !req.Action.Missed &&
                        req.Action.TargetSide == side && req.Action.TargetIndex == index
        }

        // 2. Mobs / Enemies - slot table (EnemySlots) + crop-then-resize-by-height.
        // Determine avg level for sprite selection
        avgLevel := 1
        if len(req.Players) > 0 {
                sum := 0
                for _, p := range req.Players {
                        sum += p.Level
                }
                avgLevel = sum / len(req.Players)
        }

        type RenderItem struct {
                img       image.Image
                x, y      float64
                feetY     float64 // FIX 2026-09-11: depth sort key (top-y favored tall sprites)
                hpPercent float64
                origIndex int    // carries the original enemy index through the Y-sort
                name      string // for nameplate pill
        }
        var mobQueue []RenderItem

        // FIX 2026-09-11: nameplate pills are now collected while sprites draw and
        // painted in ONE collision-resolved pass after every sprite exists. Before,
        // each mob drew its pill immediately, so (a) a later-drawn sprite covered
        // the pill of the mob behind it (ghost label clipped in E12) and (b) pills
        // of stacked mobs overlapped each other into unreadable label soup (E5/E8/
        // E11). pillH mirrors drawNameplatePill's height.
        const pillH = 16.0
        type pillItem struct {
                cx, bottomY float64
                name        string
        }
        var pillQueue []pillItem

        // 💡 FIX 2026-09-11 (visual audit): resolve every enemy sprite up front,
        // then spread same-family duplicates across the family pool so one
        // encounter never shows identical twin sprites side by side.
        // 💀 FIX 2026-10-11 (owner fight-card audit): resolve the FULL ROSTER —
        // dead enemies included. Previously dead entries resolved to "" and were
        // skipped by the dedupe, so every death reshuffled the surviving
        // twins' family variants ("enemy sprites swap when another dies").
        // Reserving variants for the whole roster makes the assignment stable
        // for the entire fight; dead entries are simply not DRAWN later.
        resolvedEnemyFiles := make([]string, len(req.Enemies))
        summonEnemyPaths := make([]string, len(req.Enemies))
        for i, enemy := range req.Enemies {
                if enemy.Mode == "summon" && enemy.Species != "" && enemy.CurrentHP > 0 {
                        // 💡 FIX 2026-09-17: abyss wild summons render their actual
                        // summon species sprite (GetSummonSpritePath returns a full
                        // path - summons live outside rpgasset/enemies).
                        summonEnemyPaths[i] = GetSummonSpritePath(enemy.Species, assetsPath)
                        continue
                }
                rotIdx := i
                // FIX 2026-09-11: rotation previously ALWAYS used the enemy array
                // position, so a payload spriteIndex was dead data. Honor spriteIndex
                // when the Node side sends one (>0); position remains the fallback.
                if enemy.SpriteIndex > 0 {
                        rotIdx = enemy.SpriteIndex
                }
                // 💡 FIX 2026-09-11 (facing audit): bucket by the ENEMY's own level.
                // The payload's per-enemy level was dropped by types.go, so the
                // fallback buckets keyed off the party's average level and every
                // mob rendered as the party-tier element (ice wolves as fire blobs).
                lvl := enemy.Level
                if lvl <= 0 {
                        lvl = avgLevel // legacy payloads without per-enemy level
                }
                resolvedEnemyFiles[i] = filepath.Base(GetEnemySpritePath(enemy.Name, lvl, rotIdx, enemy.IsBoss, assetsPath))
        }
        enemySeeds := make([]int, len(req.Enemies))
        for i := range req.Enemies {
                enemySeeds[i] = req.Enemies[i].SpriteIndex
        }
        resolvedEnemyFiles = DedupeEnemySprites(resolvedEnemyFiles, enemySeeds)

        // 💀 FORMATION (2026-09-20): resolve ALL enemy sprites BEFORE assigning
        // positions, so the ground-map formation can pack them by REAL post-resize
        // width (mass-aware arrangement: wide bosses consume more frontage, rows
        // wrap onto the next measured ground line when a row is full).
        type enemySpriteItem struct {
                img       image.Image
                w, h      int
                hpPerc    float64
                origIndex int
                name      string
        }
        var eItems []enemySpriteItem
        // 💀 FIX 2026-10-11 (owner fight-card audit): positions are pinned per
        // ORIGINAL roster index. The formation is packed from the FULL roster
        // width sequence — INCLUDING dead members, whose sprite is loaded just
        // to measure its real width (never drawn) — so the pack result is
        // byte-identical to the all-alive case and each surviving enemy draws
        // at ITS OWN roster slot. A death clears that enemy's position WITHOUT
        // shifting the survivors ("dead enemies disappear from their actual
        // positions; survivors keep their sprites and positions").
        packWidths := make([]float64, len(req.Enemies))
        for i, enemy := range req.Enemies {
                spritePath := summonEnemyPaths[i]
                if spritePath == "" {
                        spritePath = filepath.Join(assetsPath, "rpgasset", "enemies", resolvedEnemyFiles[i])
                }
                eSprite, err := utils.LoadImage(spritePath)
                if err != nil {
                        continue
                }

                // Crop FIRST, then resize by fixed HEIGHT. Width floats by aspect ratio.
                eSprite = cropToVisibleBounds(eSprite)
                targetH := pveEnemySpriteH // 170
                if enemy.IsBoss {
                        targetH = pveBossSpriteH // 210
                }
                eSprite = imaging.Resize(eSprite, 0, targetH, imaging.NearestNeighbor)

                // 💀 FIX 2026-10-11: dead enemies are MEASURED but never drawn —
                // the old justDied exception rendered a red-tinted "purple"
                // corpse that read as a different monster still standing there.
                if enemy.CurrentHP <= 0 {
                        packWidths[i] = float64(eSprite.Bounds().Dx())
                        continue
                }

                // Side-based facing - enemies on RIGHT side face LEFT
                if flipForSide(filepath.Base(spritePath), false) {
                        eSprite = imaging.FlipH(eSprite)
                }

                hpPerc := 0.0
                if enemy.MaxHP > 0 {
                        hpPerc = float64(enemy.CurrentHP) / float64(enemy.MaxHP)
                }
                w, h := eSprite.Bounds().Dx(), eSprite.Bounds().Dy()
                eItems = append(eItems, enemySpriteItem{img: eSprite, w: w, h: h, hpPerc: hpPerc, origIndex: i, name: enemy.Name})
                packWidths[i] = float64(w)
        }

        // 💀 GROUND MAP formation plan: width-aware packing into THIS background's
        // standable enemy zone. Falls back to the legacy slot table (still
        // ground-adjusted) when the background has no formation data.
        // 💀 FIX 2026-10-11: packed from the FULL roster width sequence, and each
        // drawn enemy takes the slot of its ORIGINAL roster index (origIndex),
        // not its position among the visible survivors.
        enemySlots := groundPlanFormation(bgName, "enemy", packWidths)
        for _, it := range eItems {
                var feetX, feetY float64
                if enemySlots != nil && it.origIndex < len(enemySlots) {
                        feetX, feetY = enemySlots[it.origIndex].X, enemySlots[it.origIndex].Y
                } else {
                        // Position from EnemySlots table - no inline math.
                        slot := slotFor(EnemySlots, it.origIndex)
                        feetX = slot.X
                        // 💡 GROUND MAP (2026-09-20): re-anchor the depth ladder so every row
                        // stands on THIS background's measured standable ground (env caves:
                        // no more back rows floating over lava; beaches: deepest row on sand).
                        feetY = groundAdjustedY(bgName, "enemy", slot.Y)
                }

                // Convert feet position to draw position (top-left anchor for DrawImage)
                ex := feetX - float64(it.w)/2
                ey := feetY - float64(it.h)

                mobQueue = append(mobQueue, RenderItem{img: it.img, x: ex, y: ey, feetY: feetY, hpPercent: it.hpPerc, origIndex: it.origIndex, name: it.name})
        }
        // Sort by FEET Y (Painter's Algorithm)
        // FIX 2026-09-11: was sorting by sprite TOP y, which drew tall sprites
        // (210px bosses) before short ones at the same feet line regardless of
        // actual depth, making front mobs paint behind boss bodies.
        sort.Slice(mobQueue, func(i, j int) bool {
                return mobQueue[i].feetY < mobQueue[j].feetY
        })

        // Draw Mobs
        for _, mob := range mobQueue {
                mobW := float64(mob.img.Bounds().Dx())
                mobH := float64(mob.img.Bounds().Dy())
                // Shadow (drawn FIRST, under everything) - at feet position
                // 💡 VFX LAYERS: the shadow follows its sprite onto the overlay
                utils.DrawShadow(shadowCtx("enemy", mob.origIndex), mob.x+mobW/2, mob.y+mobH-2, mobW*0.6, 0.85)
                // 💡 TURN INDICATOR: floating crystal above the attacker's head.
                if isAttacker("enemy", mob.origIndex) {
                        cx := mob.x + float64(mob.img.Bounds().Dx())/2
                        queueTurnCrystal(cx, mob.y, float64(mob.img.Bounds().Dy()))
                }
                // 🔴 HIT FLASH: this creature just took damage
                mobImg := mob.img
                if isHitTarget("enemy", mob.origIndex) {
                        mobImg = makeRedFlash(mobImg, hitFlashStrength)
                        drawHitGlow(dc, mob.x+float64(mob.img.Bounds().Dx())/2, mob.y+float64(mob.img.Bounds().Dy())*0.5, float64(mob.img.Bounds().Dy())*0.62)
                }
                // Sprite
                // 💡 VFX LAYERS: combatant draws divert to the overlay (+anchor)
                drawCombatant(mobImg, int(mob.x), int(mob.y), "enemy", mob.origIndex, mob.x+mobW/2, mob.y+mobH, mobW, mobH)

                // ENEMY HP BAR + nameplate pill — SKIPPED in none-clean mode (Node HUD v4 card
                // owns all unit UI; owner 2026-11-06: "the old hp bar onto the enemies and
                // player... remove it").
                if !cleanUnits {
                        hpBarTopY := mob.y - 15
                        if mob.hpPercent > 0 {
                                uiPath := func(f string) string { return filepath.Join(assetsPath, "rpgasset", "ui", f) }
                                hpBarImg, err := utils.LoadImage(uiPath("hp5.png"))
                                if err == nil {
                                        bx := mob.x + (float64(mob.img.Bounds().Dx())-100.0)/2
                                        by := mob.y - 15
                                        hpBarTopY = by
                                        drawOverheadHPBar(dc, bx, by, 100, 12, mob.hpPercent, hpBarImg)
                                }
                        }

                        // Nameplate pill above HP bar - queued for the collision pass
                        cx := mob.x + float64(mob.img.Bounds().Dx())/2
                        pillQueue = append(pillQueue, pillItem{cx: cx, bottomY: hpBarTopY - 2, name: mob.name})
                }
        }

        // 💡 Summoner System: Draw summoned allies.
        // 💀 FORMATION (2026-09-20): collect → plan by real width → draw, so
        // summons pack the background's measured summon zone (cave platforms:
        // no more summons hovering over lava at legacy X=60).
        // Slot table (SummonSlots) remains the legacy fallback + crop-then-resize-by-height (75px).

        // FIX (2026-08-16): Skip in PvP -- regular PvP summons use ownerIndex
        // for side-based positioning (added below), not the PvE left-side slots.
        if req.CombatType != "PVP" {
                type summonSpriteItem struct {
                        img       image.Image
                        w, h      int
                        origIndex int
                        name      string
                        maxHP     int
                        curHP     int
                }
                var sItems []summonSpriteItem
                // 💀 FIX 2026-10-11: full-roster width sequence (dead summons
                // measured, never drawn) + slot per ORIGINAL index — same
                // treatment as enemies.
                packSummonWidths := make([]float64, len(req.Summons))
                for i, summon := range req.Summons {
                        spritePath := GetSummonSpritePath(summon.Species, assetsPath)
                        sSprite, err := utils.LoadImage(spritePath)
                        if err != nil {
                                continue
                        }

                        // Crop FIRST, then resize by fixed HEIGHT (75px).
                        sSprite = cropToVisibleBounds(sSprite)
                        sSprite = imaging.Resize(sSprite, 0, pveSummonSpriteH, imaging.NearestNeighbor)

                        // 💀 FIX 2026-10-11: dead summons are measured but never
                        // drawn (the old justDied corpse tint is gone).
                        if summon.CurrentHP <= 0 {
                                packSummonWidths[i] = float64(sSprite.Bounds().Dx())
                                continue
                        }

                        // Summon facing via flipForSide.
                        if strings.Contains(summon.Species, "ship_") {
                                sSprite = imaging.Rotate90(sSprite)
                        } else {
                                summonSpriteFile := filepath.Base(GetSummonSpritePath(summon.Species, assetsPath))
                                if flipForSide(summonSpriteFile, true) {
                                        sSprite = imaging.FlipH(sSprite)
                                }
                        }

                        summonName := summon.Name
                        if summonName == "" {
                                summonName = summon.Species
                        }
                        w, h := sSprite.Bounds().Dx(), sSprite.Bounds().Dy()
                        sItems = append(sItems, summonSpriteItem{img: sSprite, w: w, h: h, origIndex: i, name: summonName, maxHP: summon.MaxHP, curHP: summon.CurrentHP})
                        packSummonWidths[i] = float64(w)
                }

                // 💀 GROUND MAP formation plan for the summon zone.
                // HUD V2: summons shift with the party (they stand behind it).
                summonSlots := groundPlanFormationShifted(bgName, "summon", packSummonWidths, hudShift)
                for _, it := range sItems {
                        var summonFeetX, summonFeetY float64
                        if summonSlots != nil && it.origIndex < len(summonSlots) {
                                summonFeetX, summonFeetY = summonSlots[it.origIndex].X, summonSlots[it.origIndex].Y
                        } else {
                                // Position from SummonSlots table - no inline math.
                                slot := slotFor(SummonSlots, it.origIndex)
                                summonFeetX = slot.X
                                // 💡 GROUND MAP (2026-09-20): per-background summon depth rows.
                                summonFeetY = groundAdjustedY(bgName, "summon", slot.Y)
                        }

                        // Convert feet to draw position
                        sx := summonFeetX - float64(it.w)/2
                        sy := summonFeetY - float64(it.h)

                        // Shadow at feet
                        // 💡 VFX LAYERS: shadow follows its sprite onto the overlay
                        utils.DrawShadow(shadowCtx("summon", it.origIndex), summonFeetX, summonFeetY-2, float64(it.w)*0.6, 0.85)

                        // Turn indicator - floating crystal above head
                        if isAttacker("summon", it.origIndex) {
                                queueTurnCrystal(summonFeetX, sy, float64(it.h))
                        }

                        // 🔴 HIT FLASH: this summon just took damage
                        summonImg := it.img
                        if isHitTarget("summon", it.origIndex) {
                                summonImg = makeRedFlash(summonImg, hitFlashStrength)
                                drawHitGlow(dc, summonFeetX, float64(sy)+float64(it.h)*0.5, float64(it.h)*0.62)
                        }

                        // Sprite
                        // 💡 VFX LAYERS: combatant draws divert to the overlay (+anchor)
                        drawCombatant(summonImg, int(sx), int(sy), "summon", it.origIndex, summonFeetX, summonFeetY, float64(it.w), float64(it.h))

                        // HP bar + nameplate pill — skipped in none-clean mode (Node HUD v4 card)
                        if !cleanUnits {
                                hpBarTopY := sy - 12
                                if it.maxHP > 0 && it.curHP > 0 {
                                        uiPath2 := func(f string) string { return filepath.Join(assetsPath, "rpgasset", "ui", f) }
                                        hpBarImg, err := utils.LoadImage(uiPath2("hp5.png"))
                                        if err == nil {
                                                barW := 70.0
                                                barH := 10.0
                                                hpPerc := float64(it.curHP) / float64(it.maxHP)
                                                currentBarW := int(barW * hpPerc)
                                                if currentBarW < 1 {
                                                        currentBarW = 1
                                                }
                                                hpBarImg = imaging.Resize(hpBarImg, currentBarW, int(barH), imaging.NearestNeighbor)
                                                bx := summonFeetX - barW/2
                                                by := sy - 12
                                                hpBarTopY = by
                                                dc.DrawImage(hpBarImg, int(bx), int(by))
                                        }
                                }

                                // Nameplate pill above HP bar - queued for the collision pass
                                pillQueue = append(pillQueue, pillItem{cx: summonFeetX, bottomY: hpBarTopY - 2, name: it.name})
                        }
                }
        } // end if combatType != "PVP"

        // FIX (2026-08-16): Regular PvP summon rendering -- split by ownerIndex.
        if req.CombatType == "PVP" && !(req.CombatType == "PVP" && len(req.Players) >= 2 && req.Players[0].Mode == "summon" && req.Players[0].Species != "" && req.Players[1].Mode == "summon" && req.Players[1].Species != "") && len(req.Summons) > 0 {
                // FIX 2026-09-11: right summon sat at x=820 while its owner stood at
                // x=800 - the slime painted straight over the master's face (E4).
                // Slots moved OUTWARD of both owners (owners at 220/800).
                pvpSummonSlots := []struct{ x, y float64 }{
                        {110, 420},
                        {915, 420},
                }
                for i, summon := range req.Summons {
                        if summon.CurrentHP <= 0 && !summon.JustDied {
                                continue
                        }
                        spritePath := GetSummonSpritePath(summon.Species, assetsPath)
                        sSprite, err := utils.LoadImage(spritePath)
                        if err != nil {
                                continue
                        }
                        sSprite = cropToVisibleBounds(sSprite)
                        sSprite = imaging.Resize(sSprite, 0, pveSummonSpriteH, imaging.NearestNeighbor)
                        ownerIdx := summon.OwnerIndex
                        if ownerIdx < 0 || ownerIdx > 1 {
                                ownerIdx = i % 2
                        }
                        if strings.Contains(summon.Species, "ship_") {
                                sSprite = imaging.Rotate90(sSprite)
                        } else {
                                summonSpriteFile := filepath.Base(spritePath)
                                if flipForSide(summonSpriteFile, ownerIdx == 0) {
                                        sSprite = imaging.FlipH(sSprite)
                                }
                        }
                        if summon.CurrentHP <= 0 {
                                sSprite = utils.TintImage(sSprite, color.RGBA{80, 0, 80, 180})
                        }
                        pos := pvpSummonSlots[ownerIdx]
                        // 💀 GROUND MAP (2026-09-20): keep the fixed PvP summon X on
                        // this background's standable summon zone (cave-safe).
                        summonFeetX := groundClampX(bgName, "summon", pos.x)
                        summonFeetY := pos.y
                        sSpriteW := sSprite.Bounds().Dx()
                        sSpriteH := sSprite.Bounds().Dy()
                        sx := summonFeetX - float64(sSpriteW)/2
                        sy := summonFeetY - float64(sSpriteH)
                        // 💡 VFX LAYERS: shadow follows its sprite onto the overlay
                        utils.DrawShadow(shadowCtx("summon", i), summonFeetX, summonFeetY-2, float64(sSpriteW)*0.6, 0.85)
                        if isAttacker("summon", i) {
                                queueTurnCrystal(summonFeetX, sy, float64(sSpriteH))
                        }
                        // 🔴 HIT FLASH: this summon just took damage
                        pvpSummonImg := sSprite
                        if isHitTarget("summon", i) {
                                pvpSummonImg = makeRedFlash(pvpSummonImg, hitFlashStrength)
                                drawHitGlow(dc, summonFeetX, float64(sy)+float64(sSpriteH)*0.5, float64(sSpriteH)*0.62)
                        }
                        // 💡 VFX LAYERS: combatant draws divert to the overlay (+anchor)
                        drawCombatant(pvpSummonImg, int(sx), int(sy), "summon", i, summonFeetX, summonFeetY, float64(sSpriteW), float64(sSpriteH))
                        hpBarTopY := sy - 12
                        if summon.MaxHP > 0 && summon.CurrentHP > 0 {
                                hpPerc := math.Max(0, math.Min(1, float64(summon.CurrentHP)/float64(summon.MaxHP)))
                                drawOverheadHPBar(dc, summonFeetX-40, hpBarTopY, 80, 10, hpPerc, nil)
                        }
                        summonName := summon.Name
                        if summonName == "" {
                                summonName = summon.Species
                        }
                        pillQueue = append(pillQueue, pillItem{cx: summonFeetX, bottomY: hpBarTopY - 2, name: summonName})
                }
        }

        // 💡 FIX 2026-08-08: Dedicated PvP-summon render path.
        // Decoupled from drawPvPFighter (shared with 1v1) so summon scale,
        // position, and z-order can be tuned independently.
        //
        // Detection: both players are summons (mode="summon" + species set).
        isPvPSummonDuel := req.CombatType == "PVP" && len(req.Players) >= 2 &&
                req.Players[0].Mode == "summon" && req.Players[0].Species != "" &&
                req.Players[1].Mode == "summon" && req.Players[1].Species != ""

        // PvP-summon sprites drawn HERE (before UI panels) so panels occlude
        // any upper-body overlap (z-order fix #3).
        if isPvPSummonDuel {
                // #2: Scale by HEIGHT (not width) so visually different-shaped sprites
                // (square plaguefang vs wide giant) end up perceptually similar in size.
                // Target height: 180px post-crop. Width varies by aspect ratio.
                const pvpSummonSpriteH = 180

                // #4: Repositioned outward, symmetric, 100px+ clear of panel edges.
                // Left panel inner edge: X=431. Left summon at X=220 → range ~115-325.
                //   Gap to panel: 431-325 = 106px ✅ (>100px)
                // Right panel inner edge: X=571. Right summon at X=800 → range ~695-905.
                //   Gap to panel: 695-571 = 124px ✅ (>100px)
                // Gap between summons: 695-325 = 370px ✅
                //
                // 💡 FIX 2026-08-08: Feet Y raised from MAIN_FEET_Y (505) to 450.
                // Panel top edge is at Y=469 (normY(113)). At Y=505, sprite feet
                // extended 36px INTO the panel zone, causing clipping of legs/shield.
                // Shadow extends 16px below feet (radius_y=18, center at feetY-2).
                // At Y=465, shadow bottom=481, overlapped panel top (469) by 12px.
                // At Y=445, shadow bottom=461, 8px clear of panel top. ✅
                // legacy default: const pvpSummonFeetY = 455
                // 💡 GROUND MAP (2026-09-20): per-background PvP feet line
                // (defaults to legacy 455 when the background has no entry).
                pvpSummonFeetY := int(groundPvpFeetY(bgName))
                // 💀 GROUND MAP (2026-09-20): fixed duel X clamped into the
                // background's standable player/enemy zones (cave-safe).
                // 💡 HUD round 2 (2026-10-26): the corner plate needs no sprite
                // dodging - duelists keep the classic 220/800 positions.
                pvpSummonPositions := []struct{ x, y int }{
                        {int(groundClampX(bgName, "player", 220)), pvpSummonFeetY},
                        {int(groundClampX(bgName, "enemy", 800)), pvpSummonFeetY},
                }

                for i, pos := range pvpSummonPositions {
                        player := req.Players[i]
                        spritePath := GetSummonSpritePath(player.Species, assetsPath)
                        sprite, err := utils.LoadImage(spritePath)
                        if err != nil {
                                continue
                        }
                        if player.CurrentHP <= 0 {
                                sprite = utils.TintImage(sprite, color.RGBA{80, 0, 80, 180})
                        }

                        // #2: Crop FIRST (remove transparent padding), THEN resize to target height.
                        // This ensures both sprites have the same visible height after resize,
                        // regardless of how much padding their raw assets have.
                        sprite = cropToVisibleBounds(sprite)
                        rawH := sprite.Bounds().Dy()
                        if rawH > 0 {
                                sprite = imaging.Resize(sprite, 0, pvpSummonSpriteH, imaging.NearestNeighbor)
                        }

                        // Facing: left side faces RIGHT, right side faces LEFT
                        spriteFile := filepath.Base(spritePath)
                        if flipForSide(spriteFile, i == 0) {
                                sprite = imaging.FlipH(sprite)
                        }

                        sW := sprite.Bounds().Dx()
                        sH := sprite.Bounds().Dy()
                        drawX := pos.x - sW/2
                        drawY := pos.y - sH

                        // Shadow at feet - wide flat ellipse (looks like ground shadow, doesn't overlap panel)
                        // rx = 60% of sprite width (wide), ry = 12px (flat). Total height = 24px.
                        // 💡 VFX LAYERS: shadow follows its sprite onto the overlay
                        utils.DrawShadowEllipse(shadowCtx("player", i), float64(pos.x), float64(pos.y)-2, float64(sW)*0.6, 12, 0.85)

                        if isAttacker("player", i) {
                                queueTurnCrystal(float64(pos.x), float64(drawY), float64(sH))
                        }

                        // 🔴 HIT FLASH: this summon-mode duelist just took damage
                        duelPlayerImg := sprite
                        if isHitTarget("player", i) {
                                duelPlayerImg = makeRedFlash(duelPlayerImg, hitFlashStrength)
                                drawHitGlow(dc, float64(pos.x), float64(drawY)+float64(sH)*0.5, float64(sH)*0.62)
                        }

                        // 💡 VFX LAYERS: combatant draws divert to the overlay (+anchor)
                        drawCombatant(duelPlayerImg, drawX, drawY, "player", i, float64(pos.x), float64(pos.y), float64(sW), float64(sH))

                        // FIX 2026-09-11: duel summons had NO overhead HP bar and no
                        // nameplate (E3 showed both duelists bar-less while 1v1 humans
                        // had bars). Draw the same bar drawPvPFighter uses, and queue
                        // the nameplate for the collision pass.
                        hpPercent := 0.0
                        if player.MaxHP > 0 {
                                hpPercent = math.Max(0, math.Min(1, float64(player.CurrentHP)/float64(player.MaxHP)))
                        }
                        // HP bar + duel nameplate — skipped in none-clean mode (Node HUD v4 card)
                        if !cleanUnits {
                                if hpBarImg, err := utils.LoadImage(filepath.Join(assetsPath, "rpgasset", "ui", "hp5.png")); err == nil && hpPercent > 0 {
                                        barW := int(100 * hpPercent)
                                        if barW < 1 {
                                                barW = 1
                                        }
                                        hpBarImg = imaging.Resize(hpBarImg, barW, 10, imaging.NearestNeighbor)
                                        dc.DrawImage(hpBarImg, drawX+10, drawY-15)
                                }
                                duelName := player.Name
                                if duelName == "" {
                                        duelName = player.Species
                                }
                                pillQueue = append(pillQueue, pillItem{cx: float64(pos.x), bottomY: float64(drawY) - 18, name: duelName})
                        }
                }
        }

        // 3. UI Base Layer
        uiPath := func(f string) string { return filepath.Join(assetsPath, "rpgasset", "ui", f) }

        drawImage := func(path string, x, y, w, h int) {
                img, err := utils.LoadImage(path)
                if err == nil {
                        if w > 0 && h > 0 {
                                img = imaging.Resize(img, w, h, imaging.NearestNeighbor)
                        }
                        dc.DrawImage(img, normX(x), normY(y))
                }
        }

        // UI elements
        // 💡 FIX 2026-08-08: PvP now draws a MIRRORED player_state panel on the right
        // side for player 2 (was missing entirely). Options_menu.png is PvE-only.
        // In PvE: left panel (player_state) + right panel (Options_menu action buttons).
        // In PvP: left panel (player 1 state) + right panel (player 2 state, mirrored).
        // 💡 HUD 2026-10-26: the legacy parchment panels are skipped whenever the
        // request selects a redesigned HUD (v2/v3) or a clean frame (none).
        if !hudSkipLegacyPanels(req) {
        drawImage(uiPath("player_state.png"), -716, 113, 453, 244)
        drawImage(uiPath("heart.png"), -678, 209, 38, 47)
        drawImage(uiPath("mana.png"), -673, 256, 29, 44)
        if req.CombatType == "PVP" && len(req.Players) > 1 {
                // 💡 FIX 2026-08-08 #3: Right panel mirrored with same margin as left.
                // Left panel: X=-22 (22px off-canvas left), width 453 → right edge at 431.
                // Right panel: right edge at canvas_w - 22 = 1002 → X = 1002 - 453 = 549.
                // normX(-145) = -145 + 694 = 549. Right edge = 549 + 453 = 1002. ✅
                panelImg, err := utils.LoadImage(uiPath("player_state.png"))
                if err == nil {
                        panelImg = imaging.Resize(panelImg, 453, 244, imaging.NearestNeighbor)
                        panelImg = imaging.FlipH(panelImg)
                        dc.DrawImage(panelImg, normX(-145), normY(113))
                }
                // Heart icon - mirrored position (right side of right panel)
                heartImg, err := utils.LoadImage(uiPath("heart.png"))
                if err == nil {
                        heartImg = imaging.Resize(heartImg, 38, 47, imaging.NearestNeighbor)
                        dc.DrawImage(heartImg, normX(-111), normY(209))
                }
                manaImg, err := utils.LoadImage(uiPath("mana.png"))
                if err == nil {
                        manaImg = imaging.Resize(manaImg, 29, 44, imaging.NearestNeighbor)
                        dc.DrawImage(manaImg, normX(-106), normY(256))
                }
        }
        } // end legacy parchment panels (HUD-gated)
        // 2026-10-24 (owner): the Options_menu attack-buttons plate is gone from
        // battle cards (abyss is rendered Node-side and keeps its own UI).
        // Actions are chosen with chat commands, the drawn buttons were dead art.
        // 💡 HUD "none" (2026-10-26): the rank banner drops too - the ultimate
        // video draws its own title banner over the base frame. v2/v3 KEEP it.
        if req.Hud != "none" && req.Hud != "none-v2" {
                drawImage(uiPath("banner.png"), -582, -410, 800, 160)
        }

        // 💡 FIX 2026-08-08: Text name labels on ALL PvP panels (1v1 + summon).
        // Portraits removed for all PvP - text label replaces them.
        // Placement spec:
        //   - Horizontally centered within EACH panel's own width (panel-center, not canvas-center)
        //   - Vertically centered in the top strip (between panel top border and scroll-divider line)
        //   - Font size shrinks to fit panel inner width with 10px margin on each side
        //
        // Panel geometry (canvas coordinates):
        //   Left panel:  X=-22 to 431, center X = 204.5
        //   Right panel: X=549 to 1002, center X = 775.5
        //   Top border (ornate):  Y=469 to ~489 (panel Y=20)
        //   Scroll divider line:  Y=549 (panel Y=80)
        //   Top strip center:     Y=(489+549)/2 = 519
        if req.CombatType == "PVP" && len(req.Players) >= 2 && !hudSkipLegacyPanels(req) {
                // Panel centers (using full panel bounds, not visible bounds)
                panelCenters := []float64{204.5, 775.5}
                // Top strip vertical center (between ornate top border and scroll divider)
                const labelY = 519.0
                // Panel inner width (between ornate side borders, ~20px each side)
                const panelInnerW = 453.0 - 40.0 // 413px
                // Max text width with 10px margin each side
                const maxTextW = panelInnerW - 20.0 // 393px

                boldFontPath := filepath.Join(assetsPath, "rpgasset", "ui", "Inter-Bold.ttf")
                for i, player := range req.Players {
                        // Draw HP/EN bars for player 2 in PvP-summon (player 1 bars drawn in section 4)
                        if i == 1 {
                                // P2 bars: positioned WITHIN right panel (same offsets as left panel bars).
                                // Left panel bars at canvas X=54, 144, 235 (offsets 76, 166, 257 from panel left at -22).
                                // Right panel at X=549. Same offsets: 549+76=625, 549+166=715, 549+257=806.
                                // Reversed segment order (seg3, seg2, seg1) + flipped images for mirrored fill.
                                // normX values: 625-694=-69, 715-694=21, 806-694=112.
                                p2HpCoords := []int{-69, 21, 112}
                                p2EnCoords := []int{-73, 17, 108}
                                p2HpSeg := float64(player.MaxHP) / 3.0
                                p2EnSeg := float64(player.MaxEnergy) / 3.0
                                for j := 0; j < 3; j++ {
                                        segIdx := 2 - j // reverse: j=0→segIdx=2, j=1→segIdx=1, j=2→segIdx=0
                                        hCur := math.Max(0, math.Min(p2HpSeg, float64(player.CurrentHP)-(float64(segIdx)*p2HpSeg)))
                                        drawBarFlipped(dc, uiPath, normX(p2HpCoords[j]), normY(209), hCur, p2HpSeg, "hp", 121, 47)
                                        eCur := math.Max(0, math.Min(p2EnSeg, float64(player.Energy)-(float64(segIdx)*p2EnSeg)))
                                        drawBarFlipped(dc, uiPath, normX(p2EnCoords[j]), normY(256), eCur, p2EnSeg, "mana", 119, 42)
                                }
                        }

                        name := player.Name
                        if name == "" {
                                name = player.Species
                        }
                        if name == "" {
                                continue
                        }

                        // Try font sizes from 28 down to 14 until the name fits
                        for fontSize := 28; fontSize >= 14; fontSize -= 2 {
                                face, err := utils.LoadFont(boldFontPath, float64(fontSize))
                                if err != nil {
                                        continue
                                }
                                dc.SetFontFace(face)
                                textW, _ := dc.MeasureString(name)

                                if textW <= maxTextW || fontSize == 14 {
                                        // Draw text centered in panel
                                        // Shadow for readability
                                        dc.SetColor(color.RGBA{0, 0, 0, 200})
                                        dc.DrawStringAnchored(name, panelCenters[i]+2, labelY+2, 0.5, 0.5)
                                        // White text
                                        dc.SetColor(color.RGBA{255, 255, 255, 255})
                                        dc.DrawStringAnchored(name, panelCenters[i], labelY, 0.5, 0.5)
                                        break
                                }
                        }
                }
        }

        // 4. UI Bars (Main Player)
        // ⚠️ NOTE: section 6 (battlefield sprites) is nested inside this block -
        // the outer condition MUST NOT depend on the HUD mode or v2/v3/none
        // would lose every player sprite. Only the legacy bars are HUD-gated.
        if len(req.Players) > 0 {
                p := req.Players[0]

                // Draw HP and Energy Bars
                // 💡 HUD 2026-10-26: skipped for v2/v3/none - the new HUD paints
                // its own continuous bars with numeric readouts (see hud.go).
                if !hudSkipLegacyPanels(req) {
                hpCoords := []int{-640, -550, -459}
                enCoords := []int{-644, -555, -465}
                hpSeg := float64(p.MaxHP) / 3.0
                enSeg := float64(p.MaxEnergy) / 3.0

                for i := 0; i < 3; i++ {
                        hCur := math.Max(0, math.Min(hpSeg, float64(p.CurrentHP)-(float64(i)*hpSeg)))
                        drawBar(dc, uiPath, normX(hpCoords[i]), normY(209), hCur, hpSeg, "hp", 121, 47)

                        eCur := math.Max(0, math.Min(enSeg, float64(p.Energy)-(float64(i)*enSeg)))
                        drawBar(dc, uiPath, normX(enCoords[i]), normY(256), eCur, enSeg, "mana", 119, 42)
                }
                }

                // 💡 FIX 2026-09-11 (visual audit round 2): REMOVED the portrait block.
                // It resized the player sprite to 314px, cropped the top 30% and drew it
                // INSIDE the left state panel (x≈34, y≈500) where the oversized head
                // covered the panel title and the HP/MP bars crossed the face
                // (pixel-verified in 9 of 41 audit scenes; worst on AVATAR where the hat
                // covered the whole panel). PvP panels are text-only and clean - PvE now
                // matches. The dead PvP-P2 portrait sub-block (unreachable behind the
                // != PVP guard) is removed with it.
                _ = assetsPath

                // 6. Small full-body sprites on battlefield
                // 💡 FIX 2026-08-08: Three-way split:
                //   - PvP-summon: sprites drawn in dedicated path above (skip here)
                //   - PvP-1v1: drawPvPFighter (shared function)
                //   - PvE: player formation on battlefield
                if req.CombatType == "PVP" && !(req.CombatType == "PVP" && len(req.Players) >= 2 && req.Players[0].Mode == "summon" && req.Players[0].Species != "" && req.Players[1].Mode == "summon" && req.Players[1].Species != "") {
                        // 💡 FIX 2026-08-08: Unified PvP positioning with PvE.
                        // BEFORE: PvP used X=300/690 with sprite width=160 - player 1 at X=300
                        // overlapped the left UI panel (X=-22 to 431). PvP summon sprites were
                        // 160px (different from PvE's 103px). These separate constants caused
                        // the "fixed in PvE but not PvP" pattern.
                        //
                        // AFTER: PvP now uses the SAME constants as PvE:
                        //   - Player 1: X=500 (same as PvE playerCenterX, outside left panel)
                        //   - Player 2: X=720 (outside right panel, which is skipped in PvP)
                        //   - Sprite width: 122px humans, 103px summons (85% per Spec 1B)
                        //   - Feet Y: MAIN_FEET_Y=505 (grounded)
                        //
                        // Options_menu.png (right UI panel) is now PvP-only-skipped below
                        // so player 2 can use the right half of the canvas without overlap.
                        drawPvPFighter := func(player Player, feetX, feetY int, flip bool, isAtk bool, isHit bool, fighterIdx int) {
                                var path string
                                if player.Mode == "summon" && player.Species != "" {
                                        path = GetSummonSpritePath(player.Species, assetsPath)
                                } else {
                                        path = GetCharacterSpritePath(player.Class, player.SpriteIndex, assetsPath)
                                }
                                sprite, err := utils.LoadImage(path)
                                if err != nil {
                                        return
                                }
                                if player.CurrentHP <= 0 {
                                        sprite = utils.TintImage(sprite, color.RGBA{80, 0, 80, 180})
                                }
                                // Crop FIRST, then resize by fixed HEIGHT.
                                // Humans → 150px, summon-mode players → 130px.
                                sprite = cropToVisibleBounds(sprite)
                                var targetH int
                                if player.Mode == "summon" && player.Species != "" {
                                        targetH = pvpSummonSpriteH // 130
                                } else {
                                        targetH = pvpHumanSpriteH // 150
                                }
                                sprite = imaging.Resize(sprite, 0, targetH, imaging.NearestNeighbor)
                                if flip {
                                        sprite = imaging.FlipH(sprite)
                                }

                                // Convert feet to draw position
                                sW := sprite.Bounds().Dx()
                                sH := sprite.Bounds().Dy()
                                drawX := feetX - sW/2
                                drawY := feetY - sH

                                // Shadow at feet - wide flat ellipse (looks like ground shadow, doesn't overlap panel)
                                // 💡 VFX LAYERS: shadow follows its sprite onto the overlay
                                utils.DrawShadowEllipse(shadowCtx("player", fighterIdx), float64(feetX), float64(feetY)-2, float64(sW)*0.6, 12, 0.85)

                                if isAtk {
                                        // PvP fighter names are in the mirrored HUD panels,
                                        // not overhead pills. Tell the crystal pass not to
                                        // reserve an extra nameplate-height gap above them.
                                        queueTurnCrystal(float64(feetX), float64(drawY), float64(sH), false)
                                }

                                // 🔴 HIT FLASH: this duelist just took damage
                                if isHit {
                                        sprite = makeRedFlash(sprite, hitFlashStrength)
                                        drawHitGlow(dc, float64(feetX), float64(drawY)+float64(sH)*0.5, float64(sH)*0.62)
                                }

                                // 💡 VFX LAYERS: combatant draws divert to the overlay (+anchor)
                                drawCombatant(sprite, drawX, drawY, "player", fighterIdx, float64(feetX), float64(feetY), float64(sW), float64(sH))

                                hpPercent := 0.0
                                if player.MaxHP > 0 {
                                        hpPercent = math.Max(0, math.Min(1, float64(player.CurrentHP)/float64(player.MaxHP)))
                                }
                                // overhead bar — skipped in none-clean mode (Node HUD v4 card)
                                if !cleanUnits {
                                        hpBarImg, err := utils.LoadImage(uiPath("hp5.png"))
                                        if err == nil && hpPercent > 0 {
                                                // 💡 FIX 2026-09-11: fixed 100px track + border so the bar
                                                // no longer collapses to a floating hairline at low HP.
                                                drawOverheadHPBar(dc, float64(drawX+10), float64(drawY-15), 100, 10, hpPercent, hpBarImg)
                                        }
                                }
                        }

                        // 💡 FIX 2026-08-08: PvP-1v1 positions match PvP-summon (symmetric, away from center).
                        // Player 1 (left): X=220 - same as PvP-summon left position.
                        //   Was X=500 (almost at canvas center 512, looked like "in the middle").
                        // Player 2 (right): X=800 - same as PvP-summon right position.
                        // Feet Y: 450 - raised from 465 to clear shadow from panel.
                        //   Shadow extends 16px below feet (radius_y=18, center at feetY-2).
                        //   At Y=465, shadow bottom=481, overlapped panel top (469) by 12px.
                        //   At Y=445, shadow bottom=461, 8px clear of panel top. ✅
                        // 💀 GROUND MAP (2026-09-20): per-background PvP feet line +
                        // X clamped into the standable player/enemy zone.
                        pvp1v1FeetY := int(groundPvpFeetY(bgName))
                        var p1Flip bool
                        if p.Mode == "summon" && p.Species != "" {
                                p1SpriteFile := filepath.Base(GetSummonSpritePath(p.Species, assetsPath))
                                p1Flip = flipForSide(p1SpriteFile, true)
                        } else {
                                p1SpriteFile := GetCharacterSpriteFile(p.Class, p.SpriteIndex, assetsPath)
                                p1Flip = flipForSide(filepath.Base(p1SpriteFile), true)
                        }
                        drawPvPFighter(p, int(groundClampX(bgName, "player", 220)), pvp1v1FeetY, p1Flip, isAttacker("player", 0), isHitTarget("player", 0), 0)
                        if len(req.Players) > 1 {
                                var p2Flip bool
                                if req.Players[1].Mode == "summon" && req.Players[1].Species != "" {
                                        p2SpriteFile := filepath.Base(GetSummonSpritePath(req.Players[1].Species, assetsPath))
                                        p2Flip = flipForSide(p2SpriteFile, false)
                                } else {
                                        p2SpriteFile := GetCharacterSpriteFile(req.Players[1].Class, req.Players[1].SpriteIndex, assetsPath)
                                        p2Flip = flipForSide(filepath.Base(p2SpriteFile), false)
                                }
                                drawPvPFighter(req.Players[1], int(groundClampX(bgName, "enemy", 800)), pvp1v1FeetY, p2Flip, isAttacker("player", 1), isHitTarget("player", 1), 1)
                        }
                } else if !(req.CombatType == "PVP" && len(req.Players) >= 2 && req.Players[0].Mode == "summon" && req.Players[0].Species != "" && req.Players[1].Mode == "summon" && req.Players[1].Species != "") {
                        // PVE: draw ALL players in formation on the battlefield.
                        // Uses playerQueue + Y-sort (same pattern as enemies) so
                        // front-row players draw ON TOP of back-row players.
                        type PlayerRenderItem struct {
                                img       image.Image
                                x, y      float64
                                feetX     float64
                                feetY     float64
                                spriteW   float64
                                origIndex int
                                name      string
                                maxHP     int
                                curHP     int
                                coreSprite image.Image
                                coreGlow   []int
                        }
                        var playerQueue []PlayerRenderItem

                        // 💀 FORMATION (2026-09-20): collect ALL player sprites first so
                        // the ground-map formation can pack them by REAL width into this
                        // background's standable player zone (rows wrap when full).
                        type playerSpriteItem struct {
                                img       image.Image
                                w, h      int
                                origIndex int
                                name      string
                                maxHP     int
                                curHP     int
                        }
                        var pItems []playerSpriteItem
                        var pWidths []float64
                        for pi, cp := range req.Players {
                                if cp.CurrentHP <= 0 && pi > 0 {
                                        continue
                                }
                                var cpPath string
                                if cp.Mode == "summon" && cp.Species != "" {
                                        cpPath = GetSummonSpritePath(cp.Species, assetsPath)
                                } else {
                                        cpPath = GetCharacterSpritePath(cp.Class, cp.SpriteIndex, assetsPath)
                                }
                                cpSprite, err := utils.LoadImage(cpPath)
                                if err != nil {
                                        continue
                                }
                                if cp.CurrentHP <= 0 {
                                        cpSprite = utils.TintImage(cpSprite, color.RGBA{80, 0, 80, 180})
                                }
                                // crop-first-then-resize-by-height
                                cpSprite = cropToVisibleBounds(cpSprite)
                                cpSprite = imaging.Resize(cpSprite, 0, pvePlayerSpriteH, imaging.NearestNeighbor)

                                // facing: left side faces RIGHT
                                var cpSpriteFile string
                                if cp.Mode == "summon" && cp.Species != "" {
                                        cpSpriteFile = filepath.Base(GetSummonSpritePath(cp.Species, assetsPath))
                                } else {
                                        cpSpriteFile = GetCharacterSpriteFile(cp.Class, cp.SpriteIndex, assetsPath)
                                }
                                if flipForSide(cpSpriteFile, true) {
                                        cpSprite = imaging.FlipH(cpSprite)
                                }

                                cpName := cp.Name
                                if cpName == "" {
                                        cpName = cp.Species
                                }
                                w, h := cpSprite.Bounds().Dx(), cpSprite.Bounds().Dy()
                                pItems = append(pItems, playerSpriteItem{img: cpSprite, w: w, h: h, origIndex: pi, name: cpName, maxHP: cp.MaxHP, curHP: cp.CurrentHP})
                                pWidths = append(pWidths, float64(w))
                        }

                // 💀 GROUND MAP formation plan (width-aware, per-background).
                // HUD V2: the party shifts right so sprites clear the left rail.
                playerSlots := groundPlanFormationShifted(bgName, "player", pWidths, hudShift)
                        for idx, it := range pItems {
                                var cpFeetX, cpFeetY float64
                                if playerSlots != nil && idx < len(playerSlots) {
                                        cpFeetX, cpFeetY = playerSlots[idx].X, playerSlots[idx].Y
                                } else {
                                        cpSlot := slotFor(PlayerSlots, idx)
                                        cpFeetX = cpSlot.X
                                        // 💡 GROUND MAP (2026-09-20): per-background player depth rows.
                                        cpFeetY = groundAdjustedY(bgName, "player", cpSlot.Y)
                                }
                                cpX := cpFeetX - float64(it.w)/2
                                cpY := cpFeetY - float64(it.h)

                                pCore := decodeCoreSprite(req.Players[it.origIndex].CoreSprite)
                                pGlow := req.Players[it.origIndex].CoreGlow
                                playerQueue = append(playerQueue, PlayerRenderItem{
                                        img: it.img, x: cpX, y: cpY,
                                        feetX: cpFeetX, feetY: cpFeetY,
                                        spriteW:   float64(it.w),
                                        origIndex: it.origIndex, name: it.name,
                                        maxHP: it.maxHP, curHP: it.curHP,
                                        coreSprite: pCore,
                                coreGlow:   pGlow,
                                })
                        }

                        // Sort by feet Y (back to front - lower Y = further back = drawn first).
                        sort.Slice(playerQueue, func(i, j int) bool {
                                return playerQueue[i].feetY < playerQueue[j].feetY
                        })

                        // Draw all players in Y-sorted order.
                        for _, pr := range playerQueue {
                                prH := float64(pr.img.Bounds().Dy())
                                // 💡 VFX LAYERS: shadow follows its sprite onto the overlay
                                utils.DrawShadow(shadowCtx("player", pr.origIndex), pr.feetX, pr.feetY-2, pr.spriteW*0.6, 0.85)
                                if isAttacker("player", pr.origIndex) {
                                        queueTurnCrystal(pr.feetX, pr.y, float64(pr.img.Bounds().Dy()))
                                }
                                // 🔴 HIT FLASH: this hero just took damage
                                playerImg := pr.img
                                if isHitTarget("player", pr.origIndex) {
                                        playerImg = makeRedFlash(playerImg, hitFlashStrength)
                                        drawHitGlow(dc, pr.feetX, float64(pr.y)+float64(pr.img.Bounds().Dy())*0.5, float64(pr.img.Bounds().Dy())*0.62)
                                }
                                // 💡 VFX LAYERS: combatant draws divert to the overlay (+anchor)
                                drawCombatant(playerImg, int(pr.x), int(pr.y), "player", pr.origIndex, pr.feetX, pr.feetY, pr.spriteW, prH)
                                // 🔮 ARCANECORE PARITY: hover the player's Core beside them
                                // (skipped in VFX-layers mode - the Node compositor owns that path)
                                if pr.coreSprite != nil && req.Vfx != "layers" {
                                        // alternate the hover side per formation slot so adjacent
                                        // party members' Cores never stack on the same spot
                                        coreSide := -1
                                        if pr.origIndex%2 == 1 {
                                                coreSide = 1
                                        }
                                        drawCoreBeside(dc, pr.coreSprite, pr.feetX, pr.feetY, pr.spriteW, prH, coreSide, CANVAS_W, pr.coreGlow)
                                }

                                // HP bar + nameplate pill — skipped in none-clean mode (Node HUD v4 card)
                                if !cleanUnits {
                                        hpBarTopY := pr.y - 12
                                        if pr.maxHP > 0 && pr.curHP > 0 {
                                                hpBarImg, err := utils.LoadImage(uiPath("hp5.png"))
                                                if err == nil {
                                                        hpPerc := float64(pr.curHP) / float64(pr.maxHP)
                                                        bx := pr.feetX - 40
                                                        by := pr.y - 12
                                                        hpBarTopY = by
                                                        // 💡 FIX 2026-09-11: fixed 80px track + border.
                                                        drawOverheadHPBar(dc, bx, by, 80, 10, hpPerc, hpBarImg)
                                                }
                                        }
                                        pillQueue = append(pillQueue, pillItem{cx: pr.feetX, bottomY: hpBarTopY - 2, name: pr.name})
                                }
                        }

                        // Main player (player[0]) name inside the left UI panel top strip.
                        if len(req.Players) > 0 && !hudSkipLegacyPanels(req) {
                                p0 := req.Players[0]
                                p0Name := p0.Name
                                if p0Name == "" {
                                        p0Name = p0.Species
                                }
                                if p0Name != "" {
                                        p0BoldFont := filepath.Join(assetsPath, "rpgasset", "ui", "Inter-Bold.ttf")
                                        const p0PanelCenterX = 204.5
                                        const p0LabelY = 519.0
                                        const p0PanelInnerW = 453.0 - 40.0
                                        const p0MaxTextW = p0PanelInnerW - 20.0
                                        for fontSize := 28; fontSize >= 14; fontSize -= 2 {
                                                face, ferr := utils.LoadFont(p0BoldFont, float64(fontSize))
                                                if ferr != nil {
                                                        continue
                                                }
                                                dc.SetFontFace(face)
                                                textW, _ := dc.MeasureString(p0Name)
                                                if textW <= p0MaxTextW || fontSize == 14 {
                                                        dc.SetColor(color.RGBA{0, 0, 0, 200})
                                                        dc.DrawStringAnchored(p0Name, p0PanelCenterX+2, p0LabelY+2, 0.5, 0.5)
                                                        dc.SetColor(color.RGBA{255, 255, 255, 255})
                                                        dc.DrawStringAnchored(p0Name, p0PanelCenterX, p0LabelY, 0.5, 0.5)
                                                        break
                                                }
                                        }
                                }
                        }
                }
        }

        // 💡 FIX 2026-09-11: single collision-resolved nameplate pass.
        // All pills (enemies, summons, players, duelists) were queued while their
        // sprites drew. Now: sort top-of-screen first, then push any pill DOWN
        // until its rect no longer intersects an already-placed pill, then draw.
        // Result: no pill is ever covered by a sprite (they all draw last) and no
        // two pills overlap (E5/E8/E11 label soup fixed). Shifting goes DOWN from
        // the bar (into empty sky above the formation) which reads naturally.
        {
                const passGap = 2.0
                type placedRect struct{ x0, y0, x1, y1 float64 }
                var placed []placedRect
                // top-most pills first (smallest bottomY)
                sort.SliceStable(pillQueue, func(i, j int) bool { return pillQueue[i].bottomY < pillQueue[j].bottomY })
                for _, pq := range pillQueue {
                        if pq.name == "" {
                                continue
                        }
                        // measure with the same font logic drawNameplatePill uses
                        w := pillWidthFor(dc, pq.name, assetsPath)
                        by := pq.bottomY
                        px0 := pq.cx - w/2
                        px1 := pq.cx + w/2
                        for tries := 0; tries < 40; tries++ {
                                collision := false
                                for _, r := range placed {
                                        if px0 < r.x1 && px1 > r.x0 && by > r.y0 && by-pillH < r.y1 {
                                                collision = true
                                                break
                                        }
                                }
                                if !collision {
                                        break
                                }
                                by += pillH + passGap // push down (toward the viewer, empty field)
                                if by > 452 {         // never slide into the UI panel zone
                                        break
                                }
                        }
                        placed = append(placed, placedRect{px0, by - pillH, px1, by})
                        drawNameplatePill(dc, pq.name, pq.cx, by, assetsPath)
                }
        }

        // 💡 2026-09-11: Floating turn-crystal pass - painted LAST so the crystal
        // hovers over HP bars and nameplates, never underneath them. Anchored
        // above the head with clearance for the name pill (pillH) that sits on
        // the HP bar. Replaces the removed ground-ellipse indicator.
        if crystalLoadErr == nil && len(crystalQueue) > 0 {
                for _, cq := range crystalQueue {
                        ch := cq.spriteH * 0.30
                        if ch < 24 {
                                ch = 24
                        }
                        if ch > 90 {
                                ch = 90
                        }
                        cw := ch * float64(crystalSrc.Bounds().Dx()) / float64(crystalSrc.Bounds().Dy())
                        if cw < 12 {
                                cw = 12
                        }
                        img := imaging.Resize(crystalSrc, int(cw), int(ch), imaging.NearestNeighbor)
                        bottom := cq.headTopY - pillH - 22
                        // 2026-10-24 (owner: crystal "broken position-wise"): tall sprites
                        // (bosses) pushed the crystal above the canvas edge and edge-standing
                        // heroes clipped it sideways. Keep the whole crystal + halo on-canvas.
                        if bottom-ch < 8 {
                                bottom = ch + 8
                        }
                        cx := cq.cx
                        if half := cw * 1.1; cx < half {
                                cx = half
                        } else if cx > float64(CANVAS_W)-half {
                                cx = float64(CANVAS_W) - half
                        }
                        cy := bottom - ch/2
                        // Soft glow halo (outer faint, inner brighter)
                        // 💡 color.NRGBA (straight alpha) - color.RGBA with channel > alpha
                        // is an INVALID premultiplied color and overflows the src-over
                        // composite into garbage saturated rings (the old "green circle"
                        // bug was the same overflow on the golden ellipse).
                        dc.SetColor(color.NRGBA{R: 160, G: 210, B: 255, A: 40})
                        dc.DrawCircle(cx, cy, cw*1.05)
                        dc.Fill()
                        dc.SetColor(color.NRGBA{R: 110, G: 170, B: 255, A: 70})
                        dc.DrawCircle(cx, cy, cw*0.72)
                        dc.Fill()
                        dc.DrawImage(img, int(cx-cw/2), int(bottom-ch))
                }
        }

        // 💡 HUD 2026-10-26: new battle HUD (v2 left rail / v3 corner plate),
        // painted LAST so it sits above sprites, name pills and the turn
        // crystal. Legacy cards (Hud="") and clean video bases ("none") skip it.
        if req.Hud == "v2" || req.Hud == "v3" {
                if hudPaint := buildHudFace(assetsPath); hudPaint != nil {
                        if req.Hud == "v2" {
                                drawBattleHUDV2(dc, req, assetsPath, hudPaint, isAttacker("player", 0), isAttacker("player", 1))
                        } else {
                                drawBattleHUDV3(dc, req, assetsPath, hudPaint, isAttacker("player", 0), isAttacker("player", 1))
                        }
                }
        }

        // 7. Banner Text (Overlaid ON the banner) - FIXED
        if req.Hud != "none" && req.Hud != "none-v2" && (req.Rank != "" || len(req.Players) > 0 || req.Floor > 0) {
                var text string

                // 💡 Abyss floor: show "FLOOR N" when Floor > 0
                if req.Floor > 0 {
                        text = fmt.Sprintf("FLOOR %d", req.Floor)
                } else if req.CombatType == "PVP" {
                        text = "PVP MATCH"
                } else {
                        text = req.Rank
                        if text == "" && len(req.Players) > 0 {
                                text = req.Players[0].AdventurerRank
                        }
                        if text == "" {
                                text = "F"
                        }
                        text = text + " RANK"
                }

                fontPath := filepath.Join(assetsPath, "rpgasset", "ui", "Inter-Bold.ttf")
                face, err := utils.LoadFont(fontPath, 40) // 40pt (smaller as requested)
                if err == nil {
                        dc.SetFontFace(face)
                        dc.SetColor(color.RGBA{0, 0, 0, 255}) // Black

                        // Center text in banner at normX(-582), normY(-410)
                        bx, by := float64(normX(-582)), float64(normY(-410))
                        bw, bh := 800.0, 160.0

                        // Draw centered in the new 800x160 banner, shifted up 30px
                        dc.DrawStringAnchored(text, bx+bw/2, by+bh/2-30, 0.5, 0.5)
                }
        }

        // 💡 VFX LAYERS (2026-10-26): layered response for the ultimate-video
        // compositor - scene without combatants (jpeg), transparent combatants
        // overlay (png), isolated focus combatant (png, optional) and exact
        // per-combatant feet anchors. See the CombatRequest.Vfx docs in types.go.
        if vfxLayers {
                bgBuf, _, err := utils.EncodeImageToBufferFormat(dc.Image(), "jpeg", 88)
                if err != nil {
                        c.JSON(500, gin.H{"error": "layers: failed to encode background"})
                        return
                }
                encPNG := func(src *gg.Context) (string, error) {
                        if src == nil {
                                return "", nil
                        }
                        var b bytes.Buffer
                        if err := png.Encode(&b, src.Image()); err != nil {
                                return "", err
                        }
                        return base64.StdEncoding.EncodeToString(b.Bytes()), nil
                }
                sprB64, err := encPNG(sdc)
                if err != nil {
                        c.JSON(500, gin.H{"error": "layers: failed to encode sprites"})
                        return
                }
                focB64, err := encPNG(fdc)
                if err != nil {
                        c.JSON(500, gin.H{"error": "layers: failed to encode focus"})
                        return
                }
                if vfxAnchors == nil {
                        vfxAnchors = []vfxAnchor{}
                }
                // per-combatant cutouts, aligned 1:1 with the anchors they were
                // drawn from. Cropped to the sprite box (+10px pad) so each PNG
                // stays small; x/y is the crop origin in canvas space so Node
                // can place the cutout back EXACTLY over its fighter.
                type vfxCut struct {
                        Side  string  `json:"side"`
                        Index int     `json:"index"`
                        X     float64 `json:"x"`
                        Y     float64 `json:"y"`
                        W     float64 `json:"w"`
                        H     float64 `json:"h"`
                        PNG   string  `json:"png"`
                }
                vfxCuts := make([]vfxCut, 0, len(vfxAnchors))
                for _, a := range vfxAnchors {
                        cc := cutMap[fmt.Sprintf("%s|%d", a.Side, a.Index)]
                        if cc == nil {
                                continue
                        }
                        pad := 10.0
                        aw, ah := math.Max(a.W, 24), math.Max(a.H, 24)
                        x0 := int(math.Max(0, a.X-aw/2-pad))
                        y0 := int(math.Max(0, a.FeetY-ah-pad))
                        x1 := int(math.Min(float64(CANVAS_W), a.X+aw/2+pad))
                        y1 := int(math.Min(float64(CANVAS_H), a.FeetY+pad))
                        if x1-x0 < 4 || y1-y0 < 4 {
                                continue
                        }
                        sub, ok := cc.Image().(interface {
                                SubImage(r image.Rectangle) image.Image
                        })
                        var cutImg image.Image
                        if ok {
                                cutImg = sub.SubImage(image.Rect(x0, y0, x1, y1))
                        } else {
                                cutImg = cc.Image()
                                x0, y0 = 0, 0
                                x1, y1 = CANVAS_W, CANVAS_H
                        }
                        var cb bytes.Buffer
                        if err := png.Encode(&cb, cutImg); err != nil {
                                continue
                        }
                        vfxCuts = append(vfxCuts, vfxCut{
                                Side: a.Side, Index: a.Index,
                                X: float64(x0), Y: float64(y0),
                                W: float64(x1 - x0), H: float64(y1 - y0),
                                PNG: base64.StdEncoding.EncodeToString(cb.Bytes()),
                        })
                }
                c.JSON(200, gin.H{
                        "w":       CANVAS_W,
                        "h":       CANVAS_H,
                        "image":   base64.StdEncoding.EncodeToString(bgBuf),
                        "sprites": sprB64,
                        "focus":   focB64,
                        "anchors": vfxAnchors,
                        "cuts":    vfxCuts,
                })
                return
        }

        // Encode
        buf, ctype, err := utils.EncodeImageToBufferFormat(dc.Image(), c.Query("fmt"), 90)
        if err != nil {
                c.JSON(500, gin.H{"error": "Failed to encode image"})
                return
        }

        c.Data(200, ctype, buf)
}

func GenerateEndScreen(c *gin.Context) {
        // 2026-09-14 REDESIGN (owner: "update the victory and defeat image
        // cards with the style"): the old gradient + rewards-panel renderer
        // is retired. The handler now delegates to WriteEndCard (portrait.go),
        // which paints the lamoot wood+gold+parchment portrait family on
        // bg_VICTORY/bg_DEFEAT. Payload keeps its legacy fields
        // (text/victory/gold/xp/items) and gains optional player/enemy
        // sprite, rank, floor, background and caption fields.
        var req EndCardPayload
        if err := c.ShouldBindJSON(&req); err != nil {
                c.JSON(400, gin.H{"error": err.Error()})
                return
        }
        WriteEndCard(c, req)
}

func normX(x int) int { return x + OFF_X }
func normY(y int) int { return y + OFF_Y }

// drawOverheadHPBar draws a fixed-width overhead HP bar: dark track + 1px
// border + hp5 texture fill clipped to the current HP percentage.
// 💡 NEW 2026-09-11 (visual audit): replaces the raw hp5 sliver that shrank
// to 1px and floated with no track at low HP.
func drawOverheadHPBar(dc *gg.Context, x, y, w, h float64, pct float64, fillImg image.Image) {
        // 💡 ROUND-4 FIX (owner: "HP bar texture too low"): the hp5.png texture is
        // a PANEL segment sprite - only ~26% of its pixels are opaque, so the
        // overhead bar read as an empty dark sliver even at FULL HP. The fill is
        // now DRAWN directly: continuous red->orange gradient at full opacity
        // plus a 1px gloss line. Always readable at any HP value.
        if pct > 1 {
                pct = 1
        }
        if pct < 0 {
                pct = 0
        }
        dc.SetRGBA(0.04, 0.04, 0.06, 0.92)
        dc.DrawRoundedRectangle(x, y, w, h, 3)
        dc.Fill()
        if pct > 0 {
                innerX := x + 1
                innerY := y + 1
                innerW := w - 2
                innerH := h - 2
                fillW := innerW * pct
                if fillW < 1.5 {
                        fillW = 1.5
                }
                steps := int(fillW)
                if steps < 1 {
                        steps = 1
                }
                for i := 0; i < steps; i++ {
                        t := float64(i) / float64(steps)
                        r := 0.86 + 0.14*t
                        g := 0.12 + 0.55*t
                        b := 0.10 + 0.05*t
                        dc.SetRGBA(r, g, b, 1)
                        dc.DrawRectangle(innerX+float64(i), innerY, 1.25, innerH)
                        dc.Fill()
                }
                dc.SetRGBA(1, 1, 1, 0.35)
                dc.DrawRectangle(innerX, innerY, fillW, 1.5)
                dc.Fill()
        }
        dc.SetRGBA(0, 0, 0, 0.9)
        dc.SetLineWidth(1)
        dc.DrawRoundedRectangle(x+0.5, y+0.5, w-1, h-1, 3)
        dc.Stroke()
}

func drawBar(dc *gg.Context, uiPath func(string) string, x, y int, current, max float64, typePrefix string, w, h int) {
        if max <= 0 {
                max = 1
        }
        percent := current / max
        spriteNum := int(math.Min(5, math.Max(1, math.Round(percent*4)+1)))

        filename := fmt.Sprintf("%s%d.png", typePrefix, spriteNum)
        img, err := utils.LoadImage(uiPath(filename))
        if err == nil {
                img = imaging.Resize(img, w, h, imaging.NearestNeighbor)
                dc.DrawImage(img, x, y)
        }
}

// drawBarFlipped draws the HP/EN bar with the image flipped horizontally.
// Used for the right (mirrored) panel so the bar fills right-to-left in canvas
// coordinates = left-to-right in panel-local coordinates.
func drawBarFlipped(dc *gg.Context, uiPath func(string) string, x, y int, current, max float64, typePrefix string, w, h int) {
        if max <= 0 {
                max = 1
        }
        percent := current / max
        spriteNum := int(math.Min(5, math.Max(1, math.Round(percent*4)+1)))

        filename := fmt.Sprintf("%s%d.png", typePrefix, spriteNum)
        img, err := utils.LoadImage(uiPath(filename))
        if err == nil {
                img = imaging.Resize(img, w, h, imaging.NearestNeighbor)
                img = imaging.FlipH(img)
                dc.DrawImage(img, x, y)
        }
}

// drawNameplatePill draws a small translucent name pill above a battlefield
// entity's HP bar. Sits in a consistent slot relative to each entity's own HP
// bar, so it never competes with the sprite for space and never reaches the
// entity above it in the depth stack.
// pillWidthFor mirrors drawNameplatePill's font sizing to return the pill width
// the collision pass will need, without drawing anything.
func pillWidthFor(dc *gg.Context, name string, assetsPath string) float64 {
        if name == "" {
                return 0
        }
        boldFontPath := filepath.Join(assetsPath, "rpgasset", "ui", "Inter-Bold.ttf")
        const pillMaxW = 90.0
        const pillMinW = 50.0
        const padX = 6.0
        for fontSize := 12; fontSize >= 9; fontSize -= 1 {
                face, err := utils.LoadFont(boldFontPath, float64(fontSize))
                if err != nil {
                        continue
                }
                dc.SetFontFace(face)
                w, _ := dc.MeasureString(name)
                if w <= pillMaxW-2*padX || fontSize == 9 {
                        pillW := w + 2*padX
                        if pillW < pillMinW {
                                pillW = pillMinW
                        }
                        return pillW
                }
        }
        return pillMinW
}

func drawNameplatePill(dc *gg.Context, name string, centerX, bottomY float64, assetsPath string) {
        if name == "" {
                return
        }
        boldFontPath := filepath.Join(assetsPath, "rpgasset", "ui", "Inter-Bold.ttf")
        const pillH = 16.0
        const pillMaxW = 90.0
        const pillMinW = 50.0
        const padX = 6.0

        var chosenSize float64
        var textW float64
        for fontSize := 12; fontSize >= 9; fontSize -= 1 {
                face, err := utils.LoadFont(boldFontPath, float64(fontSize))
                if err != nil {
                        continue
                }
                dc.SetFontFace(face)
                w, _ := dc.MeasureString(name)
                if w <= pillMaxW-2*padX || fontSize == 9 {
                        chosenSize = float64(fontSize)
                        textW = w
                        break
                }
        }
        if chosenSize == 0 {
                return
        }

        pillW := textW + 2*padX
        if pillW < pillMinW {
                pillW = pillMinW
        }
        pillX := centerX - pillW/2
        pillY := bottomY - pillH

        // Pill background (translucent dark)
        dc.SetColor(color.RGBA{0, 0, 0, 165})
        dc.DrawRoundedRectangle(pillX, pillY, pillW, pillH, 3)
        dc.Fill()
        // Pill border (thin white)
        dc.SetColor(color.RGBA{255, 255, 255, 180})
        dc.SetLineWidth(1)
        dc.DrawRoundedRectangle(pillX, pillY, pillW, pillH, 3)
        dc.Stroke()

        // Name text (white, centered in pill)
        if face, err := utils.LoadFont(boldFontPath, chosenSize); err == nil {
                dc.SetFontFace(face)
                dc.SetColor(color.RGBA{255, 255, 255, 255})
                dc.DrawStringAnchored(name, centerX, pillY+pillH/2, 0.5, 0.5)
        }
}

func fileExists(path string) bool {
        _, err := os.Stat(path)
        return err == nil
}

// getRankBackground returns a deterministic background based on the dungeon rank.
// Same rank → same background every time. No randomness.
// Uses sparklinlabs backgrounds for variety + original backgrounds for higher ranks.
func getRankBackground(rank string, assetsPath string) string {
        envPath := filepath.Join(assetsPath, "rpgasset", "environment")
        var filename string
        switch strings.ToUpper(rank) {
        case "F":
                filename = "spark_1.png" // Grassland
        case "E":
                filename = "spark_2.png" // Forest
        case "D":
                filename = "spark_3.png" // Cave
        case "C":
                filename = "spark_4.png" // Desert
        case "B":
                filename = "spark_5.png" // Snow
        case "A":
                filename = "spark_6.png" // Volcano
        case "S", "SS":
                filename = "spark_7.png" // Dark castle
        case "SSS":
                filename = "spark_8.png" // Abyss
        case "GOD":
                filename = "spark_10.png" // Divine realm
        case "PVP":
                filename = "spark_15.png" // Arena
        case "ABYSS":
                filename = "spark_1-night.png" // Night version for Abyss
        case "TRIAL":
                filename = "spark_3-night.png" // Night cave for trials
        default:
                filename = "spark_1.png"
        }
        path := filepath.Join(envPath, filename)
        if fileExists(path) {
                return path
        }
        // Fallback: try original backgrounds
        fallbacks := []string{"forest.png", "env1.png", "background1.png"}
        for _, fb := range fallbacks {
                fbPath := filepath.Join(envPath, fb)
                if fileExists(fbPath) {
                        return fbPath
                }
        }
        // Last resort: first available file
        entries, err := os.ReadDir(envPath)
        if err != nil {
                return ""
        }
        for _, entry := range entries {
                if !entry.IsDir() {
                        ext := filepath.Ext(entry.Name())
                        if ext == ".png" || ext == ".jpg" || ext == ".jpeg" {
                                return filepath.Join(envPath, entry.Name())
                        }
                }
        }
        return ""
}

func getRandomEnvironment(assetsPath string) string {
        // OWNER BRIEF 2026-10-09 (encounter background consistency / mid-battle
        // background changes): the fallback used to return a RANDOM environment
        // on EVERY call, so any render whose requested background asset was
        // missing or empty saw a different room on the start card, each turn
        // card and the end card. The fallback is now DETERMINISTIC: the same
        // new-style lava cavern every time, stable within and across encounters.
        return filepath.Join(assetsPath, "rpgasset", "environment", "env1.png")
}
