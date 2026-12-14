package iso

import "github.com/overtheskins/overtheskins/internal/skintype"

const (
	poseHeadPitch = -0.13
	poseLegR      = -0.28
	poseLegL      = 0.0
)

type mode int

const (
	bigHead mode = iota
	head
	isoBust
	isoBody
)

type (
	f3 = [3]float64
	f2 = [2]float64
)

func headParts(opaqueHat bool) []part {
	id := translate(0, 0, 0)
	parts := []part{{box(f3{8.5, 8.5, 8.5}, f2{0, 0}, f3{8, 8, 8}, 1), id, false}}
	if !opaqueHat {
		parts = append(parts, part{box(f3{9.3, 9.3, 9.3}, f2{32, 0}, f3{8, 8, 8}, 1), id, true})
	}
	return parts
}

// limbTextures returns the left-limb atlas origins; legacy skins reuse the right limbs.
func limbTextures(legacy bool) (leftArm, leftSleeve, leftLeg, leftPants f2) {
	if legacy {
		return f2{40, 16}, f2{40, 16}, f2{0, 16}, f2{0, 16}
	}
	return f2{32, 48}, f2{48, 48}, f2{16, 48}, f2{0, 48}
}

// bigHeadParts is the stylized big-head posed character.
func bigHeadParts(slim, legacy, opaqueHat bool, o skintype.Layers) []part {
	armW, armX, sleeveW, armTexW := 3.0, 5.0, 3.5, 4.0
	if slim {
		armW, armX, sleeveW, armTexW = 2.5, 4.75, 3.0, 3.0
	}
	headM := mul(mul(translate(0, 13, 0), rotX(poseHeadPitch)), translate(0, 4.25, 0))
	legRM := mul(mul(translate(-1.5, 6, 0), rotX(poseLegR)), translate(0, -3, 0))
	legLM := mul(mul(translate(1.5, 6, 0), rotX(poseLegL)), translate(0, -3, 0))
	mk := func(size f3, origin f2, tex f3, m mat, mask bool) part {
		return part{box(size, origin, tex, 1), m, mask}
	}
	leftArmTex, leftSleeveTex, leftLegTex, leftLegOverTex := limbTextures(legacy)

	parts := []part{mk(f3{8.5, 8.5, 8.5}, f2{0, 0}, f3{8, 8, 8}, headM, false)}
	if !opaqueHat && o.Hat {
		parts = append(parts, mk(f3{9.3, 9.3, 9.3}, f2{32, 0}, f3{8, 8, 8}, headM, true))
	}
	torso := translate(0, 9.5, 0)
	parts = append(parts, mk(f3{7, 7, 3.5}, f2{16, 16}, f3{8, 12, 4}, torso, false))
	if !legacy && o.Jacket {
		parts = append(parts, mk(f3{7.6, 7.6, 4.1}, f2{16, 32}, f3{8, 12, 4}, torso, true))
	}
	armTex := f3{armTexW, 12, 4}
	rArm, lArm := translate(-armX, 9.75, 0), translate(armX, 9.75, 0)
	parts = append(parts, mk(f3{armW, 6.5, armW}, f2{40, 16}, armTex, rArm, false))
	if !legacy && o.RightSleeve {
		parts = append(parts, mk(f3{sleeveW, 7, sleeveW}, f2{40, 32}, armTex, rArm, true))
	}
	parts = append(parts, mk(f3{armW, 6.5, armW}, leftArmTex, armTex, lArm, false))
	if !legacy && o.LeftSleeve {
		parts = append(parts, mk(f3{sleeveW, 7, sleeveW}, leftSleeveTex, armTex, lArm, true))
	}
	legTex := f3{4, 12, 4}
	parts = append(parts, mk(f3{3, 6, 3}, f2{0, 16}, legTex, legRM, false))
	if !legacy && o.RightPants {
		parts = append(parts, mk(f3{3.3, 6.4, 3.3}, f2{0, 32}, legTex, legRM, true))
	}
	parts = append(parts, mk(f3{3, 6, 3}, leftLegTex, legTex, legLM, false))
	if !legacy && o.LeftPants {
		parts = append(parts, mk(f3{3.3, 6.4, 3.3}, leftLegOverTex, legTex, legLM, true))
	}
	return parts
}

// isoParts is the true-proportion standing model. With bust the torso and arms stop halfway down.
func isoParts(slim, legacy, opaqueHat bool, o skintype.Layers, bust bool) []part {
	armW := 4.0
	if slim {
		armW = 3.0
	}
	armCx := 4 + armW/2
	armTex := f3{armW, 12, 4}
	keep := 1.0
	if bust {
		keep = 0.5
	}
	var parts []part
	add := func(w, full, d, cx, top float64, origin f2, tex f3, mask bool) {
		h := full * keep
		parts = append(parts, part{box(f3{w, h, d}, origin, tex, keep), translate(cx, top-h/2, 0), mask})
	}
	leftArmTex, leftSleeveTex, leftLegTex, leftLegOverTex := limbTextures(legacy)

	parts = append(parts, part{box(f3{8, 8, 8}, f2{0, 0}, f3{8, 8, 8}, 1), translate(0, 28, 0), false})
	if !opaqueHat && o.Hat {
		parts = append(parts, part{box(f3{9, 9, 9}, f2{32, 0}, f3{8, 8, 8}, 1), translate(0, 28, 0), true})
	}
	add(8, 12, 4, 0, 24, f2{16, 16}, f3{8, 12, 4}, false)
	if !legacy && o.Jacket {
		add(8.5, 12.5, 4.5, 0, 24.25, f2{16, 32}, f3{8, 12, 4}, true)
	}
	add(armW, 12, 4, -armCx, 24, f2{40, 16}, armTex, false)
	if !legacy && o.RightSleeve {
		add(armW+0.5, 12.5, 4.5, -armCx, 24.25, f2{40, 32}, armTex, true)
	}
	add(armW, 12, 4, armCx, 24, leftArmTex, armTex, false)
	if !legacy && o.LeftSleeve {
		add(armW+0.5, 12.5, 4.5, armCx, 24.25, leftSleeveTex, armTex, true)
	}
	if !bust {
		legTex := f3{4, 12, 4}
		add(4, 12, 4, -2, 12, f2{0, 16}, legTex, false)
		if !legacy && o.RightPants {
			add(4.5, 12.5, 4.5, -2, 12.25, f2{0, 32}, legTex, true)
		}
		add(4, 12, 4, 2, 12, leftLegTex, legTex, false)
		if !legacy && o.LeftPants {
			add(4.5, 12.5, 4.5, 2, 12.25, leftLegOverTex, legTex, true)
		}
	}
	return parts
}
