package main

import "testing"

func TestBuildLoopStacksFloorsInTurn(t *testing.T) {
	for i := 0; i < buildFloors; i++ {
		land := buildFirstLand + float32(i)*buildFloorEvery
		if _, shown := floorDrop(i, land-buildDrop-0.01); shown {
			t.Errorf("floor %d shows before its drop starts", i)
		}
		if lift, shown := floorDrop(i, land-buildDrop/2); !shown || lift <= 0 {
			t.Errorf("floor %d mid-drop: lift %v shown %v, want in the air", i, lift, shown)
		}
		if lift, shown := floorDrop(i, land); !shown || lift != 0 {
			t.Errorf("floor %d at its landing time: lift %v shown %v, want resting", i, lift, shown)
		}
	}
	if buildFlagAt <= buildFirstLand+float32(buildFloors-1)*buildFloorEvery {
		t.Error("the flag goes up before the last floor lands")
	}
}

func TestBuildLoopRepeatsAndHoldsUnderReducedMotion(t *testing.T) {
	loop := buildLoop * sceneFPS
	frames := int(loop)
	if got := loadingTime(frames+3, false); got >= buildLoop || got < 0 {
		t.Errorf("loadingTime past one loop = %v, want within [0, %v)", got, buildLoop)
	}
	for _, frame := range []int{0, 7, frames / 2, frames * 3} {
		held := loadingTime(frame, true)
		if held < buildFlagAt || held >= buildFadeAt {
			t.Errorf("reduced motion at frame %d shows loop time %v, want the finished building before the fade", frame, held)
		}
		for i := 0; i < buildFloors; i++ {
			if lift, shown := floorDrop(i, held); !shown || lift != 0 {
				t.Errorf("reduced motion: floor %d not resting (lift %v shown %v)", i, lift, shown)
			}
		}
	}
}
