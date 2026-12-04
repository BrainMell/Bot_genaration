package combat

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"

	"github.com/disintegration/imaging"
	"github.com/fogleman/gg"
)

// 🔮 ARCANECORE PARITY (2026-12-04): the Node canvas card hovers each player's
// Arcane Core beside their sprite (whatsapp-bot core/rpg/systems/arcanecore/battle.js).
// The Go card could not, because the payload carried no Core art. The Node client
// now attaches a pre-rendered Core sprite (base64 PNG, transparent background) per
// eligible player (coreSprite); the Go card composites it with the SAME proportions
// as battle.js place(): d = h*0.54 (clamped 52..250), x = cx + side*(w*0.5 + d*0.34),
// center y = feetY - h*0.7, with the overflow fallback (above the head) and a soft
// ground contact shadow under the hover point.

func decodeCoreSprite(b64 string) image.Image {
	if b64 == "" {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	return img
}

// drawCoreBeside paints the Core hovering beside a fighter (world/canvas space,
// same space the formation loop draws in). side: -1 = left of the fighter (players
// face right), +1 = right. sceneW bounds the edge clamp.
func drawCoreBeside(dc *gg.Context, sprite image.Image, feetX, feetY, spriteW, spriteH float64, side int, sceneW float64, glow []int) {
	if sprite == nil || dc == nil {
		return
	}
	d := spriteH * 0.54
	if d < 52 {
		d = 52
	} else if d > 250 {
		d = 250
	}
	margin := d * 0.06
	cx := feetX + float64(side)*(spriteW*0.5+d*0.34)
	cy := feetY - spriteH*0.7
	if cx-d/2 < margin || cx+d/2 > sceneW-margin {
		// overflow: fall back to above the head (node parity)
		cx = feetX + float64(side)*spriteW*0.2
		cy = feetY - spriteH - d*0.34
	}
	if cx-d/2 < margin {
		cx = margin + d/2
	}
	if cx+d/2 > sceneW-margin {
		cx = sceneW - margin - d/2
	}
	core := imaging.Resize(sprite, int(d+0.5), 0, imaging.Linear)
	bw := float64(core.Bounds().Dx())
	// soft ground contact shadow under the hover point
	dc.Push()
	dc.SetRGBA(0, 0, 0, 0.28)
	dc.Translate(feetX, feetY-2)
	dc.Scale(1, 0.22)
	dc.DrawCircle(0, 0, d*0.3)
	dc.Fill()
	dc.Pop()
	// soft palette glow behind the sprite (node parity: battle.js acting halo)
	if len(glow) == 3 {
		for _, gr := range []struct {
			r float64
			a float64
		}{{0.78, 0.06}, {0.58, 0.10}, {0.40, 0.14}} {
			dc.Push()
			dc.SetRGBA(float64(glow[0])/255, float64(glow[1])/255, float64(glow[2])/255, gr.a)
			dc.DrawCircle(cx, cy, d*gr.r)
			dc.Fill()
			dc.Pop()
		}
	}
	dc.DrawImage(core, int(cx-bw/2), int(cy-float64(core.Bounds().Dy())/2))
}

// drawCoreAbove paints the Core hovering centered above a fighter's head —
// used by the victory/defeat end card where the hero stands at the scene edge.
// headY = top of the player sprite; headH = its height; sceneTop clips the size.
func drawCoreAbove(dc *gg.Context, sprite image.Image, centerX, headY, headH, sceneTop float64, glow []int) {
	if sprite == nil || dc == nil {
		return
	}
	d := headH * 0.54
	if d > 110 {
		d = 110
	}
	if free := headY - sceneTop - 8; d > free {
		d = free
	}
	if d < 44 {
		return // no room — a squished Core looks worse than none (owner rule)
	}
	core := imaging.Resize(sprite, int(d+0.5), 0, imaging.Linear)
	if len(glow) == 3 {
		for _, gr := range []struct {
			r float64
			a float64
		}{{0.80, 0.05}, {0.60, 0.08}, {0.42, 0.12}} {
			dc.Push()
			dc.SetRGBA(float64(glow[0])/255, float64(glow[1])/255, float64(glow[2])/255, gr.a)
			dc.DrawCircle(centerX, headY-6-d*0.45, d*gr.r)
			dc.Fill()
			dc.Pop()
		}
	}
	dc.DrawImage(core, int(centerX-float64(core.Bounds().Dx())/2), int(headY-6-float64(core.Bounds().Dy())))
}
