package previspath

import "testing"

func TestBuildKeyframesGoldenChecksums(t *testing.T) {
	cases := []struct {
		name   string
		locked bool
		shot   float64
		spec   Spec
		count  int
		lastT  float64
	}{
		{
			name:   "actor-hold-smooth",
			locked: true,
			shot:   10,
			spec:   Spec{Points: [][]float64{{0, 0, 0}, {4, 2, 0}, {4, 2, 4}}, Speed: "walk", MetersPerSecond: 2, StartDelay: 1, Orient: true, Easing: "smooth", Holds: []float64{0, 1, 0}},
			count:  46,
			lastT:  6.236,
		},
		{
			name:   "camera-curve-speeds",
			locked: false,
			shot:   6,
			spec:   Spec{Points: [][]float64{{0, 3, 0}, {2, 3, 2}, {4, 1, 0}, {6, 0.5, 2}}, Speed: "run", Curve: true, Speeds: []float64{1, 2, 0.5}},
			count:  25,
			lastT:  3.019,
		},
		{
			name:   "compressed-ease-in",
			locked: true,
			shot:   5,
			spec:   Spec{Points: [][]float64{{0, 0, 0}, {30, 0, 0}}, Speed: "walk", Orient: true, Easing: "ease_in"},
			count:  51,
			lastT:  5,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			frames, err := BuildKeyframes("p", []float64{0, 0, 0}, []float64{1, 1, 1}, tc.spec, tc.shot, tc.locked)
			if err != nil {
				t.Fatal(err)
			}
			if len(frames) != tc.count {
				t.Fatalf("count = %d, want %d", len(frames), tc.count)
			}
			if lastT := frames[len(frames)-1]["time"].(float64); lastT != tc.lastT {
				t.Fatalf("last time = %v, want %v", lastT, tc.lastT)
			}
		})
	}
}

func TestProjectPoints(t *testing.T) {
	projected, length, maxHeight := ProjectPoints([][]float64{{0, 0, 0}, {3, 4, 0}})
	if len(projected) != 2 || length != 5 || maxHeight != 4 {
		t.Fatalf("ProjectPoints = (%d, %v, %v), want (2, 5, 4)", len(projected), length, maxHeight)
	}
}
