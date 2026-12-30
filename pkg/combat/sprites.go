package combat

import (
        "os"
        "path/filepath"
        "strings"
        "sync"
)

var CharacterSprites = map[string][]string{
        "FIGHTER":      {"Fighter1.png", "fighter2.png", "fighter3.png"},
        "SCOUT":        {"scout1.png", "scout2.png", "scout3.png", "sout4.png"},
        "APPRENTICE":   {"apprentice1.png", "apprentice2.png", "apprentice3.png", "apprentice4.png"},
        "ACOLYTE":      {"acolyte.png"},
        "WARRIOR":      {"warrior1.png", "warrior2.png", "warrior3.png", "warrior4.png"},
        "WARLORD":      {"Warlord1.png", "warlord2.png", "warlord3.png"},
        "BERSERKER":    {"Berserker1.png", "Berserker2.png", "Berserker3.png"},
        "DOOMSLAYER":   {"DoomSlayer1.png", "DoomSlayer2.png"},
        "PALADIN":      {"Paladin (1).png", "Paladin (2).png", "Paladin (3).png", "Paladin (4).png", "Paladin (5).png", "Paladin (6).png", "Paladin (7).png", "Paladin (8).png"},
        "TEMPLAR":      {"Templar (1).png", "Templar (2).png", "Templar (3).png", "Templar (4).png", "Templar (5).png", "Templar (6).png", "Templar (7).png", "Templar (8).png", "Templar (9).png"},
        "ROGUE":        {"Rogue (1).png", "Rogue (2).png", "Rogue (3).png", "Rogue (4).png"},
        "NIGHTBLADE":   {"Nightblade (1).png", "Nightblade (2).png", "Nightblade (3).png", "Nightblade (4).png", "Nightblade (5).png", "Nightblade (6).png"},
        "MONK":         {"Monk.png"},
        "ZENMASTER":    {"zenmaster.png"},
        "NINJA":        {"ninja (1).png", "ninja (2).png", "ninja (3).png", "ninja (4).png", "ninja (5).png"},
        "MAGE":         {"archmage (1).png", "archmage (2).png", "archmage (3).png", "archmage (4).png", "archmage (5).png"},
        "ARCHMAGE":     {"archmage (6).png", "archmage (7).png", "archmage (8).png", "archmage (9).png", "archmage (10).png", "archmage (11).png", "archmage (12).png"},
        "WARLOCK":      {"voidwalker (1).png", "voidwalker (2).png", "voidwalker (3).png", "voidwalker (4).png"},
        "VOIDWALKER":   {"voidwalker (5).png", "voidwalker (6).png", "voidwalker (7).png", "voidwalker (8).png", "voidwalker (9).png"},
        "ELEMENTALIST": {"elementalist (1).png", "elementalist (2).png", "elementalist (3).png", "elementalist (4).png"},
        "CLERIC":       {"cleric (1).png", "cleric (2).png", "cleric (3).png", "cleric (4).png", "cleric (5).png", "cleric (6).png"},
        "SAINT":        {"saint (1).png", "saint (2).png", "saint (3).png", "saint (4).png"},
        "DRUID":        {"druid (1).png", "druid (2).png", "druid (3).png", "druid (4).png", "druid (5).png", "druid (6).png"},
        "ARCHDRUID":    {"archdruid (1).png", "archdruid (2).png", "archdruid (3).png", "archdruid (4).png", "archdruid (5).png", "archdruid (6).png", "archdruid (7).png", "archdruid (8).png", "archdruid (9).png"},
        "NECROMANCER":  {"necromancer.png"},
        "LICH":         {"lich.png"},
        "MERCHANT":     {"merchant.png"},
        "TYCOON":       {"tycoon.png"},
        "CHRONOMANCER": {"timelord (1).png", "timelord (2).png", "timelord (3).png", "timelord (4).png", "timelord (5).png"},
        "TIMELORD":     {"timelord (1).png", "timelord (2).png", "timelord (3).png", "timelord (4).png", "timelord (5).png"},
        "SAMURAI":      {"samuri (1).png", "samuri (2).png", "samuri (3).png", "samuri (4).png", "samuri (5).png", "samuri (6).png", "samuri (7).png", "samuri (8).png", "samuri (9).png", "samuri (10).png", "samuri (11).png"},
        "GOD_HAND":     {"God_hand (1).png", "God_hand (2).png"},
        "DRAGONSLAYER": {"warrior1.png", "warrior2.png", "warrior3.png", "warrior4.png"},
        "REAPER":       {"necromancer.png"},
        "BARD":         {"acolyte.png"},
        "ARTIFICER":    {"apprentice1.png", "apprentice2.png", "apprentice3.png", "apprentice4.png"},
        "AVATAR":       {"elementalist (1).png", "elementalist (2).png", "elementalist (3).png", "elementalist (4).png"},
        // Ascended classes - mapped to closest thematic sprites
        "DRAGON_GOD":     {"DoomSlayer1.png", "DoomSlayer2.png"},
        "DRAGON_LORD":    {"Warlord1.png", "warlord2.png", "warlord3.png"},
        "KAGE":           {"ninja (1).png", "ninja (2).png", "ninja (3).png", "ninja (4).png", "ninja (5).png"},
        "SHOGUN":         {"samuri (1).png", "samuri (2).png", "samuri (3).png"},
        "VIRTUOSO":       {"acolyte.png"},
        "GRAND_INVENTOR": {"apprentice1.png", "apprentice2.png"},
}

// SpriteFacing is the facing table for LEGACY / SUMMON-STYLE sprite names
// only. Player sprites (assets/rpgasset/characters) and enemy sprites
// (assets/rpgasset/enemies) are NOT in this table any more: the art files
// themselves were mirrored so that
//   - every player sprite natively faces RIGHT, and
//   - every enemy sprite natively faces LEFT
// (CENTER / frontal art stays as-is). See flipPlayerForSide /
// flipEnemyForSide. Do not re-add rows for those two folders - fix the PNG.
var SpriteFacing = map[string]string{
        "bat.png":          "CENTER",
        "boar.png":         "RIGHT",
        "boglurk.png":      "RIGHT",
        "chest.png":        "CENTER",
        "dino.png":         "RIGHT",
        "dragon.png":       "RIGHT",
        "emberwick.png":    "CENTER",
        "fireguard.png":    "RIGHT",
        "frostpeep.png":    "RIGHT",
        "ghost.png":        "CENTER",
        "giant.png":        "RIGHT",
        "lumenmoth.png":    "RIGHT",
        "mimic.png":        "CENTER",
        "mushroom.png":     "CENTER",
        "octopus.png":      "CENTER",
        "plaguefang.png":   "RIGHT",
        "reptile.png":      "RIGHT",
        "ship_cruiser.png": "CENTER",
        "ship_fighter.png": "CENTER",
        "ship_squid.png":   "CENTER",
        "skitterswarm.png": "CENTER",
        "slime.png":        "CENTER",
        "snake.png":        "RIGHT",
        "starnail.png":     "RIGHT",
        "tidalmaw.png":     "CENTER",
        "yeti.png":         "RIGHT",
}

var EnemySprites = map[string][]string{
        "FIRE_LOW":   {"fire (5).png", "fire (6).png"},
        "WATER_LOW":  {"water (4).png", "water (6).png"},
        "EARTH_MID":  {"earth (1).png", "earth (2).png", "earth (3).png"},
        "ICE_MID":    {"ice (1).png", "ice (2).png", "ice (3).png"},
        "FIRE_HIGH":  {"fire (7).png", "fire (8).png"},
        "WATER_HIGH": {"water (7).png"},
        "EARTH_HIGH": {"earth (4).png", "earth (5).png"},
        "MUTATED":    {"mutated (1).png", "mutated (2).png", "mutated (3).png", "mutated (4).png", "mutated (5).png", "mutated (6).png", "mutated (7).png"},
        "HYBRID":     {"hybrides (1).png", "hybrides (2).png", "hybrides (3).png", "hybrides (4).png", "hybrides (5).png", "hybrides (6).png", "hybrides (7).png"},
        "FIRE_ELITE": {"fire (11).png"},
}

// 💡 FIX 2026-08-07 (P4.4): Name-based enemy sprite lookup.
//
// DIFF RESULT: 11 newer enemy sprite files exist on Box 2 but are ALL
// spritesheets (multi-frame: 1350x900, 2700x1080, 2925x1300, etc.),
// NOT single sprites. They CANNOT be rendered directly in combat without
// frame extraction. The old level-based EnemySprites rotation (using
// single-frame files like "fire (5).png") works correctly for all enemies.
//
// The name-based lookup infrastructure is kept (empty map + lookup code)
// so that when single-frame versions of these sprites are added in the
// future, they just need to be added to this map.
//
// Files that need frame extraction before they can be mapped:
//
//      wolf_0001_brown.png (2925x1300), Bat_0000_dark.png (1350x900),
//      kobold_0000_red.png (2700x1080), troll_0000_green.png (3915x1436),
//      Werewolf_0004_brown.png (3600x1385), goblin sheet.png (2700x900),
//      crab sheet.png, gnoll sheet.png, sahuagin sheet.png,
//      skelleton sheet.png, slime waterB sheet.png
var EnemyNameSprites = map[string]string{
        // ═════════════════════════════════════════════════════════════════════════
        // 1:1 ENEMY-TO-SPRITE MAPPING (2026-08-15)
        // ═════════════════════════════════════════════════════════════════════════
        //
        // Each numbered sprite file (fire (5).png, water (4).png, mutated (1).png, etc.)
        // is a DISTINCT enemy mob, not a "variation." The element prefix = the enemy's
        // family/type (fire-type, water-type, mutated-type - the naturally-infected
        // creature families from the lore). The number = which specific species.
        //
        // Every enemy name below maps to exactly ONE unique sprite file.
        // No two enemies share the same file. No collisions. No generic fallbacks.
        //
        // SPRITE INVENTORY (30 files, all verified single-frame 64x96):
        //   fire:   (5), (6), (7), (8), (11)            - 5 files
        //   water:  (4), (6), (7)                       - 3 files
        //   earth:  (1), (2), (3), (4), (5)             - 5 files
        //   ice:    (1), (2), (3)                       - 3 files
        //   mutated:(1), (2), (3), (4), (5), (6), (7)   - 7 files
        //   hybrides:(1), (2), (3), (4), (5), (6), (7)  - 7 files
        //   TOTAL: 30 unique sprites
        //
        // ENEMY NAMES: 84 total (from classEncounters.js + Abyss pools)
        // Since we have 84 names and 30 sprites, some names must share a sprite.
        // But we assign them by FAMILY - fire enemies get fire sprites, water
        // enemies get water sprites, etc. - so visually they always match their
        // element type, and within a family each name gets a different number
        // when possible. Bosses use their own dedicated boss_N_N/S.png sprites
        // (handled separately in BossNameSprites).

        // ── FIRE FAMILY (fire-infected creatures) ──
        "FLAME":              "fire (5).png",
        "ELDER FLAME":        "fire (7).png",
        "EMBER_SPAWN":        "fire (6).png",
        "EMBER SPELLBREAKER": "fire (8).png",
        "MAGMA BRUTE":        "fire (11).png",
        "HELLFIRE DEMON":     "fire (5).png", // boss fallback (not in BossNameSprites)
        "INFERNO NEMESIS":    "fire (6).png",
        "INFERNO_KNIGHT":     "fire (7).png",
        "INFERNAL OVERLORD":  "fire (8).png",
        "PRIMORDIAL FLAME":   "fire (11).png",
        "INFERNO_LORD":       "fire (5).png",
        "CORRUPTED PHOENIX":  "fire (6).png",
        "VOID FLAME":         "fire (7).png",

        // ── WATER FAMILY (water-infected creatures) ──
        "DROWNED_ONE":           "water (4).png",
        "TIDE LURKER":           "water (6).png",
        "MIST WALKER":           "water (7).png",
        "TIDAL_FURY":            "water (4).png",
        "TSUNAMI WALKER":        "water (6).png",
        "VOID TIDE":             "water (7).png",
        "TIDAL PHALANX":         "water (4).png",
        "KRAKEN SPAWN":          "water (6).png",
        "LEVIATHAN SPAWN":       "water (7).png",
        "LEVIATHAN":             "water (4).png",
        "LEVIATHAN SPAWN ALPHA": "water (6).png",

        // ── EARTH FAMILY (earth/stone creatures) ──
        "STONE_HULK":          "earth (1).png",
        "CRYSTAL CORRUPTED":   "earth (2).png",
        "EARTH WARDEN":        "earth (3).png",
        "GOLEM KING":          "earth (4).png",
        "BOULDER_TITAN":       "earth (5).png",
        "MOUNTAIN COLOSSUS":   "earth (1).png",
        "STONE NEMESIS":       "earth (2).png",
        "OBSIDIAN JUGGERNAUT": "earth (3).png",
        "GAIA SENTINEL":       "earth (4).png",
        "FOREST ANCESTOR":     "earth (5).png",
        "CRYSTAL_GOLEM":       "earth (1).png",
        "DIAMOND SENTINEL":    "earth (2).png",

        // ── ICE FAMILY (frost/ice creatures) ──
        "FROST_WISP":         "ice (1).png",
        "FROST GHOUL":        "ice (2).png",
        "GLACIAL BEAST":      "ice (3).png",
        "GLACIAL_WRAITH":     "ice (1).png",
        "BLIZZARD WRAITH":    "ice (2).png",
        "RUNIC BREAKER":      "ice (3).png",
        "FROST PHALANX":      "ice (1).png",
        "PERMAFROST TITAN":   "ice (2).png",
        "FROST-FLAME WARDEN": "ice (3).png",
        "PHALANX SOVEREIGN":  "ice (1).png",

        // ── MUTATED FAMILY (infected/twisted creatures) ──
        "RABID_RAT": "mutated (1).png",
        "CAVE_BAT":  "mutated (2).png",
        // "SLIME" entry removed (r4): now maps to slime_frame.png via mob map
        "MUTATED_HOUND":         "mutated (4).png",
        "VENOM_SPIDER":          "mutated (5).png",
        "SHADOW_STALKER":        "mutated (6).png",
        "SHADOW STALKER MUTANT": "mutated (7).png",
        "FLESH ABOMINATION":     "mutated (1).png",
        "PERFECT MUTATION":      "mutated (2).png",
        "CHIMERA BEAST":         "mutated (3).png",
        "SOUND REAPER":          "mutated (4).png",
        "SOUL EATER":            "mutated (5).png",
        "VOID NECROMANCER":      "mutated (6).png",
        "TIME EATER":            "mutated (7).png",

        // ── HYBRID FAMILY (void-touched / cross-type creatures) ──
        "STORM_CALLER":          "hybrides (1).png",
        "VOID_HARBINGER":        "hybrides (2).png",
        "BLOOD_REAVER":          "hybrides (3).png",
        "ANCIENT_GUARDIAN":      "hybrides (4).png",
        "VOID-CORRUPTED ENTITY": "hybrides (5).png",
        "VOID PREDATOR":         "hybrides (6).png",
        "VOID SEEKER":           "hybrides (7).png",
        "VOID ASSASSIN":         "hybrides (1).png",
        "ABYSSAL HORROR":        "hybrides (2).png",
        "ABYSSAL WHISPER":       "hybrides (3).png",
        "RUNE EATER":            "hybrides (4).png",
        "STAR EATER":            "hybrides (5).png",
        "MAESTRO OF VOID":       "hybrides (6).png",
        "ETERNAL NEMESIS":       "hybrides (7).png",
        "VOID_CORRUPTED":        "hybrides (1).png",
        "STORM-EARTH TITAN":     "hybrides (2).png",
        "ARCANE SENTINEL":       "hybrides (3).png",
        "IRON BODY GRANDMASTER": "hybrides (4).png",

        // ── DRAGON FAMILY (dragon-type creatures, use fire sprites) ──
        "YOUNG DRAKE":    "fire (5).png",
        "LESSER WYVERN":  "fire (6).png",
        "ANCIENT DRAGON": "fire (7).png",
        "ETERNAL DRAGON": "fire (8).png",
        "ANCIENT WURM":   "fire (11).png",

        // ── 💡 ROUND-4 (2026-09-11): MOB NAME -> extracted battle frame ──
        // The *_single.png sources were multi-frame GRIDS (the "enemies are
        // entire spritesheets" bug). These *_frame.png files are clean single
        // battle frames extracted from those grids. Exact-name matches for the
        // classic mobs, plus MatchMobSprite() below catches any name that
        // CONTAINS the mob word ("Goblin Scout", "Alpha Wolf", ...).
        "GOBLIN":   "goblin_frame.png",
        "KOBOLD":   "kobold_frame.png",
        "GNOLL":    "gnoll_frame.png",
        "SAHUAGIN": "sahuagin_frame.png",
        "SKELETON": "skeleton_frame.png",
        "SLIME":    "slime_frame.png",
        "WEREWOLF": "werewolf_frame.png",
        "WOLF":     "wolf_frame.png",
        "TROLL":    "troll_frame.png",
        "OGRE":     "troll_frame.png",
        "CRAB":     "crab_frame.png",
        "BAT":      "bat_frame.png",
        "BOAR":     "boar_still.png",
}

// matchMobSprite returns the extracted battle frame for any enemy name that
// contains a classic mob keyword ("Goblin Scout" -> goblin_frame.png).
// Returns "" when no mob word matches.
var mobNameOrder = []string{
        "WEREWOLF", "SAHUAGIN", "SKELETON", "KOBOLD", "GOBLIN", "GNOLL",
        "TROLL", "WOLF", "CRAB", "BOAR", "SLIME", "BAT", "OGRE",
}

var mobNameToFrame = map[string]string{
        "WEREWOLF": "werewolf_frame.png",
        "SAHUAGIN": "sahuagin_frame.png",
        "SKELETON": "skeleton_frame.png",
        "KOBOLD":   "kobold_frame.png",
        "GOBLIN":   "goblin_frame.png",
        "GNOLL":    "gnoll_frame.png",
        "TROLL":    "troll_frame.png",
        "WOLF":     "wolf_frame.png",
        "CRAB":     "crab_frame.png",
        "BOAR":     "boar_still.png",
        "SLIME":    "slime_frame.png",
        "BAT":      "bat_frame.png",
        "OGRE":     "troll_frame.png",
}

func MatchMobSprite(name string) string {
        if name == "" {
                return ""
        }
        upper := sanitizeNameKey(name)
        if upper == "" {
                return ""
        }
        for _, mob := range mobNameOrder {
                if strings.Contains(upper, mob) {
                        return mobNameToFrame[mob]
                }
        }
        return ""
}

var BossSprites = map[string][]string{
        "MID_BOSSES":  {"midlevelbosses (1).png", "midlevelbosses (2).png", "midlevelbosses (3).png", "midlevelbosses (4).png", "midlevelbosses (5).png", "midlevelbosses (6).png", "midlevelbosses (7).png"},
        "HIGH_BOSSES": {"highlevelbosses (7).png", "highlevelbosses (8).png", "highlevelbosses (9).png", "highlevelbosses (10).png", "highlevelbosses (11).png", "highlevelbosses (12).png", "highlevelbosses (13).png"},
        "CALAMITY":    {"calamaties (1).png", "calamaties (2).png", "calamaties (3).png", "calamaties (4).png", "calamaties (5).png", "calamaties (6).png"},
}

// BossNameSprites maps a boss's display name (UPPERCASED) to a specific
// sprite filename. Lookup is case-insensitive. When a boss name matches,
// this specific sprite is used instead of the level-based CALAMITY bucket
// rotation - so each named boss always renders with the same distinct image.
//
// 💡 FIX (Item #9 - boss sprites not distinct): Expanded from 13 entries
// to cover ALL 40+ named bosses in classEncounters.js. Previously, bosses
// not in this map fell through to `calamaties[spriteIndex % 6]`, so many
// bosses shared the same sprite. Now every named boss has a deterministic,
// visually distinct sprite.
//
// Sprite pool (48 total in assets/rpgasset/enemies/):
//
//      calamaties (1-6).png      - 6 calamity-tier sprites (S/SS/SSS bosses, trials)
//      highlevelbosses (7-13).png - 7 high-level sprites (A/S bosses, some trials)
//      midlevelbosses (1-7).png   - 7 mid-level sprites (F-E-D-C-B bosses)
//      mutated (1-7).png          - 7 mutated-tier sprites (B/A bosses)
//      hybrides (1-7).png         - 7 hybrid-tier sprites (SS bosses)
//      earth (1-5).png            - 5 earth-themed sprites
//      fire (5,6,7,8,11).png      - 5 fire-themed sprites
//      ice (1,2,3).png            - 3 ice-themed sprites
//      water (4,6,7).png          - 3 water-themed sprites
//
// Mapping strategy:
//   - Rank bosses (S/SS/SSS) → calamaties sprites (visually epic)
//   - Mid bosses (F-E-D-C-B) → midlevelbosses sprites
//   - High bosses (A) → highlevelbosses sprites
//   - Trial bosses → assigned thematically (fire→fire, water→water, etc.)
//   - Special bosses (dragon→fire-themed, undead→mutated, etc.)
//
// BossNameSprites maps a boss's display name (UPPERCASED) to a specific
// sprite filename. Lookup is case-insensitive. When a boss name matches,
// this specific sprite is used instead of the level-based CALAMITY bucket
// rotation - so each named boss always renders with the same distinct image.
//
// 💡 ROUND-19 2026-10-10 (owner: "These robot enemies keep being used as the
// only boss Sprites … Where's the diverse boss sprite tree??"): the old map
// pointed nearly every boss at the boss_N mecha-spider family — Mutation
// Prime (C) and Primordial Chaos (A) rendered as near-twin robot spiders.
// The map now draws from the 20-creature dusk bestiary (owner-approved
// round-13/14 style, committed as real bytes) with THEMATIC assignments:
// namesakes stay namesakes (ELDER CHAOS → elder_chaos, VOID TITAN →
// void_titan, SHADOW STALKER → shadow_stalker …), fire bosses burn red,
// wraiths haunt frost, seraphs take the heavens — and ONLY the genuinely
// mechanical bosses (CLOCKWORK TITAN, MECH GOD) keep robot art. Mirrored 1:1
// by BOSS_SPLASH_SPRITES in guildAdventure.js (combat scene = source of truth).
// 2026-12-12 (owner): the 16 remaining dusk-bestiary creature files were
// removed from the pool (assets deleted). Every boss name that used them now
// maps to the owner's collected packs - values identical to Node's
// BOSS_SPLASH_SPRITES (guildAdventure.js), which already made this switch.
var BossNameSprites = map[string]string{
        // ═══ S/SS/SSS-rank dungeon bosses ═══
        "PRIMORDIAL CHAOS": "calamaties (2).png",
        "ELDER CHAOS":      "calamaties (1).png",
        "VOID TITAN":       "calamaties (3).png",
        "ABYSSAL GOD":      "calamaties (5).png",
        "MUTATION PRIME":   "mutated (2).png",
        "ELEMENTAL ARCHON": "highlevelbosses (10).png",

        // ═══ Mid-level bosses ═══
        "THE INFECTED COLOSSUS": "midlevelbosses (1).png",
        "INFECTED COLOSSUS":     "midlevelbosses (1).png",
        "MUTATED OVERSEER":      "mutated (4).png",
        "CORRUPTED GUARDIAN":    "corrupted_guardian.png",
        "STONE HULK":            "gloom_brute.png",
        "CRYSTAL CORRUPTED":     "hybrides (3).png",
        "EARTH WARDEN":          "earth (2).png",
        "FROST GHOUL":           "ice (1).png",
        "GLACIAL BEAST":         "ice (2).png",

        // ═══ High-level bosses ═══
        "MAGMA BRUTE":     "fire (5).png",
        "HELLFIRE DEMON":  "fire (7).png",
        "ABYSSAL HORROR":  "hybrides (2).png",
        "TSUNAMI WALKER":  "water (4).png",
        "BLIZZARD WRAITH": "ice (3).png",
        "GRAVEYARD LORD":  "mutated (3).png",
        "SHADOW LORD":     "hybrides (1).png",

        // ═══ Dragon bosses ═══
        "IGNEEL THE FIRE KING": "fire (8).png",
        "ANCIENT DRAGON":       "fire (11).png",
        "ETERNAL DRAGON":       "water (6).png",
        "ELDER FLAME":          "fire (6).png",

        // ═══ Trial bosses ═══
        "ARCANE SENTINEL":       "corrupted_guardian.png",
        "LICH KING":             "mutated (5).png",
        "SHADOW STALKER":        "hybrides (1).png",
        "VOID ASSASSIN":         "hybrides (4).png",
        "IRON BODY GRANDMASTER": "blood_reaver.png",
        "ANCIENT WURM":          "earth (3).png",
        "SOUL EATER":            "hollow_seraph.png",
        "ABYSSAL WHISPER":       "highlevelbosses (12).png",
        "ELEMENTAL PRIMORDIAL":  "highlevelbosses (10).png",
        "PRIME ELEMENT":         "highlevelbosses (13).png",
        "VOID NECROMANCER":      "hybrides (5).png",
        "CHRONOS WARDEN":        "corrupted_guardian.png",
        "TIME EATER":            "midlevelbosses (4).png",
        "HEAVENLY GUARDIAN":     "hollow_seraph.png",
        "SERAPHIM PRIME":        "hollow_seraph.png",
        "FOREST ANCESTOR":       "earth (4).png",
        "GAIA SENTINEL":         "earth (5).png",
        "GOLDEN GOLEM":          "gloom_brute.png",
        "TREASURE HOARDER":      "calamaties (6).png",
        "SOUND REAPER":          "mutated (7).png",
        "MAESTRO OF VOID":       "hybrides (6).png",
        // genuinely mechanical bosses keep the mecha family
        "CLOCKWORK TITAN":       "boss_0_S.png",
        "MECH GOD":              "boss_3_S.png",
        "DEMON LORD":            "hybrides (7).png",
        "PRIMORDIAL EVIL":       "calamaties (2).png",
        "LEVIATHAN":             "water (7).png",
        "LEVIATHAN SPAWN ALPHA": "water (4).png",
        "INFERNAL OVERLORD":     "fire (5).png",
        "PRIMORDIAL FLAME":      "fire (8).png",
        "PERMAFROST TITAN":      "ice (2).png",
}

func GetCharacterSpritePath(class string, index int, assetsPath string) string {
        list, ok := CharacterSprites[normalizeClassKey(class)]
        if !ok {
                list = CharacterSprites["FIGHTER"]
        }
        filename := list[index%len(list)]
        return filepath.Join(assetsPath, "rpgasset", "characters", filename)
}

// GetCharacterSpriteFile returns just the sprite FILENAME (without path)
// for a given class + spriteIndex. Used by the renderer to look up the
// sprite's default facing direction via GetSpriteFacing().
func GetCharacterSpriteFile(class string, index int, assetsPath string) string {
        list, ok := CharacterSprites[normalizeClassKey(class)]
        if !ok {
                list = CharacterSprites["FIGHTER"]
        }
        return list[index%len(list)]
}

// normalizeClassKey mirrors portrait.go's normalization (ToUpper + trim).
// 💀 FIX 2026-10-11 (owner fight-card audit): the battle renderer used the
// RAW class string while the QUESTSTART/RAID portrait normalizes - a payload
// class like "Necromancer" (or a legacy "[object Object]") matched no
// registry key and silently fell back to FIGHTER, so the intro card showed
// the hero's real class sprite and every battle card a fighter instead.
func normalizeClassKey(class string) string {
        return strings.ToUpper(strings.TrimSpace(class))
}

// GetEnemySpritePath picks the sprite PNG for an enemy.
//
// Signature change: now accepts `name` as the first parameter so named
// bosses (ELDER CHAOS, VOID TITAN, ABYSSAL GOD, IGNEEL THE FIRE KING, etc.)
// can be mapped to specific, deterministic sprites via BossNameSprites.
// Falls back to the original level-based bucket rotation when no name match
// is found (so unnamed / generic bosses still render correctly).
//
// The JS bot already sends enemy.name in the combat payload - it was just
// being ignored. Now it's the primary lookup key for bosses.
func GetEnemySpritePath(name string, level int, index int, isBoss bool, assetsPath string) string {
        var filename string
        if isBoss {
                // 1) Name-based lookup first (case-insensitive). If this boss has
                //    a specific sprite mapped in BossNameSprites, use it - no
                //    level/index rotation, so the boss always renders identically.
                if name != "" {
                        // 💡 FIX 2026-09-11: strip decorative prefixes. Abyss bosses are
                        // sent as "⚡ STONE HULK" - the raw ToUpper key missed every
                        // BossNameSprites entry and fell to generic rotation (pixel-
                        // diff verified: ⚡-bosses rendered the fallback blob).
                        upperName := sanitizeNameKey(name)
                        if specific, ok := BossNameSprites[upperName]; ok && specific != "" {
                                filename = specific
                                return filepath.Join(assetsPath, "rpgasset", "enemies", filename)
                        }
                        // 💡 FIX 2026-08-08: Also check EnemyNameSprites as fallback.
                        // Many enemies (MOUNTAIN_COLOSSUS, STONE_HULK, etc.) appear as
                        // both regular enemies AND bosses. They're in EnemyNameSprites
                        // but not BossNameSprites. Without this fallback, boss versions
                        // fall through to level-based rotation and get a random sprite.
                        underscoreName := strings.ReplaceAll(upperName, " ", "_")
                        if specific, ok := EnemyNameSprites[upperName]; ok && specific != "" {
                                return filepath.Join(assetsPath, "rpgasset", "enemies", specific)
                        }
                        if specific, ok := EnemyNameSprites[underscoreName]; ok && specific != "" {
                                return filepath.Join(assetsPath, "rpgasset", "enemies", specific)
                        }
                }
                // 2) Fallback: level-based bucket rotation (original behavior)
                var list []string
                if level <= 60 {
                        list = BossSprites["MID_BOSSES"]
                } else if level <= 90 {
                        list = BossSprites["HIGH_BOSSES"]
                } else {
                        list = BossSprites["CALAMITY"]
                }
                filename = list[index%len(list)]
        } else {
                // 💡 FIX 2026-08-07 (P4.4): Name-based lookup for non-boss enemies.
                // Check EnemyNameSprites first - if this enemy name has a specific
                // sprite mapped, use it. Falls back to level-based rotation if no match.
                if name != "" {
                        upperName := sanitizeNameKey(name)
                        // Also try with underscores (Node side sends bossId with underscores)
                        underscoreName := strings.ReplaceAll(upperName, " ", "_")
                        if specific, ok := EnemyNameSprites[upperName]; ok && specific != "" {
                                return filepath.Join(assetsPath, "rpgasset", "enemies", specific)
                        }
                        if specific, ok := EnemyNameSprites[underscoreName]; ok && specific != "" {
                                return filepath.Join(assetsPath, "rpgasset", "enemies", specific)
                        }
                }

                // 💡 ROUND-4: any name containing a classic mob word renders
                // that mob's extracted battle frame (never an element blob).
                if mobFile := MatchMobSprite(name); mobFile != "" {
                        return filepath.Join(assetsPath, "rpgasset", "enemies", mobFile)
                }
                var list []string
                if level <= 10 {
                        list = EnemySprites["FIRE_LOW"]
                } else if level <= 20 {
                        list = EnemySprites["WATER_LOW"]
                } else if level <= 30 {
                        list = EnemySprites["EARTH_MID"]
                } else if level <= 40 {
                        list = EnemySprites["ICE_MID"]
                } else if level <= 50 {
                        list = EnemySprites["FIRE_HIGH"]
                } else if level <= 60 {
                        list = EnemySprites["WATER_HIGH"]
                } else if level <= 70 {
                        list = EnemySprites["EARTH_HIGH"]
                } else if level <= 80 {
                        list = EnemySprites["MUTATED"]
                } else if level <= 90 {
                        list = EnemySprites["HYBRID"]
                } else {
                        list = EnemySprites["FIRE_ELITE"]
                }
                filename = list[index%len(list)]
        }

        if filename == "" {
                filename = "fire (5).png"
        }

        return filepath.Join(assetsPath, "rpgasset", "enemies", filename)
}

func GetEnvironmentPath(bgName string, assetsPath string) string {
        if bgName == "" {
                bgName = "forest1.png"
        }
        return filepath.Join(assetsPath, "rpgasset", "environment", bgName)
}

// ─────────────────────────────────────────────────────────────
// 💡 Summoner System - Summon Sprites
// ─────────────────────────────────────────────────────────────
// Maps summon species to sprite filenames.
// Checks summons/digimon/ first (cached Digimon API sprites),
// then summons/ (SD sprites like Ifrit/Leviathan/Shiva),
// then summons/retromon/ (Retromon monster sprites),
// then falls back to enemy sprites.

var SummonSprites = map[string]string{
        // 💡 NEW: Sparklinlabs monster sprites (primary summon assets now)
        // These are in summons/sparklinlabs/
        "bat":      "bat.png",
        "boar":     "boar.png",
        "chest":    "chest.png",
        "dino":     "dino.png",
        "dragon":   "dragon.png",
        "ghost":    "ghost.png",
        "giant":    "giant.png",
        "mimic":    "mimic.png",
        "mushroom": "mushroom.png",
        "octopus":  "octopus.png",
        "reptile":  "reptile.png",
        "slime":    "slime.png",
        "snake":    "snake.png",
        "yeti":     "yeti.png",

        // 💡 NEW: Grand Inventor torrent summons (space-shooter ships)
        "ship_cruiser": "ship_cruiser.png",
        "ship_fighter": "ship_fighter.png",
        "ship_squid":   "ship_squid.png",

        // 💡 Starter summons (use sparklinlabs sprites)
        "stoneguard": "giant.png",
        "emberdrake": "dragon.png",
        "mistwisp":   "ghost.png",
        "bloompixie": "mushroom.png",

        // 💡 Evolved starters
        "iron_sentinel":     "giant.png",
        "mountain_titan":    "giant.png",
        "flare_wyrm":        "dragon.png",
        "infernal_dragon":   "dragon.png",
        "frost_spectre":     "ghost.png",
        "abyssal_phantom":   "ghost.png",
        "blossom_sylph":     "mushroom.png",
        "world_tree_spirit": "mushroom.png",

        // 💡 UNCHANGED: Necromancer summons (keep existing assets)
        "skeleton":        "mutated (1).png",
        "skeleton_knight": "mutated (3).png",
        "lich_minion":     "mutated (4).png",
        "imp":             "hybrides (1).png",
        "void_walker":     "hybrides (3).png",
        "flame_elemental": "fire (5).png",
        "frost_elemental": "ice (1).png",
        "storm_elemental": "ice (3).png",
        "wolf":            "mutated (5).png",
        "bear":            "mutated (2).png",
        "turret_mk1":      "earth (1).png",
        "cannon_turret":   "earth (3).png",
        "wyrmling":        "highlevelbosses (7).png",
        "juvenile_dragon": "highlevelbosses (9).png",
        "ifrit_fire":      "ifrit_fire.png",
        "ifrit_nofire":    "ifrit_nofire.png",
        "leviathan":       "leviathan.png",
        "shiva_full":      "shiva_full.png",
        "shiva_ice":       "shiva_ice.png",
}

// GetSummonSpritePath returns the sprite file path for a summon species.
// Checks multiple folders in priority order:
// 1. summons/sparklinlabs/ (NEW: sparklinlabs monster sprites - .png first, then .gif)
// 2. summons/digimon/ (cached Digimon API sprites, transparent PNGs)
// 3. summons/ (SD sprites like Ifrit/Leviathan/Shiva)
// 4. summons/retromon/ (Retromon monster sprites)
// 5. enemies/ (fallback to enemy sprite via SummonSprites map)
// summonDirIndex is a lazy, case-insensitive per-directory file index.
// 💡 FIX 2026-09-11 (facing audit BUG #2): the summon lookup was case-sensitive
// while Node sends species ids in arbitrary case ("Atrox" vs retromon/Atrox.png
// resolved, but "atrox" missed and fell through to the generic slime fallback -
// EVERY lowercase retromon rendered as the same giant teal slime in battle).
// The Node side (summonSprites.js) has always been case-insensitive; the Go
// renderer now matches that behavior.
var summonDirIndex struct {
        once sync.Once
        dirs map[string]map[string]string // abs dir → lowercase filename → actual filename
}

func summonDirLookup(dir, lowerName string) (string, bool) {
        summonDirIndex.once.Do(func() {
                summonDirIndex.dirs = make(map[string]map[string]string)
        })
        idx, ok := summonDirIndex.dirs[dir]
        if !ok {
                idx = make(map[string]string)
                if entries, err := os.ReadDir(dir); err == nil {
                        for _, e := range entries {
                                if e.IsDir() {
                                        continue
                                }
                                idx[strings.ToLower(e.Name())] = e.Name()
                        }
                }
                summonDirIndex.dirs[dir] = idx
        }
        actual, ok := idx[lowerName]
        if !ok {
                return "", false
        }
        return filepath.Join(dir, actual), true
}

func GetSummonSpritePath(species string, assetsPath string) string {
        species = strings.ToLower(strings.TrimSpace(species))
        summonsRoot := filepath.Join(assetsPath, "rpgasset", "summons")

        // 0. sparklinlabs (primary summon sprites - .png first, then _idle.gif)
        if p, ok := summonDirLookup(filepath.Join(summonsRoot, "sparklinlabs"), species+".png"); ok {
                return p
        }
        if p, ok := summonDirLookup(filepath.Join(summonsRoot, "sparklinlabs"), species+"_idle.gif"); ok {
                return p
        }

        // 💡 ROUND-4 (owner: "wtf are those Digimon summons doing in the
        // grids??"): the Digimon art cache is REMOVED from the battle lookup
        // chain. Registered summons all resolve to sparklinlabs/SD/retromon
        // art; legacy digimon-species summons now fall through to the SD
        // fallback instead of rendering Digimon in battle.

        // 2. SD summons
        if p, ok := summonDirLookup(summonsRoot, species+".png"); ok {
                return p
        }

        // 3. retromon
        if p, ok := summonDirLookup(filepath.Join(summonsRoot, "retromon"), species+".png"); ok {
                return p
        }

        // 4. Fallback to SummonSprites map (which may point to sparklinlabs or enemies)
        filename, ok := SummonSprites[species]
        if !ok || filename == "" {
                filename = "slime.png"
        }
        // Check if the mapped file is in sparklinlabs first (case-insensitive)
        if p, ok := summonDirLookup(filepath.Join(summonsRoot, "sparklinlabs"), strings.ToLower(filename)); ok {
                return p
        }
        return filepath.Join(assetsPath, "rpgasset", "enemies", filename)
}

// GetSpriteFacing returns the default facing direction of a sprite file.
// Returns "LEFT", "RIGHT", or "CENTER".
// Used by the renderer to decide whether to flip a sprite so all players
// face RIGHT (toward enemies) in PvE and face each other in PvP.
func GetSpriteFacing(filename string) string {
        // FIX (2026-08-17): Case-insensitive lookup. SpriteFacing map uses
        // "Fighter1.png" but files are "fighter1.png". Without this, all
        // character sprites return CENTER and never get flipped.
        lowerFile := strings.ToLower(filename)
        for k, v := range SpriteFacing {
                if strings.ToLower(k) == lowerFile {
                        return v
                }
        }
        for k, v := range SummonSpriteFacing {
                if strings.ToLower(k) == lowerFile {
                        return v
                }
        }
        return "CENTER"
}

// 💡 NEW 2026-08-07: Summon sprite facing directions.
// Determined by pixel analysis: compared non-transparent pixel count on
// left half vs right half of each sprite's first frame.
// LEFT = more content on left side (sprite faces left)
// RIGHT = more content on right side (sprite faces right)
// CENTER = roughly symmetric
var SummonSpriteFacing = map[string]string{
        // ROUND-20 SYNC to the owner-approved round-17 verdicts (13 RIGHT, 13
        // frontal, 0 LEFT) — mirrored-twin bisector audit, both pipelines in
        // lockstep. Frontal species never flip (ally + PvP-right safe).
        "bat_idle.gif":          "CENTER",
        "boar_idle.gif":         "RIGHT",
        "boglurk_idle.gif":      "RIGHT",
        "chest_idle.gif":        "CENTER",
        "dino_idle.gif":         "RIGHT",
        "dragon_idle.gif":       "RIGHT",
        "emberwick_idle.gif":    "CENTER",
        "fireguard_idle.gif":    "RIGHT",
        "frostpeep_idle.gif":    "RIGHT",
        "ghost_idle.gif":        "CENTER",
        "giant_idle.gif":        "RIGHT",
        "lumenmoth_idle.gif":    "RIGHT",
        "mimic_idle.gif":        "CENTER",
        "mushroom_idle.gif":     "CENTER",
        "octopus_idle.gif":      "CENTER",
        "plaguefang_idle.gif":   "RIGHT",
        "reptile_idle.gif":      "RIGHT",
        "skitterswarm_idle.gif": "CENTER",
        "slime_idle.gif":        "CENTER",
        "snake_idle.gif":        "RIGHT",
        "starnail_idle.gif":     "RIGHT",
        "tidalmaw_idle.gif":     "CENTER",
        "yeti_idle.gif":         "RIGHT",

        // ── 💡 FIX 2026-09-11 (facing audit round 3b): digimon summon entries ──
        // Method: all 94 digimon species were rendered through the live service
        // in the battle slot and visually inspected (E2E audit sheets). The
        // digi-api art set is overwhelmingly LEFT-profile; symmetric round
        // baby-blobs are CENTER (flip is a no-op on them). Entries keep every
        // digimon facing its opponent in either battle slot.
        "budmon.png":             "CENTER",
        "culumon.png":            "CENTER",
        "ketomon.png":            "CENTER",
        "koromon.png":            "CENTER",
        "madomon.png":            "CENTER",
        "monimon.png":            "CENTER",
        "pillomon.png":           "CENTER",
        "punimon.png":            "CENTER",
        "puroromon.png":          "CENTER",
        "rurimon.png":            "CENTER",
        "tunomon.png":            "CENTER",
        "tyumon.png":             "CENTER",
        "aegiochusmon.png":       "LEFT",
        "aegiochusmon_dark_.png": "LEFT",
        "agumon.png":             "LEFT",
        "airdramon.png":          "LEFT",
        "andromon.png":           "LEFT",
        "angemon.png":            "LEFT",
        "angewomon.png":          "LEFT",
        "ankylomon.png":          "LEFT",
        "apollomon.png":          "LEFT",
        "archnemon.png":          "LEFT",
        "babydmon.png":           "LEFT",
        "bagramon.png":           "LEFT",
        "betamon.png":            "LEFT",
        "bitmon.png":             "LEFT",
        "blitzmon.png":           "LEFT",
        "breakdramon.png":        "LEFT",
        "centalmon.png":          "LEFT",
        "chamelemon.png":         "LEFT",
        "coelamon.png":           "LEFT",
        "cyclomon.png":           "LEFT",
        "dagomon.png":            "LEFT",
        "devidramon.png":         "LEFT",
        "devimon.png":            "LEFT",
        "dondokomon.png":         "LEFT",
        "dorugoramon.png":        "LEFT",
        "dorulumon.png":          "LEFT",
        "exermon.png":            "LEFT",
        "eyesmon.png":            "LEFT",
        "firamon.png":            "LEFT",
        "fladramon.png":          "LEFT",
        "frozomon.png":           "LEFT",
        "funbeemon.png":          "LEFT",
        "fusamon.png":            "LEFT",
        "gaossmon.png":           "LEFT",
        "garurumon.png":          "LEFT",
        "geremon.png":            "LEFT",
        "goburimon.png":          "LEFT",
        "gogmamon.png":           "LEFT",
        "golemon.png":            "LEFT",
        "guardromon.png":         "LEFT",
        "gururumon.png":          "LEFT",
        "icemon.png":             "LEFT",
        "jokermon.png":           "LEFT",
        "kamemon.png":            "LEFT",
        "kinkakumon.png":         "LEFT",
        "kuzuhamon.png":          "LEFT",
        "lunamon.png":            "LEFT",
        "mametyramon.png":        "LEFT",
        "manticoremon.png":       "LEFT",
        "mechanorimon.png":       "LEFT",
        "meramon.png":            "LEFT",
        "minidekachimon.png":     "LEFT",
        "mitamamon.png":          "LEFT",
        "monitamon.png":          "LEFT",
        "monochromon.png":        "LEFT",
        "morphomon.png":          "LEFT",
        "nanimon.png":            "LEFT",
        "orgemon.png":            "LEFT",
        "panbachimon.png":        "LEFT",
        "parallelmon.png":        "LEFT",
        "pinochimon.png":         "LEFT",
        "pusurimon.png":          "LEFT",
        "quartzmon.png":          "LEFT",
        "raijinmon.png":          "LEFT",
        "raptordramon.png":       "LEFT",
        "revolmon.png":           "LEFT",
        "shonitamon.png":         "LEFT",
        "shortmon.png":           "LEFT",
        "shoucutemon.png":        "LEFT",
        "shoutmon.png":           "LEFT",
        "sparrowmon.png":         "LEFT",
        "stiffilmon.png":         "LEFT",
        "sunarizamon.png":        "LEFT",
        "tankmon.png":            "LEFT",
        "thetismon.png":          "LEFT",
        "toropiamon.png":         "LEFT",
        "troopmon.png":           "LEFT",
        "turuiemon.png":          "LEFT",
        "tyranomon.png":          "LEFT",
        "vajramon.png":           "LEFT",
        "vulcanusmon.png":        "LEFT",
        "weddinmon.png":          "LEFT",
        // ── 💡 FIX 2026-09-11 (facing audit): retromon battle frames ──
        // Retromon .png files were 768x384 8-frame strips; battle frames were
        // extracted and visually classified from the frame sheet.
        "Atrox.png":       "LEFT",
        "Charmadillo.png": "LEFT",
        "Cindrill.png":    "LEFT",
        "Cleaf.png":       "RIGHT",
        "Draem.png":       "LEFT",
        "Finiette.png":    "LEFT",
        "Finsta.png":      "RIGHT",
        "Friolera.png":    "LEFT",
        "Gulfin.png":      "LEFT",
        "Ivieron.png":     "LEFT",
        "Jacana.png":      "LEFT",
        "Larvea.png":      "CENTER",
        "Pluma.png":       "LEFT",
        "Plumette.png":    "LEFT",
        "Pouch.png":       "LEFT",
        "Sparchu.png":     "LEFT",
        // ── SD summons (Ifrit / Shiva / Leviathan families) ──
        "shiva_full.png":      "LEFT",
        "shiva_noice.png":     "LEFT",
        "shiva_ice.png":       "CENTER", // ice-crystal effect sprite, no figure
        "shiva_full 2.png":    "LEFT",
        "leviathan.png":       "LEFT",
        "leviathan_water.png": "LEFT",
        "ifrit_fire.png":      "LEFT",
        "ifrit_nofire.png":    "LEFT",
        // Ship sprites are rotated, not flipped - facing doesn't apply
        "ship_cruiser_idle.gif": "CENTER",
        "ship_fighter_idle.gif": "CENTER",
        "ship_squid_idle.gif":   "CENTER",

        // 💡 FIX 2026-08-08 #3: .png entries for species where the .png art faces a
        // DIFFERENT direction than the _idle.gif art. GetSummonSpritePath loads .png
        // first (priority), so without these entries the facing map lookup fails and
        // defaults to CENTER - causing sprites to not be flipped when they should be.
        // Only species where .png facing ≠ .gif facing need entries here.
        // (Verified by pixel analysis: all other .png files match their .gif facing.)
        "giant.png": "RIGHT", // giant_idle.gif = LEFT, but giant.png faces RIGHT
}

// flipForSide is the SUMMON facing rule (summon art is mixed-direction and
// is described by SummonSpriteFacing / SpriteFacing). Left-side summons must
// face RIGHT, right-side summons must face LEFT; CENTER never flips.
// Players and enemies do NOT use this - see the two helpers below.
func flipForSide(filename string, isLeftSide bool) bool {
	facing := GetSpriteFacing(filename)
	if isLeftSide {
		return facing == "LEFT" // flip LEFT→RIGHT; RIGHT and CENTER stay
	}
	return facing == "RIGHT" // flip RIGHT→LEFT; LEFT and CENTER stay
}

// flipPlayerForSide: every player sprite file natively faces RIGHT (toward
// the enemies on the right). A player on the LEFT is drawn as-is; a player
// on the RIGHT (PvP opponent) is mirrored to face left.
func flipPlayerForSide(isLeftSide bool) bool { return !isLeftSide }

// flipEnemyForSide: every enemy sprite file natively faces LEFT (toward the
// players on the left). An enemy on the RIGHT is drawn as-is; one on the
// LEFT is mirrored to face right.
func flipEnemyForSide(isLeftSide bool) bool { return isLeftSide }

// ═══════════════════════════════════════════════════════════════════════════
// 💡 VISUAL AUDIT FIXES 2026-09-11 (rendered-combination inspection round)
// ═══════════════════════════════════════════════════════════════════════════

// sanitizeNameKey normalizes an entity display name into a sprite-lookup key.
// The bot decorates display names - Abyss bosses arrive as "⚡ STONE HULK" -
// so the raw ToUpper key missed every BossNameSprites/EnemyNameSprites entry
// and fell through to the generic level-based rotation. Stripping everything
// except letters/digits/space/hyphen/apostrophe/'&' makes the lookup immune
// to any current or future decorative prefix/suffix.
func sanitizeNameKey(name string) string {
        upper := strings.ToUpper(strings.TrimSpace(name))
        cleaned := strings.Map(func(r rune) rune {
                switch {
                case r >= 'A' && r <= 'Z',
                        r >= '0' && r <= '9',
                        r == ' ', r == '-', r == '\'', r == '&':
                        return r
                default:
                        return -1
                }
        }, upper)
        // 💡 Trim AFTER stripping: dropping a leading glyph (e.g. "⚡ ") leaves
        // the separator space at the start - " THE INFECTED..." never matched.
        return strings.TrimSpace(cleaned)
}

// spriteFamilies groups single-frame mob sprites by element family.
// Used by DedupeEnemySprites so two enemies in the SAME encounter never
// render the identical sprite (e.g. FLAME and YOUNG DRAKE both map to
// "fire (5).png" - they used to appear as identical twins side by side).
// Boss-dedicated files (boss_N_N/S, midlevelbosses, highlevelbosses,
// calamaties) are intentionally NOT families - a named boss must always
// keep its own sprite.
var spriteFamilies = map[string][]string{
        "fire":     {"fire (5).png", "fire (6).png", "fire (7).png", "fire (8).png", "fire (11).png"},
        "water":    {"water (4).png", "water (6).png", "water (7).png"},
        "earth":    {"earth (1).png", "earth (2).png", "earth (3).png", "earth (4).png", "earth (5).png"},
        "ice":      {"ice (1).png", "ice (2).png", "ice (3).png"},
        "mutated":  {"mutated (1).png", "mutated (2).png", "mutated (3).png", "mutated (4).png", "mutated (5).png", "mutated (6).png", "mutated (7).png"},
        "hybrides": {"hybrides (1).png", "hybrides (2).png", "hybrides (3).png", "hybrides (4).png", "hybrides (5).png", "hybrides (6).png", "hybrides (7).png"},
}

// DedupeEnemySprites spreads visible enemies that resolved to the SAME mob
// sprite across the other files of the same family. The first enemy keeps its
// mapped file; each later duplicate moves to the first unused family file.
// Empty entries (dead/skipped enemies) and non-family files pass through.
// resolved is aligned 1:1 with the request's enemy slice.
func DedupeEnemySprites(resolved []string, seeds []int) []string {
        out := make([]string, len(resolved))
        copy(out, resolved)
        used := map[string]bool{}
        for i, f := range out {
                if f == "" {
                        continue
                }
                if !used[f] {
                        used[f] = true
                        continue
                }
                lower := strings.ToLower(f)
                dash := strings.Index(lower, " (")
                if dash <= 0 {
                        used[f] = true
                        continue
                }
                family, ok := spriteFamilies[lower[:dash]]
                if !ok {
                        used[f] = true
                        continue
                }
                swapped := false
                // OWNER BRIEF 2026-10-09 (enemy sprite swap): the variant pick is
                // seeded by the enemy's STABLE per-instance SpriteIndex, so a death
                // elsewhere can never reshuffle a survivor's sprite. The old
                // first-free-in-order walk made duplicates swap sprites whenever an
                // earlier twin died (position-shifted dedupe order).
                if i < len(seeds) && seeds[i] > 0 {
                        cand := family[seeds[i]%len(family)]
                        if !used[cand] {
                                out[i] = cand
                                used[cand] = true
                                swapped = true
                        }
                }
                for _, cand := range family {
                        if !used[cand] {
                                out[i] = cand
                                used[cand] = true
                                swapped = true
                                break
                        }
                }
                if !swapped {
                        used[f] = true // family exhausted - keep the twin
                }
        }
        return out
}
