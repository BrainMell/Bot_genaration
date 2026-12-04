package combat

// Player represents a player in the combat scene
type Player struct {
        Name           string `json:"name"`
        Class          string `json:"class"` // e.g. "FIGHTER"
        Level          int    `json:"level"`
        HP             int    `json:"hp"`        // Current HP
        MaxHP          int    `json:"maxHp"`
        CurrentHP      int    `json:"currentHP"` // Redundant but often sent
        Energy         int    `json:"energy"`
        MaxEnergy      int    `json:"maxEnergy"`
        AdventurerRank string `json:"adventurerRank"`
        SpriteIndex    int    `json:"spriteIndex"`
        Mode           string `json:"mode,omitempty"`    // 💡 NEW: "summon" when player is a summon
        Species        string `json:"species,omitempty"` // 💡 NEW: summon species (e.g. "wolf", "bat")
	// 🔮 ARCANECORE PARITY (2026-12-04): pre-rendered Core sprite (base64 PNG, transparent).
	// Empty = unchanged behavior. Composited beside the fighter by drawCoreBeside.
	CoreSprite     string `json:"coreSprite,omitempty"`
	CoreGlow       []int   `json:"coreGlow,omitempty"`
}

// Enemy represents an enemy in the combat scene
type Enemy struct {
        Name        string `json:"name"`
        CurrentHP   int    `json:"currentHP"`
        MaxHP       int    `json:"maxHp"`
        IsBoss      bool   `json:"isBoss"`
        JustDied    bool   `json:"justDied"`
        SpriteIndex int    `json:"spriteIndex"`
        // 💡 FIX 2026-09-11 (facing audit): per-enemy level. The Node client has
        // always sent `level`, but this struct dropped it, so the sprite fallback
        // buckets selected mobs by the PARTY's average level - a level-12 party
        // fighting level-40 ice wolves got water-tier sprites for every mob
        // (enemy sprite ↔ name mismatch). Renderers now use enemy.Level for the
        // element/tier bucket, falling back to party avg for legacy payloads.
        Level int `json:"level,omitempty"`
        // 💡 FIX 2026-09-17: wild summons sent as enemies (abyss floors) carry
        // mode="summon" + species so the renderer draws their REAL summon
        // species sprite instead of a random monster from the level buckets.
        Mode    string `json:"mode,omitempty"`
        Species string `json:"species,omitempty"`
}

// Summon represents a summoned ally in the combat scene.
// 💡 Summoner System (Phase 7): summons are rendered between enemies
// and the UI overlay, positioned on the player's side of the battlefield.
// Species maps to a sprite via SummonSprites in sprites.go.
type Summon struct {
        Name         string `json:"name"`
        Species      string `json:"species"`      // e.g. "skeleton", "flame_elemental"
        CurrentHP    int    `json:"currentHP"`
        MaxHP        int    `json:"maxHp"`
        JustDied     bool   `json:"justDied"`
        OwnerIndex   int    `json:"ownerIndex"`   // which player summoned it (for positioning)
        IsStationary bool   `json:"isStationary"` // turrets don't move
}

// Action describes a single combat action to animate.
// Sent in CombatRequest.Action so the renderer can produce a multi-frame
// animation showing the attacker winding up, the VFX playing, the target
// reacting (shake + red flash), and HP bars draining.
type Action struct {
        AttackerSide  string `json:"attackerSide"`  // "player" | "enemy" | "summon"
        AttackerIndex int    `json:"attackerIndex"` // index into the respective array
        TargetSide    string `json:"targetSide"`    // "player" | "enemy" | "summon"
        TargetIndex   int    `json:"targetIndex"`
        SkillName     string `json:"skillName"`     // e.g. "Fireball", "Heavy Strike"
        Element       string `json:"element"`       // "fire" | "ice" | "lightning" | "dark" | "holy" | "physical" | "none"
        Vfx           string `json:"vfx"`           // explicit VFX folder name override (optional)
        Damage        int    `json:"damage"`        // damage dealt (0 if healing/buff)
        IsCrit        bool   `json:"isCrit"`
        Missed        bool   `json:"missed"`
        Heal          int    `json:"heal"`          // > 0 if healing instead of damage
}

// CombatRequest is the payload sent from Node.js.
// Action is optional - when present, the renderer can produce an animated
// MP4 instead of a static PNG. When absent, behavior is unchanged.
type CombatRequest struct {
        Players    []Player `json:"players"`
        Enemies    []Enemy  `json:"enemies"`
        Summons    []Summon `json:"summons"`
        CombatType string   `json:"combatType"`
        Rank       string   `json:"rank"`
        Background string   `json:"background"`
        Action     *Action  `json:"action,omitempty"` // optional - drives the animation
        Floor      int      `json:"floor,omitempty"`  // 💡 Abyss floor number - when >0, banner shows "FLOOR N" instead of rank
        // HUD selector (2026-10-26 redesign, owner: "attach it to the left").
        //   ""      legacy parchment player_state panels (unchanged default)
        //   "v2"    left-attached rail + mirrored right rail in PvP (formation shifts right)
        //   "v3"    compact bottom-left plate (same footprint as legacy panels)
        //   "none"  clean battlefield - base frame for the Node ultimate videos
        //   "none-clean"  "none" PLUS no overhead HP bars / nameplate pills - the Node
        //                 HUD v4 battle card owns all unit UI (owner 2026-11-06: the old
        //                 bars showed alongside the new plate; "remove it")
        Hud string `json:"hud,omitempty"`
        // 💡 VFX LAYERS (2026-10-26, owner: "the player should have the summons
        // circle under them ... for army of dead the hole the hands come out of
        // should be under but the heads themselves should be over ... weird
        // translucent rectangle where the monster was ... spell starting points
        // not on the players"): when Vfx == "layers" the handler responds with a
        // JSON payload = battle scene WITHOUT combatants + a transparent
        // combatants overlay (+ the focus combatant isolated on its own layer)
        // + exact per-combatant anchor rects. The Node ultimate-video compositor
        // then draws GROUND fx (summon circles, rifts, cracks) under the
        // fighters and AIR fx (hands, bolts, bursts) above them, with every
        // origin pinned to the real sprite feet. Absent/empty = classic single
        // image (unchanged legacy behavior).
        Vfx        string `json:"vfx,omitempty"`
        FocusSide  string `json:"focusSide,omitempty"`  // "player" | "enemy" | "summon" - combatant isolated into `focus`
        FocusIndex int    `json:"focusIndex,omitempty"` // index into the focus side's roster array
}
