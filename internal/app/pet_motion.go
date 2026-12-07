package app

import (
	"math"
	"time"
)

const petPoseBlend = 180 * time.Millisecond

type petClipFrame struct {
	cell uint8
	dur  time.Duration
}

// Codex-Pets style hand-tuned per-frame durations (1360ms full loop).
var petYarnClip = []petClipFrame{
	{petCellYarn0, 260 * time.Millisecond},
	{petCellYarn1, 200 * time.Millisecond},
	{petCellYarn2, 220 * time.Millisecond},
	{petCellYarn3, 200 * time.Millisecond},
	{petCellYarn4, 260 * time.Millisecond},
	{petCellYarn5, 220 * time.Millisecond},
}

func petSampleClip(frames []petClipFrame, elapsed time.Duration) uint8 {
	var total time.Duration
	for _, f := range frames {
		total += f.dur
	}
	if total <= 0 || elapsed <= 0 {
		return frames[0].cell
	}
	pos := elapsed % total
	for _, f := range frames {
		if pos < f.dur {
			return f.cell
		}
		pos -= f.dur
	}
	return frames[len(frames)-1].cell
}

func petDuring(now, start time.Time, duration time.Duration) bool {
	return !start.IsZero() && !now.Before(start) && now.Sub(start) < duration
}

func (a *App) petReaction(now time.Time) petMood {
	p := &a.pet
	switch {
	case p.dragging && p.dragMoved >= 5:
		return petCarried
	case petDuring(now, p.lastPokeAt, petHappyDur):
		return petHappy
	case petDuring(now, p.lastDeleteOopsAt, petDeleteOopsDur):
		return petStartled
	case petDuring(now, p.lastAIErrorAt, petAIErrorDur):
		return petConcerned
	case petDuring(now, p.lastAIDoneAt, petAIDoneDur):
		return petCelebrating
	}
	think, stream := a.petLiveAIState()
	switch {
	case stream:
		return petStreaming
	case think:
		return petThinking
	case !p.lastActivityAt.IsZero() && now.Sub(p.lastActivityAt) >= petSleepDelay:
		return petSleeping
	}
	return petIdle
}

func (a *App) petMoodAt(now time.Time) petMood {
	if mood := a.petReaction(now); mood != petIdle {
		return mood
	}
	switch a.pet.act {
	case petActStroll:
		return petWalking
	case petActYarn:
		return petPlaying
	}
	return petIdle
}

func petSmooth(u float64) float32 {
	u = min(1, max(0, u))
	return float32(u * u * (3 - 2*u))
}

// Both the hit target and paint-only frames sample this clock. Rebuilding
// the editor twice at the same instant cannot advance an activity.
func (a *App) petAdvance(now time.Time, minX, maxX, homeX float32) {
	p := &a.pet
	dt := time.Duration(0)
	if !p.lastMotionTick.IsZero() {
		dt = max(0, now.Sub(p.lastMotionTick))
	}
	p.lastMotionTick = now
	if p.held && p.act != petActNone {
		p.actStarted = p.actStarted.Add(dt)
	}
	p.held = a.petReaction(now) != petIdle || p.dragging
	if !p.playRequestedAt.IsZero() && !p.held {
		when := p.playRequestedAt
		p.playRequestedAt = time.Time{}
		if petDuring(now, when, petWriteActiveDur) {
			a.petStartNextActivity(now, minX, maxX, homeX, true)
		}
	}
	if a.reduceMotion && p.act == petActStroll {
		p.act, p.actStarted, p.actDur = petActRest, now, petRestDur
	}
	// Settle at the endpoint even when a display frame missed the end of
	// a leg. Keep the original deadline when entering the following act.
	for p.act != petActNone && !p.held && now.Sub(p.actStarted) >= p.actDur {
		if p.act == petActStroll {
			p.strollOffset = p.strollFrom
		}
		p.strollVel = 0
		end := p.actStarted.Add(p.actDur)
		if !petDuring(now, p.lastWriteAt, petWriteActiveDur) || now.Sub(end) >= petWriteActiveDur {
			p.act = petActNone
			break
		}
		a.petStartNextActivity(end, minX, maxX, homeX, false)
	}
	age := max(time.Duration(0), now.Sub(p.actStarted))
	if p.act == petActStroll {
		lo, hi := petStrollRange(minX, maxX, homeX)
		p.strollFrom = min(hi, max(lo, p.strollFrom))
		p.strollTarget = min(hi, max(lo, p.strollTarget))
		p.sampleStroll(age)
	}
}

func (p *beaverPet) sampleStroll(age time.Duration) {
	stand := petStrollStandDur
	leg := petStrollLegDur
	pause := petStrollPause
	if age < stand {
		p.strollOffset = p.strollFrom
		p.strollVel = 0
		return
	}
	age -= stand
	if age < leg {
		u := float64(age) / float64(leg)
		progress := petSmooth(u)
		p.strollOffset = p.strollFrom + (p.strollTarget-p.strollFrom)*progress
		p.strollVel = (p.strollTarget - p.strollFrom) * float32(6*u*(1-u)/leg.Seconds())
		// Advance 1 walk frame per ~5.5 DIPs of ground travel so feet never skate.
		p.walkPhase = float64(p.strollOffset-p.strollFrom) / 5.5
		return
	}
	age -= leg
	if age < pause {
		p.strollOffset = p.strollTarget
		p.strollVel = 0
		return
	}
	age -= pause
	if age < leg {
		u := float64(age) / float64(leg)
		progress := petSmooth(u)
		p.strollOffset = p.strollTarget + (p.strollFrom-p.strollTarget)*progress
		p.strollVel = (p.strollFrom - p.strollTarget) * float32(6*u*(1-u)/leg.Seconds())
		p.walkPhase = float64(p.strollOffset-p.strollTarget) / 5.5
		return
	}
	p.strollOffset = p.strollFrom
	p.strollVel = 0
}

type petPose struct {
	bob, shiftX, squash, lean float32
	facing                    float32
	cell                      uint8
	flipX                     bool
}

func (q petPose) toward(b petPose, u float32) petPose {
	mix := func(a, b float32) float32 { return a + (b-a)*u }
	return petPose{
		bob:    mix(q.bob, b.bob),
		shiftX: mix(q.shiftX, b.shiftX),
		squash: mix(q.squash, b.squash),
		lean:   mix(q.lean, b.lean),
		facing: mix(q.facing, b.facing),
		cell:   b.cell,
		flipX:  b.flipX,
	}
}

type petAnimator struct {
	duration              time.Duration
	epoch, entered, event time.Time
	mood                  petMood
	from, shown           petPose
}

func (anim *petAnimator) blending(now time.Time) bool {
	return petDuring(now, anim.entered, anim.duration)
}

func (a *App) petPoseAt(now time.Time, mood petMood) petPose {
	p := &a.pet
	anim := &p.animation
	var event time.Time
	switch mood {
	case petHappy:
		event = p.lastPokeAt
	case petStartled:
		event = p.lastDeleteOopsAt
	case petCelebrating:
		event = p.lastAIDoneAt
	case petConcerned:
		event = p.lastAIErrorAt
	}
	first := anim.epoch.IsZero()
	if first {
		anim.epoch = now
	}
	if first || mood != anim.mood || event != anim.event {
		anim.duration = petPoseBlend
		switch {
		case mood == petHappy || mood == petCelebrating || mood == petStartled:
			anim.duration = 110 * time.Millisecond
		case mood == petSleeping || anim.mood == petSleeping:
			anim.duration = 200 * time.Millisecond
		}
		anim.mood, anim.event, anim.from, anim.entered = mood, event, anim.shown, now
		if first {
			anim.entered = now.Add(-anim.duration)
		}
	}
	clock := now.Sub(anim.epoch).Seconds()
	age := now.Sub(anim.entered).Seconds()
	if !event.IsZero() {
		age = now.Sub(event).Seconds()
	}
	if a.reduceMotion {
		clock, age = 0, 0.32
	}
	pose := p.samplePose(now, mood, clock, age, a.reduceMotion)
	if !a.reduceMotion && anim.blending(now) {
		u := petSmooth(float64(now.Sub(anim.entered)) / float64(anim.duration))
		if u <= 0 {
			pose = anim.from
		} else {
			pose = anim.from.toward(pose, u)
		}
	}
	anim.shown = pose
	return pose
}

// The previous swing is sampled before accepting new pointer velocity.
// Sparse drag events and a held pointer both let the body settle.
func (p *beaverPet) carryTilt(now time.Time) float32 {
	t := max(0, now.Sub(p.lastDragMove).Seconds())
	settle := float32(math.Exp(-14 * t))
	return p.dragTiltStart*settle + p.dragTilt*(1-settle)*float32(math.Exp(-4*t))
}

func (p *beaverPet) samplePose(now time.Time, mood petMood, clock, age float64, still bool) petPose {
	q := petPose{
		facing: -1,
		cell:   petCellIdle,
	}

	switch mood {
	case petIdle:
		if !still && petDuring(now, p.lastWakeAt, petWakeDur) {
			if now.Sub(p.lastWakeAt) < 180*time.Millisecond {
				q.cell = petCellTransSleep1
			} else {
				q.cell = petCellTransSleep0
			}
			break
		}
		if !still {
			look := math.Mod(clock, 22.0)
			switch {
			case look >= 10.00 && look < 10.14:
				q.cell = petCellTurnL1
			case look >= 10.14 && look < 11.30:
				q.cell = petCellTurnL2
			case look >= 11.30 && look < 11.44:
				q.cell = petCellTurnL1
			case look >= 18.80 && look < 18.94:
				q.cell = petCellTurnR1
			case look >= 18.94 && look < 20.10:
				q.cell = petCellTurnR2
			case look >= 20.10 && look < 20.24:
				q.cell = petCellTurnR1
			default:
				if math.Mod(clock, 5.2) >= 5.06 {
					q.cell = petCellBlink
				}
			}
		}

	case petPlaying:
		q.facing = 0
		if still {
			q.cell = petCellYarn0
			break
		}
		el := max(time.Duration(0), now.Sub(p.actStarted))
		switch {
		case el < 145*time.Millisecond:
			q.cell = petCellTransYarn0
		case el < petYarnIntroDur:
			q.cell = petCellTransYarn1
		case el < petYarnDur-petYarnOutroDur:
			q.cell = petSampleClip(petYarnClip, el-petYarnIntroDur)
		case el < petYarnDur-145*time.Millisecond:
			q.cell = petCellTransYarn1
		default:
			q.cell = petCellTransYarn0
		}

	case petWalking:
		stand := petStrollStandDur
		leg := petStrollLegDur
		pause := petStrollPause
		el := max(time.Duration(0), now.Sub(p.actStarted))
		dir := float32(1)
		if p.strollTarget < p.strollFrom {
			dir = -1
		}
		switch {
		case el < stand:
			if el < 140*time.Millisecond {
				q.cell = petCellTransStand0
				q.flipX = false
				q.facing = 0
			} else {
				q.cell = petCellTransStand1
				q.flipX = dir < 0
				q.facing = dir
			}
		case el < stand+leg:
			q.facing = dir
			q.flipX = dir < 0
			q.cell = petCellWalk0 + uint8(int(math.Floor(math.Abs(p.walkPhase)))%6)
		case el < stand+leg+pause:
			pEl := el - (stand + leg)
			q.cell = petCellTransStand1
			if pEl < pause/2 {
				q.flipX = dir < 0
				q.facing = dir
			} else {
				q.flipX = (-dir) < 0
				q.facing = -dir
			}
		case el < stand+2*leg+pause:
			q.facing = -dir
			q.flipX = (-dir) < 0
			q.cell = petCellWalk0 + uint8(int(math.Floor(math.Abs(p.walkPhase)))%6)
		default:
			sEl := el - (stand + 2*leg + pause)
			if sEl < 140*time.Millisecond {
				q.cell = petCellTransStand1
				q.flipX = (-dir) < 0
				q.facing = -dir
			} else {
				q.cell = petCellTransStand0
				q.flipX = false
				q.facing = 0
			}
		}

	case petHappy, petCelebrating:
		if mood == petCelebrating {
			q.cell = petCellCelebrate
		} else {
			q.cell = petCellHappy
		}
		if still {
			break
		}
		hop := func(start, length float64) float32 {
			t := min(1, max(0, (age-start)/length))
			return float32(4 * t * (1 - t))
		}
		lift := hop(0.10, 0.34) + 0.32*hop(0.56, 0.28)
		gather := hop(0, 0.11)
		q.squash = 0.05*gather - 0.025*lift
		if mood == petCelebrating {
			q.bob = -12 * lift
		} else {
			q.bob = -10 * lift
		}

	case petStartled:
		q.cell = petCellStartled
		if !still {
			u := min(1, max(0, age/0.22))
			q.bob = -4 * float32(4*u*(1-u))
		}

	case petThinking:
		q.cell = petCellThink

	case petStreaming:
		q.cell = petCellStream

	case petConcerned:
		q.cell = petCellConcerned

	case petSleeping:
		q.cell = petCellSleep1
		if still {
			break
		}
		switch {
		case age < 0.28:
			q.cell = petCellTransSleep0
		case age < 0.52:
			q.cell = petCellTransSleep1
		default:
			if int(math.Floor((age-0.52)/1.1))%2 == 1 {
				q.cell = petCellSleep2
			}
		}

	case petCarried:
		q.cell = petCellCarried
		swing := p.carryTilt(now)
		if still {
			swing = 0
		}
		q.lean = swing
		q.shiftX = swing * 0.35
		q.squash = -0.025
	}
	return q
}
