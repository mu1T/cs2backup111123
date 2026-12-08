package viewmodel

import (
	"encoding/json"
	"math"
	"testing"
)

func TestDefault(t *testing.T) {
	got := Default()
	want := Viewmodel{
		FOV:        68,
		OffsetX:    2.5,
		OffsetY:    0,
		OffsetZ:    -1.5,
		PresetPos:  3,
		LeftHanded: false,
	}
	if got != want {
		t.Fatalf("Default() = %+v, want %+v", got, want)
	}
}

func TestNormalizeAndClamp(t *testing.T) {
	tests := []struct {
		name string
		in   Viewmodel
		want Viewmodel
	}{
		{
			name: "within bounds and rounded to 2 decimals",
			in: Viewmodel{
				FOV:        62.346,
				OffsetX:    1.234,
				OffsetY:    -0.556,
				OffsetZ:    0.125,
				PresetPos:  1,
				LeftHanded: true,
			},
			want: Viewmodel{
				FOV:        62.35,
				OffsetX:    1.23,
				OffsetY:    -0.56,
				OffsetZ:    0.13,
				PresetPos:  1,
				LeftHanded: true,
			},
		},
		{
			name: "clamps below lower bounds including real offset_x min -2.0",
			in: Viewmodel{
				FOV:        40,
				OffsetX:    -2.5,
				OffsetY:    -5.0,
				OffsetZ:    -3.1,
				PresetPos:  -2,
				LeftHanded: false,
			},
			want: Viewmodel{
				FOV:        54,
				OffsetX:    -2.0,
				OffsetY:    -2.0,
				OffsetZ:    -2.0,
				PresetPos:  0,
				LeftHanded: false,
			},
		},
		{
			name: "clamps above upper bounds",
			in: Viewmodel{
				FOV:        90,
				OffsetX:    4.0,
				OffsetY:    3.5,
				OffsetZ:    2.5,
				PresetPos:  9,
				LeftHanded: true,
			},
			want: Viewmodel{
				FOV:        68,
				OffsetX:    2.5,
				OffsetY:    2.0,
				OffsetZ:    2.0,
				PresetPos:  3,
				LeftHanded: true,
			},
		},
		{
			name: "handles NaN and negative zero safely",
			in: Viewmodel{
				FOV:       math.NaN(),
				OffsetX:   math.NaN(),
				OffsetY:   math.Copysign(0, -1),
				OffsetZ:   math.Inf(-1),
				PresetPos: 0,
			},
			want: Viewmodel{
				FOV:        68,
				OffsetX:    2.5,
				OffsetY:    0,
				OffsetZ:    -2.0,
				PresetPos:  0,
				LeftHanded: false,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clamped := tc.in.Clamp()
			if clamped != tc.want {
				t.Errorf("Clamp() = %+v, want %+v", clamped, tc.want)
			}
			// Verify -0.0 is normalized to +0.0
			if clamped.OffsetY == 0 && math.Signbit(clamped.OffsetY) {
				t.Errorf("Clamp() left negative zero in OffsetY")
			}

			inPlace := tc.in
			inPlace.Normalize()
			if inPlace != tc.want {
				t.Errorf("Normalize() = %+v, want %+v", inPlace, tc.want)
			}
		})
	}
}

func TestViewmodelJSONTags(t *testing.T) {
	vm := Viewmodel{
		FOV:        68,
		OffsetX:    2.5,
		OffsetY:    0,
		OffsetZ:    -1.5,
		PresetPos:  0,
		LeftHanded: true,
	}
	raw, err := json.Marshal(vm)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}
	for _, key := range []string{"fov", "offset_x", "offset_y", "offset_z", "presetpos", "left_handed"} {
		if _, ok := m[key]; !ok {
			t.Errorf("missing expected json key %q in %s", key, string(raw))
		}
	}
}
