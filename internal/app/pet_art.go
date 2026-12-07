package app

import (
	_ "embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/beaver-pet.png
var beaverPetBytes []byte

const (
	petSheetCols = 6
	petSheetCell = 160
)

// Sprite sheet cell indices in assets/beaver-pet.png (6x6 grid, 160px each).
const (
	petCellIdle uint8 = iota
	petCellBlink
	petCellTurnL1
	petCellTurnL2
	petCellTurnR1
	petCellTurnR2

	petCellTransYarn0
	petCellTransYarn1
	petCellTransStand0
	petCellTransStand1
	petCellTransSleep0
	petCellTransSleep1

	petCellSleep1
	petCellSleep2
	petCellHappy
	petCellStartled
	petCellCarried
	petCellThink

	petCellYarn0
	petCellYarn1
	petCellYarn2
	petCellYarn3
	petCellYarn4
	petCellYarn5

	petCellWalk0
	petCellWalk1
	petCellWalk2
	petCellWalk3
	petCellWalk4
	petCellWalk5

	petCellStream
	petCellCelebrate
	petCellConcerned
)

// Measured horizontal center of the orange body/head in each 160x160 cell, so
// switching or mirroring cells never shifts the body sideways.
var petCellAnchorX = [36]float32{
	79.9, 80.2, 80.4, 80.0, 79.7, 80.2,
	79.8, 79.8, 80.1, 80.1, 80.0, 97.8,
	79.5, 79.8, 79.7, 80.5, 79.2, 79.7,
	80.4, 79.6, 80.0, 79.7, 80.2, 79.9,
	80.4, 80.2, 79.8, 79.5, 80.5, 79.9,
	79.9, 79.7, 79.7, 80.0, 80.0, 80.0,
}

func petCellSrcRect(cell uint8) ui.Rect {
	idx := int(cell)
	if idx < 0 || idx >= len(petCellAnchorX) {
		idx = 0
	}
	return ui.Rect{
		X: float32((idx % petSheetCols) * petSheetCell),
		Y: float32((idx / petSheetCols) * petSheetCell),
		W: petSheetCell,
		H: petSheetCell,
	}
}

func petCellDstRect(x, y float32, cell uint8, flipX bool) ui.Rect {
	const unit = petDisplaySize / petSheetCell
	idx := int(cell)
	if idx < 0 || idx >= len(petCellAnchorX) {
		idx = 0
	}
	anchor := petCellAnchorX[idx]
	shift := (80 - anchor) * unit
	if flipX {
		shift = (anchor - 80) * unit
	}
	return ui.Rect{X: x + shift, Y: y, W: petDisplaySize, H: petDisplaySize}
}

type petArtwork struct {
	sheet *ui.Bitmap
}

var petArt = sync.OnceValue(func() petArtwork {
	bmp, err := ui.DecodeBitmap(beaverPetBytes)
	if err != nil {
		panic(err)
	}
	return petArtwork{sheet: bmp}
})

func (art petArtwork) draw(pt *ui.Painter, x, y float32, pose petPose, ink ui.Color) {
	dst := petCellDstRect(x, y, pose.cell, pose.flipX)
	opts := ui.ImageOptions{FlipX: pose.flipX, Tint: ink}
	if pose.squash == 0 && pose.lean == 0 && pose.shiftX == 0 && pose.bob == 0 {
		pt.ImageRegion(art.sheet, petCellSrcRect(pose.cell), dst, opts)
		return
	}

	const unit = petDisplaySize / petSheetCell
	ox := x + petDisplaySize/2
	oy := y + petDisplaySize - 6*unit
	xf := ui.Scaling(1+pose.squash, 1-pose.squash)
	if pose.lean != 0 {
		xf = xf.Then(ui.Rotation(pose.lean))
	}
	if pose.shiftX != 0 || pose.bob != 0 {
		xf = xf.Then(ui.Translation(pose.shiftX*unit, pose.bob*unit))
	}
	pt.Transform(xf, ox, oy, func() {
		pt.ImageRegion(art.sheet, petCellSrcRect(pose.cell), dst, opts)
	})
}
